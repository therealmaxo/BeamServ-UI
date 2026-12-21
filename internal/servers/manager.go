package servers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Manager runs all servers from the configuration.
type Manager struct {
	ctx    context.Context // ends with the program
	config *config.Config
	site   *store.Site
	center *notify.Center

	mu      sync.Mutex
	servers []*Server
}

// Start opens all servers. They stop when Close is called.
func Start(ctx context.Context, c *config.Config, site *store.Site, center *notify.Center) (*Manager, error) {
	m := &Manager{ctx: ctx, config: c, site: site, center: center}
	for _, server := range c.Servers() {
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
	for _, other := range m.config.Servers() {
		if other.Dir == c.Dir {
			return nil, errors.New("This folder already belongs to another server")
		}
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
	if len(m.servers) < 2 {
		m.mu.Unlock()
		return errors.New("The last server cannot be removed")
	}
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
