// Package servers looks after the managed game servers.
package servers

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/mods"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/pterodactyl"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Names of the values in the settings of a server.
const (
	settingName      = "name"
	settingRunning   = "running"    // whether a self-run server is meant to run
	settingGameOwner = "game_owner" // player who becomes owner in the game at the next chance
)

// Server is one game server with everything that belongs to it.
type Server struct {
	config.Server
	Data string // folder for the files of BeamServ-UI about this server
	DB   *store.Server
	Past *store.Stats
	Game game.Server
	Mods *mods.Library
	Feed *Feed

	limits config.Limits
	site   *store.Site
	center *notify.Center
	wake   chan struct{}
	stop   context.CancelFunc
	ended  sync.WaitGroup

	power atomic.Pointer[game.Power]
	state atomic.Pointer[game.State]
	name  atomic.Pointer[string]

	answered time.Duration // how long the last answer took, only for watch
}

func open(c config.Server, dataDir string, limits config.Limits, site *store.Site, center *notify.Center) (*Server, error) {
	db, err := store.OpenServer(dataDir)
	if err != nil {
		return nil, err
	}
	past, err := store.OpenStats(dataDir)
	if err != nil {
		db.Close()
		return nil, err
	}
	s := &Server{Server: c, Data: dataDir, DB: db, Past: past, Feed: newFeed(), limits: limits, site: site, center: center, wake: make(chan struct{}, 1)}
	if c.Kind == config.Local {
		s.Game = game.NewLocal(c.Dir, func(on bool) {
			if err := db.Set(settingRunning, on); err != nil {
				slog.Error("remembering whether the server runs", "error", err)
			}
		})
	} else {
		s.Game = pterodactyl.NewClient(c.Panel)
	}
	s.power.Store(&game.Power{Status: game.Unknown})
	s.Mods = mods.NewLibrary(c, limits, dataDir, db, s.Game, s)
	return s, nil
}

func (s *Server) start(ctx context.Context) {
	ctx, s.stop = context.WithCancel(ctx)
	s.ended.Go(func() { s.Mods.Run(ctx) })
	s.ended.Go(func() {
		s.prepare()
		s.watch(ctx)
	})
}

// prepare updates the extension and starts a self-run server if it was running before.
func (s *Server) prepare() {
	if err := game.UpdateBridge(s.Game); err != nil {
		slog.Warn("updating the WebBridge", "server", s.ID, "error", err)
	}
	local, ok := s.Game.(*game.Local)
	if !ok {
		return
	}
	running := false
	s.DB.Get(settingRunning, &running)
	if running {
		local.Resume()
	}
}

func (s *Server) close() {
	s.stop()
	if local, ok := s.Game.(*game.Local); ok {
		local.Shutdown()
	}
	s.ended.Wait()
	if err := errors.Join(s.DB.Close(), s.Past.Close()); err != nil {
		slog.Error("closing a database", "error", err)
	}
}

// Power is the status at the last look.
func (s *Server) Power() game.Power { return *s.power.Load() }

// State is what was going on in the game at the last look. It is nil while the server is off.
func (s *Server) State() *game.State { return s.state.Load() }

var colourCode = regexp.MustCompile(`\^[0-9a-fl-pr]`)

// Name is how the server calls itself, without the colour codes of BeamMP.
func (s *Server) Name() string {
	if n := s.name.Load(); n != nil {
		return *n
	}
	name := ""
	s.DB.Get(settingName, &name)
	if name == "" {
		name = "BeamMP"
	}
	s.name.Store(&name)
	return name
}

func (s *Server) setName(name string) {
	name = colourCode.ReplaceAllString(name, "")
	if name == "" || name == s.Name() {
		return
	}
	s.name.Store(&name)
	if err := s.DB.Set(settingName, name); err != nil {
		slog.Error("remembering the name of a server", "error", err)
	}
}

// Audit writes to the log who did what on this server.
func (s *Server) Audit(user, action, detail string, ok bool) {
	s.site.Audit(store.AuditEntry{Server: s.ID, User: user, Action: action, Detail: detail, OK: ok})
}

// Notify tells everybody who wants to know.
func (s *Server) Notify(event notify.Event, text string) {
	s.center.Send(notify.Message{Event: event, ServerID: s.ID, Server: s.Name(), Text: text})
}

// Call runs a command in the game and shows the result to everybody at once.
func (s *Server) Call(function string, args []any, user string, level int) error {
	state, err := game.Call(s.Game, function, args, user, level)
	if state != nil {
		s.state.Store(state)
		s.Feed.publish(gameParts(state))
	}
	return err
}

// sourceView is what everybody may know about a source. Its settings are for the owner only.
type sourceView struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Checked int64  `json:"checked"`
	Files   int    `json:"files"`
	Error   string `json:"error"`
}

func (s *Server) sources() ([]sourceView, error) {
	sources, err := s.DB.Sources()
	if err != nil {
		return nil, err
	}
	views := []sourceView{}
	for _, x := range sources {
		views = append(views, sourceView{x.ID, x.Kind, x.Name, x.Enabled, x.Checked, x.Files, x.Error})
	}
	return views, nil
}

// waitingView lists the files that are too young to be fetched.
type waitingView struct {
	Age   int64              `json:"age"` // seconds they have to wait
	Files []store.RemoteFile `json:"files"`
}
