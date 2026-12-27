package update

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// What to do about new versions, kept in the settings of the website.
const (
	Setting = "updates"
	Tell    = "tell" // look once a day and tell
	Auto    = "auto" // install them too, while nobody is playing
	Off     = "off"
)

// Ways to get a new version, depending on how BeamServ-UI was installed.
const (
	BySelf    = "self"    // replaces its own file
	ByService = "service" // asks the service manager, as it may not write its own file
	ByDocker  = "docker"  // somebody has to pull a new image
	ByHand    = "hand"    // somebody has to download it, as the program may not write its own file
)

// TriggerFile within the data folder asks the systemd unit beamserv-ui-update to install the newest version.
const TriggerFile = "update-requested"

// Status is what the website shows.
type Status struct {
	Version   string `json:"version"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Way       string `json:"way"`
	Mode      string `json:"mode"`
	Checked   int64  `json:"checked"`
	Error     string `json:"error"`
}

// Checker looks for new versions of BeamServ-UI and of the BeamMP servers it runs itself.
type Checker struct {
	Program Program
	Source  Source
	// Restart ends the program so that the new version starts.
	Restart func()
	// Others updates the machines that belong to this website, if there are any.
	Others func(context.Context)

	way     string
	dataDir string
	site    *store.Site
	center  servers.Messenger
	servers *servers.Manager

	mu     sync.Mutex
	latest string
	at     time.Time
	err    error
}

func NewChecker(p Program, dataDir string, site *store.Site, center servers.Messenger, m *servers.Manager, restart func()) *Checker {
	return &Checker{Program: p, Source: GitHub, Restart: restart, way: way(), dataDir: dataDir, site: site, center: center, servers: m}
}

func (c *Checker) mode() string {
	mode := Tell
	c.site.Get(Setting, &mode)
	return mode
}

func way() string {
	switch {
	case os.Getenv("BEAMSERV_DOCKER") != "":
		return ByDocker
	case os.Getenv("BEAMSERV_SERVICE") != "":
		return ByService
	case !MayReplace():
		return ByHand
	}
	return BySelf
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{Version: c.Program.Version, Latest: c.latest, Available: Newer(c.latest, c.Program.Version), Way: c.way, Mode: c.mode()}
	if !c.at.IsZero() {
		s.Checked = c.at.Unix()
	}
	if c.err != nil {
		s.Error = c.err.Error()
	}
	return s
}

// Check asks for the newest version now.
func (c *Checker) Check(ctx context.Context) {
	latest, err := c.Source.Latest(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at, c.err = time.Now(), err
	if err == nil {
		c.latest = latest
	}
}

// Run looks once a day until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	var nextCheck time.Time
	installing := false // since the last check, waiting until nobody plays
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
		if c.mode() == Off {
			continue
		}
		if time.Now().After(nextCheck) {
			nextCheck = time.Now().Add(24 * time.Hour)
			c.Check(ctx)
			c.tell()
			installing = true
		}
		if installing && c.mode() == Auto && c.nobodyPlays() {
			installing = false
			c.installAll(ctx)
		}
	}
}

func (c *Checker) installAll(ctx context.Context) {
	if c.Others != nil {
		c.Others(ctx)
	}
	c.updateGameServers(ctx)
	if s := c.Status(); s.Available && (s.Way == BySelf || s.Way == ByService) && s.Version != "dev" {
		if err := c.Install(ctx); err != nil {
			slog.Warn("automatic update", "error", err)
		}
	}
}

// InstallQuietly looks for new versions and installs them, unless somebody plays.
func (c *Checker) InstallQuietly(ctx context.Context) {
	if c.Check(ctx); c.nobodyPlays() {
		c.installAll(ctx)
	}
}

// tell sends one notification per version.
func (c *Checker) tell() {
	s, told := c.Status(), ""
	c.site.Get("update_told", &told)
	if !s.Available || told == s.Latest {
		return
	}
	if err := c.site.Set("update_told", s.Latest); err != nil {
		slog.Error("remembering the version", "error", err)
		return
	}
	c.center.Send(notify.Message{Event: notify.NewVersion, Text: fmt.Sprintf("BeamServ-UI %s is available", s.Latest)})
}

func (c *Checker) nobodyPlays() bool {
	for _, s := range c.servers.All() {
		if len(s.State().Players()) > 0 {
			return false
		}
	}
	return true
}

// Install gets the newest version and restarts into it.
func (c *Checker) Install(ctx context.Context) error {
	switch c.way {
	case ByDocker:
		return errors.New("Docker installs new versions: docker compose pull && docker compose up -d")
	case ByHand:
		return errors.New("Download the new version from GitHub")
	case ByService:
		return os.WriteFile(filepath.Join(c.dataDir, TriggerFile), nil, 0o644)
	}
	installed, err := c.Program.Update(ctx, c.Source)
	if err != nil {
		return err
	}
	if installed == "" {
		return errors.New("This is the newest version already")
	}
	c.Restart()
	return nil
}

// updateGameServers keeps self-run BeamMP servers current, as players may not join outdated ones.
func (c *Checker) updateGameServers(ctx context.Context) {
	for _, s := range c.servers.All() {
		if s.Kind != config.Local {
			continue
		}
		if err := c.UpdateGameServer(ctx, s); err != nil {
			slog.Warn("updating the BeamMP server", "server", s.ID, "error", err)
		}
	}
}

// UpdateGameServer installs the newest BeamMP server if there is one, and restarts a running server.
func (c *Checker) UpdateGameServer(ctx context.Context, s *servers.Server) error {
	latest, err := game.LatestVersion(ctx)
	if err != nil {
		return err
	}
	have, err := game.InstalledVersion(ctx, s.Dir)
	if err != nil || !Newer(latest, have) {
		return err
	}
	if err := game.InstallServer(ctx, s.Dir, func(string, float64) {}); err != nil {
		return err
	}
	s.Audit("BeamServ-UI", "BeamMP server updated", latest, true)
	if s.Power().Status == game.Running {
		return s.Game.Signal(game.Restart)
	}
	return nil
}
