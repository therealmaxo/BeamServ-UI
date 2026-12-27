// Package config holds the settings: read from config.json, overridden by environment variables.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	Pterodactyl = "pterodactyl" // an existing server in a Pterodactyl panel
	Local       = "local"       // BeamServ-UI runs the BeamMP server itself
)

const gigabyte = 1 << 30

// Panel is the access to one server in a Pterodactyl panel.
type Panel struct {
	URL    string `json:"url"`
	Host   string `json:"host,omitempty"` // Host header, if the panel has another name internally
	Key    string `json:"key"`
	Server string `json:"server"` // UUID
}

// Database is read-only access to the panel database, so that panel accounts can sign in.
type Database struct {
	Host string `json:"host"`
	User string `json:"user"`
	Pass string `json:"pass"`
	Name string `json:"name"`
}

// Server is one managed game server.
type Server struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Dir   string `json:"dir"` // contains Resources/
	Panel Panel  `json:"panel,omitzero"`
}

func (s Server) ModDir() string     { return filepath.Join(s.Dir, "Resources", "Client") }
func (s Server) StagingDir() string { return filepath.Join(s.Dir, ".staging") }
func (s Server) TrashDir() string   { return filepath.Join(s.Dir, ".trash") }

// Node is another machine that runs game servers, see package node.
type Node struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Addresses []string     `json:"addresses"` // the one that worked last comes first
	Key       string       `json:"key"`
	Print     string       `json:"fingerprint"`
	Panel     Panel        `json:"panel,omitzero"` // access that was used for the last server there, without a server
	Servers   []NodeServer `json:"servers"`        // as last seen, so that they are known while the machine is off
}

// NodeServer is a game server on another machine.
type NodeServer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	PanelID string `json:"panelId,omitempty"`
	Console bool   `json:"console,omitempty"`
}

type Limits struct {
	Upload      int64 // bytes of one uploaded or fetched file
	Unpacked    int64 // bytes of one unpacked archive
	FreeSpace   int64 // bytes that stay free in the mod folder
	TrashDays   int64
	SourceAge   int64 // seconds a file in the cloud must be unchanged
	SourceEvery int64 // seconds between two looks into the cloud
	StatsDays   int64 // days the statistics go back, 0 turns them off
}

// content is what config.json contains.
type content struct {
	Listen  string   `json:"listen,omitempty"`
	Origin  string   `json:"origin,omitempty"`
	PanelDB Database `json:"panelDatabase,omitzero"`
	Servers []Server `json:"servers"`
	Nodes   []Node   `json:"nodes,omitempty"`
}

type Config struct {
	DataDir string
	Listen  string // empty if nothing is set
	Origin  string // fixed public address; empty means any
	Title   string
	Limits  Limits

	mu    sync.Mutex
	file  content
	fixed *Server // the server described by environment variables
}

// FixedID is the ID of the server that environment variables describe.
const FixedID = "main"

func Load(dataDir string) (*Config, error) {
	c := &Config{DataDir: dataDir}
	raw, err := os.ReadFile(c.path())
	if err == nil {
		err = json.Unmarshal(raw, &c.file)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	c.Listen = env("LISTEN", c.file.Listen)
	c.Origin = strings.TrimRight(env("ORIGIN", c.file.Origin), "/")
	c.Title = env("TITLE", "")
	if key, server := env("PANEL_KEY", ""), env("SERVER_UUID", ""); key != "" && server != "" {
		c.fixed = &Server{
			ID: FixedID, Kind: Pterodactyl, Dir: env("SHARE_DIR", ""),
			Panel: Panel{URL: strings.TrimRight(env("PANEL_URL", ""), "/"), Host: env("PANEL_HOST", ""), Key: key, Server: server},
		}
	}
	c.Limits = Limits{
		Upload:      envInt("MAX_UPLOAD_GB", 25) * gigabyte,
		Unpacked:    envInt("MAX_UNPACKED_GB", 80) * gigabyte,
		FreeSpace:   envInt("MIN_FREE_GB", 5) * gigabyte,
		TrashDays:   envInt("TRASH_DAYS", 30),
		SourceAge:   envInt("SOURCE_AGE", 900),
		SourceEvery: envInt("SOURCE_EVERY", 120),
		StatsDays:   envInt("STATS_DAYS", 400),
	}
	return c, nil
}

// Ready tells whether the setup is done.
func (c *Config) Ready() bool { return len(c.Servers())+len(c.Nodes()) > 0 }

// Secure tells whether the website is only reachable over HTTPS.
func (c *Config) Secure() bool { return strings.HasPrefix(c.Origin, "https://") }

// ServerData is where BeamServ-UI keeps its own files about a server.
func (c *Config) ServerData(id string) string { return filepath.Join(c.DataDir, "servers", id) }

func (c *Config) Servers() []Server {
	c.mu.Lock()
	defer c.mu.Unlock()
	var all []Server
	if c.fixed != nil {
		all = append(all, *c.fixed)
	}
	return append(all, c.file.Servers...)
}

func (c *Config) AddServer(s Server) error {
	return c.change(func(f *content) { f.Servers = append(slices.Clone(f.Servers), s) })
}

// RemoveServer forgets a server. The one given by environment variables stays.
func (c *Config) RemoveServer(id string) error {
	return c.change(func(f *content) {
		f.Servers = slices.DeleteFunc(slices.Clone(f.Servers), func(s Server) bool { return s.ID == id })
	})
}

func (c *Config) Nodes() []Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.file.Nodes)
}

// SaveNode adds a machine or replaces what is known about it.
func (c *Config) SaveNode(n Node) error {
	return c.change(func(f *content) {
		f.Nodes = slices.Clone(f.Nodes)
		if i := slices.IndexFunc(f.Nodes, func(x Node) bool { return x.ID == n.ID }); i >= 0 {
			f.Nodes[i] = n
			return
		}
		f.Nodes = append(f.Nodes, n)
	})
}

func (c *Config) RemoveNode(id string) error {
	return c.change(func(f *content) {
		f.Nodes = slices.DeleteFunc(slices.Clone(f.Nodes), func(n Node) bool { return n.ID == id })
	})
}

func (c *Config) PanelDB() Database {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.file.PanelDB
	return Database{Host: env("DB_HOST", d.Host), User: env("DB_USER", d.User), Pass: env("DB_PASS", d.Pass), Name: env("DB_NAME", d.Name)}
}

func (c *Config) SetPanelDB(d Database) error {
	return c.change(func(f *content) { f.PanelDB = d })
}

func (c *Config) path() string { return filepath.Join(c.DataDir, "config.json") }

// change saves the new content and only then uses it. The file is replaced as a whole, so it is never half written.
func (c *Config) change(edit func(*content)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.file
	edit(&next)
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(c.path()+".tmp", raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(c.path()+".tmp", c.path()); err != nil {
		return err
	}
	c.file = next
	return nil
}

func env(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return fallback
}

func envInt(name string, fallback int64) int64 {
	if v, err := strconv.ParseInt(os.Getenv(name), 10, 64); err == nil {
		return v
	}
	return fallback
}
