package web

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/mods"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

var errNoMod = refusal{404, "Mod not found"}

// mod returns the mod of the request. Only files that are known as mods can be reached.
func (r *request) mod() (*store.Mod, error) {
	m, err := r.server.DB.Mod(r.PathValue("file"))
	if err == nil && (m == nil || strings.ContainsAny(m.File, `/\`)) {
		return nil, errNoMod
	}
	return m, err
}

func (s *Site) deleteMod(r *request) (any, error) {
	m, err := r.mod()
	if err != nil {
		return nil, err
	}
	queued, err := r.server.DB.HasOpenJob(store.JobDelete, m.File)
	if err != nil || queued {
		return nil, err
	}
	r.server.Poke()
	return nil, r.server.DB.AddJob(store.Job{Kind: store.JobDelete, Name: m.File, Size: m.Size, User: r.user.Name})
}

func (s *Site) downloadMod(r *request) (any, error) {
	m, err := r.mod()
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(r.server.ModDir(), m.File))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errNoMod
	}
	if err != nil {
		return nil, errFolderGone
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, errFolderGone
	}
	if from := r.Header.Get("Range"); r.Method == http.MethodGet && (from == "" || strings.HasPrefix(from, "bytes=0-")) {
		r.server.Audit(r.user.Name, "Mod downloaded", m.File, true) // but not again when it continues
	}
	h := r.w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": m.File}))
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // a proxy should pass it on instead of storing gigabytes
	http.ServeContent(&throttled{r.w, r.Context(), &s.throttle}, r.Request, "", info.ModTime(), file)
	return nil, errAnswered
}

func (s *Site) reloadMods(r *request) (any, error) {
	if err := r.server.Game.Command("reloadmods"); err != nil {
		return nil, refusal{502, err.Error()}
	}
	r.server.Audit(r.user.Name, "Mods reloaded", "", true)
	return nil, nil
}

func (s *Site) listTrash(r *request) (any, error) {
	items, err := r.server.DB.Trash()
	return map[string]any{"days": s.config.Limits.TrashDays, "items": items}, err
}

func (s *Site) restoreMod(r *request) (any, error) {
	item, err := r.server.DB.TrashItem(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, refusal{404, "No longer in the trash"}
	}
	r.server.Poke()
	return nil, r.server.DB.AddJob(store.Job{Kind: store.JobRestore, Name: item.File, Path: item.ID, Size: item.Size, User: r.user.Name})
}

// hideJobs dismisses one ended job, or all without an ID.
func (s *Site) hideJobs(r *request) (any, error) {
	var input struct{ ID int64 }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	r.server.Poke()
	return nil, r.server.DB.HideJobs(input.ID)
}

var thumbKey = regexp.MustCompile(`^[0-9a-f]{24}$`)

func (s *Site) showThumb(r *request) (any, error) {
	key := r.PathValue("key")
	if !thumbKey.MatchString(key) {
		return nil, errNotFound
	}
	path := filepath.Join(mods.ThumbDir(r.server.Data), key+".jpg")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errNotFound
	}
	r.w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(r.w, r.Request, path)
	return nil, errAnswered
}

// ---------------------------------------------------------------- Sources that mods are fetched from

// sourceSettings is what the owner sees in the form of a source.
type sourceSettings struct {
	ID       int64       `json:"id"`
	Kind     string      `json:"kind"`
	Name     string      `json:"name"`
	Enabled  bool        `json:"enabled"`
	Settings form.Values `json:"settings"`
	Secrets  []string    `json:"secrets"` // keys of passwords that are set
}

func (s *Site) listSources(r *request) (any, error) {
	sources, err := r.server.DB.Sources()
	if err != nil {
		return nil, err
	}
	views := []sourceSettings{}
	for _, x := range sources {
		kind, _ := source.Kind(x.Kind)
		open, secret := form.Public(kind.Fields, x.Settings)
		views = append(views, sourceSettings{x.ID, x.Kind, x.Name, x.Enabled, open, secret})
	}
	return map[string]any{"kinds": source.Kinds(), "sources": views}, nil
}

// saveSource tries the settings out first, so that nobody has to guess why nothing arrives.
func (s *Site) saveSource(r *request) (any, error) {
	var input struct {
		ID       int64
		Kind     string
		Name     string
		Enabled  bool
		Settings form.Values
	}
	if err := r.read(&input); err != nil {
		return nil, err
	}
	x := store.Source{Kind: input.Kind}
	if input.ID != 0 {
		old, err := r.server.DB.Source(input.ID)
		if err != nil {
			return nil, err
		}
		if old == nil {
			return nil, errNotFound
		}
		x = *old
	}
	kind, ok := source.Kind(x.Kind)
	if !ok {
		return nil, invalid("Invalid value")
	}
	var err error
	if x.Settings, err = mergeSettings(kind, input.Settings, x.Settings); err != nil {
		return nil, err
	}
	if x.Name, err = nameOr(input.Name, kind.Name); err != nil {
		return nil, err
	}
	x.Enabled = input.Enabled
	if x.Enabled {
		if err := tryOut(r.Context(), x); err != nil {
			return nil, err
		}
	}
	if err := r.server.DB.SaveSource(x); err != nil {
		return nil, err
	}
	r.server.Audit(r.user.Name, "Cloud changed", x.Name, true)
	r.server.Poke()
	return nil, nil
}

func tryOut(ctx context.Context, x store.Source) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	opened, err := source.Connect(x.Kind, x.Settings)
	if err == nil {
		_, err = opened.Files(ctx)
	}
	var known source.Error
	switch {
	case errors.As(err, &known):
		return refusal{502, known.Error()}
	case err != nil:
		return refusal{502, "Not reachable"}
	}
	return nil
}

func (s *Site) deleteSource(r *request) (any, error) {
	x, err := r.server.DB.Source(r.id())
	if err != nil {
		return nil, err
	}
	if x == nil {
		return nil, errNotFound
	}
	r.server.Audit(r.user.Name, "Cloud removed", x.Name, true)
	r.server.Poke()
	return nil, r.server.DB.DeleteSource(x.ID)
}
