package web

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/mods"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Browsers send mods in pieces, so that an interrupted upload continues where it stopped.

type upload struct {
	sync.Mutex
	server string
	kind   string // of the account
	user   int64
	name   string
	size   int64
	path   string
	usedAt time.Time // guarded by uploads
}

type uploads struct {
	sync.Mutex
	open map[string]*upload
}

const (
	maxUploads  = 100
	uploadGives = 24 * time.Hour // how long an interrupted upload can continue
)

var errFolderGone = refusal{503, "The mod folder is not reachable"}

func (u *uploads) add(key string, up *upload) error {
	u.Lock()
	defer u.Unlock()
	for k, other := range u.open {
		if time.Since(other.usedAt) > uploadGives {
			delete(u.open, k)
		}
	}
	if len(u.open) >= maxUploads {
		return invalid("Too many uploads at the same time")
	}
	u.open[key] = up
	return nil
}

// of returns the upload of a request, if it belongs to this user.
func (u *uploads) of(r *request) (*upload, error) {
	u.Lock()
	defer u.Unlock()
	up := u.open[r.PathValue("key")]
	if up == nil || up.server != r.server.ID || up.kind != r.user.Kind || up.user != r.user.ID {
		return nil, refusal{404, "Upload not found"}
	}
	up.usedAt = time.Now()
	return up, nil
}

func (u *uploads) remove(key string) {
	u.Lock()
	defer u.Unlock()
	delete(u.open, key)
}

func (s *Site) startUpload(r *request) (any, error) {
	var input struct {
		Name string
		Size int64
	}
	if err := r.read(&input); err != nil {
		return nil, err
	}
	name := cut(input.Name, 200)
	if !mods.IsArchive(name) {
		return nil, invalid("Only .zip, .rar and .7z")
	}
	if input.Size < 1 || input.Size > s.config.Limits.Upload {
		return nil, invalid("The file is too large")
	}
	if !r.server.Mods.HasRoom(input.Size) {
		return nil, refusal{507, "Not enough space in the mod folder"}
	}
	raw := make([]byte, 12)
	rand.Read(raw)
	key := hex.EncodeToString(raw)
	dir := r.server.StagingDir()
	up := &upload{server: r.server.ID, kind: r.user.Kind, user: r.user.ID, name: name, size: input.Size, path: filepath.Join(dir, "up_"+key), usedAt: time.Now()}
	if !r.server.Mods.Health().Folder || os.MkdirAll(dir, 0o755) != nil || os.WriteFile(up.path, nil, 0o644) != nil {
		return nil, errFolderGone
	}
	if err := s.uploads.add(key, up); err != nil {
		os.Remove(up.path)
		return nil, err
	}
	return map[string]string{"key": key}, nil
}

// continueUpload appends a piece. If it does not fit, the answer says where to go on.
func (s *Site) continueUpload(r *request) (any, error) {
	up, err := s.uploads.of(r)
	if err != nil {
		return nil, err
	}
	up.Lock()
	defer up.Unlock()
	file, err := os.OpenFile(up.path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, errFolderGone
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, errFolderGone
	}
	have := info.Size()
	if r.number("offset", -1) != have {
		reply(r.w, http.StatusConflict, map[string]any{"error": "Continue at another place", "have": have})
		return nil, errAnswered
	}
	body := &patient{r.Body, http.NewResponseController(r.w)}
	n, err := io.CopyBuffer(struct{ io.Writer }{file}, io.LimitReader(body, up.size-have+1), make([]byte, 256<<10))
	have += n
	if have > up.size {
		return nil, invalid("The file is too large")
	}
	if err == nil {
		err = file.Close()
	}
	var disk *fs.PathError
	switch {
	case errors.As(err, &disk):
		return nil, errFolderGone
	case err != nil:
		return nil, invalid("Upload interrupted")
	}
	return map[string]int64{"have": have}, nil
}

// patient waits as long as something keeps arriving.
type patient struct {
	from       io.Reader
	connection *http.ResponseController
}

func (p *patient) Read(b []byte) (int, error) {
	p.connection.SetReadDeadline(time.Now().Add(time.Minute))
	return p.from.Read(b)
}

func (s *Site) finishUpload(r *request) (any, error) {
	up, err := s.uploads.of(r)
	if err != nil {
		return nil, err
	}
	up.Lock()
	defer up.Unlock()
	if info, err := os.Stat(up.path); err != nil || info.Size() != up.size {
		return nil, invalid("The upload is incomplete")
	}
	s.uploads.remove(r.PathValue("key"))
	if err := r.server.DB.AddJob(store.Job{Kind: store.JobImport, Name: up.name, Path: up.path, Size: up.size, User: r.user.Name}); err != nil {
		return nil, err
	}
	r.server.Poke()
	return nil, nil
}

func (s *Site) cancelUpload(r *request) (any, error) {
	up, err := s.uploads.of(r)
	if err != nil {
		return nil, err
	}
	s.uploads.remove(r.PathValue("key"))
	up.Lock()
	defer up.Unlock()
	os.Remove(up.path)
	return nil, nil
}
