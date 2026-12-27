package servers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Journal keeps who did what.
type Journal interface{ Audit(store.AuditEntry) }

// Messenger tells everybody who wants to know. It never blocks.
type Messenger interface{ Send(notify.Message) }

// Manager runs all servers from the configuration.
type Manager struct {
	ctx    context.Context // ends with the program
	config *config.Config
	site   Journal
	center Messenger

	mu      sync.Mutex
	servers []*Server
}

// Start opens all servers. They stop when Close is called.
func Start(ctx context.Context, c *config.Config, site Journal, center Messenger) (*Manager, error) {
	m := &Manager{ctx: ctx, config: c, site: site, center: center}
	for _, server := range c.Servers() {
		if twin := m.WithPanelID(server.Panel.Server); twin != nil {
			// Commands for one of them would reach the other
			slog.Warn("two servers have the same ID in the panel, remove one of them", "first", twin.ID, "second", server.ID)
		}
		if _, err := m.run(server); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *Manager) run(c config.Server) (*Server, error) {
	s, err := open(c, m.config.ServerData(c.ID), m.config.Limits, m.site, m.center)
	if err != nil {
		return nil, fmt.Errorf("server %s: %w", c.ID, err)
	}
	s.start(m.ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.servers = append(m.servers, s)
	return s, nil
}

// All returns the servers in the order they were added.
func (m *Manager) All() []*Server {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.servers)
}

// Get returns nil if there is no such server.
func (m *Manager) Get(id string) *Server {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.servers {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// WithFolder returns the server that uses this folder, or nil.
func (m *Manager) WithFolder(dir string) *Server {
	info, err := os.Stat(dir)
	for _, s := range m.All() {
		if s.Dir == dir {
			return s
		}
		if other, err2 := os.Stat(s.Dir); err == nil && err2 == nil && os.SameFile(info, other) {
			return s
		}
	}
	return nil
}

// WithPanelID returns the server with this ID in the panel, or nil.
func (m *Manager) WithPanelID(id string) *Server {
	for _, s := range m.All() {
		if s.Kind == config.Pterodactyl && id != "" && s.Panel.Server == id {
			return s
		}
	}
	return nil
}

func newID() string {
	raw := make([]byte, 4)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

// Add installs what a new server needs and takes it up.
func (m *Manager) Add(ctx context.Context, p Plan, progress game.Progress) (*Server, error) {
	c := config.Server{ID: newID(), Kind: p.Kind, Dir: p.Dir, Panel: p.Panel}
	if c.Kind == config.Local && c.Dir == "" {
		c.Dir = m.config.ServerData(c.ID) + "/game"
	}
	if m.WithFolder(c.Dir) != nil {
		return nil, errors.New("This folder already belongs to another server")
	}
	if c.Kind == config.Pterodactyl && m.WithPanelID(c.Panel.Server) != nil {
		return nil, errors.New("This server is already here")
	}
	changed, err := p.install(ctx, c, progress)
	if err != nil {
		return nil, err
	}
	if err := p.remember(m.config.ServerData(c.ID)); err != nil {
		return nil, err
	}
	if m.config.AddServer(c) != nil {
		return nil, errors.New("The settings cannot be saved")
	}
	s, err := m.run(c)
	if err != nil {
		return nil, err
	}
	if changed && p.Restart {
		if err := s.Game.Signal(game.Restart); err != nil {
			return s, err
		}
	}
	return s, nil
}

// Remove stops looking after a server. All of its files stay.
func (m *Manager) Remove(s *Server) error {
	m.mu.Lock()
	if s.ID == config.FixedID {
		m.mu.Unlock()
		return errors.New("This server is set in docker-compose.yml. Remove it there")
	}
	m.servers = slices.DeleteFunc(m.servers, func(x *Server) bool { return x == s })
	m.mu.Unlock()
	s.close()
	return m.config.RemoveServer(s.ID)
}

// Close stops everything, also the servers that run below BeamServ-UI.
func (m *Manager) Close() {
	var wait sync.WaitGroup
	for _, s := range m.All() {
		wait.Go(s.close)
	}
	wait.Wait()
}
