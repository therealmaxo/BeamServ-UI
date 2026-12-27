package mods

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Log hears about everything that happens to the mods.
type Log interface {
	Audit(user, action, detail string, ok bool)
	Notify(event notify.Event, text string)
}

// Library manages the mod folder of one server. Nobody else changes it, and it does one thing at a time.
type Library struct {
	server  config.Server
	limits  config.Limits
	thumbs  string
	db      *store.Server
	game    game.Server
	log     Log
	connect func(store.Source) (source.Source, error)

	ready     atomic.Bool
	seenAt    atomic.Int64
	copying   map[string]string // signature of files that somebody may still be copying
	sources   map[int64]*connection
	lastReady time.Time
	awayTold  bool
}

// ThumbDir is where the preview pictures of a server are, within its data folder.
func ThumbDir(dataDir string) string { return filepath.Join(dataDir, "thumbs") }

func NewLibrary(server config.Server, limits config.Limits, dataDir string, db *store.Server, g game.Server, log Log) *Library {
	return &Library{
		server: server, limits: limits, thumbs: ThumbDir(dataDir), db: db, game: g, log: log,
		connect: func(s store.Source) (source.Source, error) { return source.Connect(s.Kind, s.Settings) },
		copying: map[string]string{}, sources: map[int64]*connection{},
	}
}

// Health tells whether the library is at work and reaches the mod folder.
type Health struct {
	Working bool `json:"working"`
	Folder  bool `json:"folder"`
}

func (l *Library) Health() Health {
	return Health{time.Now().Unix()-l.seenAt.Load() < 300, l.ready.Load()}
}

// HasRoom tells whether a file of this size fits into the mod folder and leaves enough space free.
func (l *Library) HasRoom(size int64) bool {
	free, err := freeSpace(l.server.Dir)
	return err != nil || free-size >= l.limits.FreeSpace
}

// Count tells how many mods there are, how much room they take and how much is left.
func (l *Library) Count() (mods int, size, free int64, ok bool) {
	all, ok := l.Mods()
	if !ok {
		return 0, 0, 0, false
	}
	for _, m := range all {
		size += m.Size
	}
	free, _ = freeSpace(l.server.Dir)
	return len(all), size, free, true
}

// Run works until ctx ends.
func (l *Library) Run(ctx context.Context) {
	if err := l.db.RequeueJobs(); err != nil {
		slog.Error("picking up interrupted jobs", "error", err)
	}
	var nextScan, nextClean time.Time
	for ctx.Err() == nil {
		l.seenAt.Store(time.Now().Unix())
		if !l.checkFolder() {
			pause(ctx, 10*time.Second)
			continue
		}
		busy := l.runNext(ctx)
		l.activate()
		now := time.Now()
		if now.After(nextScan) && !busy {
			if busy = l.scan(); !busy { // one mod per round, so that jobs get their turn in between
				nextScan = now.Add(30 * time.Second)
			}
		}
		l.lookForFiles(ctx)
		if now.After(nextClean) {
			nextClean = now.Add(time.Hour)
			l.cleanUp()
		}
		if !busy {
			pause(ctx, time.Second)
		}
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (l *Library) checkFolder() bool {
	ready := l.reachable()
	l.ready.Store(ready)
	if ready || l.lastReady.IsZero() {
		l.lastReady, l.awayTold = time.Now(), false
	}
	if !l.awayTold && time.Since(l.lastReady) > 5*time.Minute {
		l.awayTold = true
		l.log.Notify(notify.ModsAway, "The mod folder is not reachable")
	}
	return ready
}

// markFile shows that the folder is the right one, even if it contains no mods.
const markFile = ".beamserv-ui"

// reachable also notices a network drive that is not mounted: its folder looks empty although mods are known.
func (l *Library) reachable() bool {
	files, err := l.files()
	if err != nil {
		return false
	}
	mark := filepath.Join(l.server.StagingDir(), markFile)
	if _, err := os.Stat(mark); err == nil {
		return true
	}
	if len(files) == 0 {
		if known, err := l.db.HasMods(); err != nil || known {
			return false
		}
	}
	return os.MkdirAll(l.server.StagingDir(), 0o755) == nil && os.WriteFile(mark, nil, 0o644) == nil
}

func (l *Library) modPath(name string) string { return filepath.Join(l.server.ModDir(), name) }

// files lists the mods in the folder by name.
func (l *Library) files() ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(l.server.ModDir())
	if err != nil {
		return nil, err
	}
	var files []fs.FileInfo
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		if info, err := os.Stat(l.modPath(e.Name())); err == nil && info.Mode().IsRegular() {
			files = append(files, info)
		}
	}
	slices.SortFunc(files, func(a, b fs.FileInfo) int {
		return strings.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
	return files, nil
}

// Mods returns what the game server offers to players, newest first. ok is false while the folder is gone.
func (l *Library) Mods() (mods []store.Mod, ok bool) {
	index, err := l.readIndex()
	if err != nil || len(index) == 0 && !l.ready.Load() {
		return nil, false
	}
	known, err := l.db.Mods()
	if err != nil {
		slog.Error("reading the mods", "error", err)
		return nil, false
	}
	return slices.DeleteFunc(known, func(m store.Mod) bool { _, listed := index[m.File]; return !listed }), true
}

// quiet tells whether nobody is loading mods right now. Replacing a file would break their download.
func (l *Library) quiet() bool {
	return !slices.ContainsFunc(game.ReadState(l.game).Players(), game.Player.Loading)
}

// cleanUp empties old trash and removes what interrupted uploads left behind.
func (l *Library) cleanUp() {
	if err := l.db.ForgetJobs(time.Now().AddDate(0, 0, -90).Unix()); err != nil {
		slog.Error("removing old jobs", "error", err)
	}
	l.emptyTrash()
	entries, _ := os.ReadDir(l.server.StagingDir())
	for _, e := range entries {
		if info, err := e.Info(); err == nil && e.Name() != markFile && time.Since(info.ModTime()) > 48*time.Hour {
			os.RemoveAll(filepath.Join(l.server.StagingDir(), e.Name()))
		}
	}
}

func randomName() string {
	raw := make([]byte, 16)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
