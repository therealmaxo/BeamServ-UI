package web

import (
	"context"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/pterodactyl"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
)

// Adding a server works the same way during the setup and later on.

// serverInput is what the form for a new server sends.
type serverInput struct {
	Kind  string
	Dir   string
	Panel struct {
		URL, Key, Server string
		Like             string // ID of a server whose access to the panel is used again
	}
	Database  config.Database // so that accounts of the panel can sign in, optional
	Options   game.Options
	GameOwner string
	Restart   bool
	Path      string // of a folder to look into
}

func (s *Site) panelOf(in serverInput) (config.Panel, error) {
	p := config.Panel{URL: strings.TrimRight(strings.TrimSpace(in.Panel.URL), "/"), Key: strings.TrimSpace(in.Panel.Key)}
	if like := s.servers.Get(in.Panel.Like); like != nil {
		p = like.Panel
	}
	p.Server = in.Panel.Server
	if !strings.HasPrefix(p.URL, "http://") && !strings.HasPrefix(p.URL, "https://") {
		return p, invalid("The address starts with http:// or https://")
	}
	return p, nil
}

func (s *Site) planOf(in serverInput) (servers.Plan, error) {
	plan := servers.Plan{Kind: in.Kind, Dir: strings.TrimSpace(in.Dir), Restart: in.Restart, Options: in.Options}
	if in.GameOwner != "" {
		player, err := cleanName(in.GameOwner)
		if err != nil {
			return plan, invalid("Invalid BeamMP name")
		}
		plan.GameOwner = player
	}
	if in.Kind == config.Pterodactyl {
		panel, err := s.panelOf(in)
		if err != nil {
			return plan, err
		}
		if s.servers.WithPanelID(panel.Server) != nil {
			return plan, invalid("This server is already here")
		}
		plan.Panel, plan.Options = panel, game.Options{}
	} else if err := cleanOptions(&plan.Options); err != nil {
		return plan, err
	}
	if err := plan.Check(); err != nil {
		return plan, invalid(err.Error())
	}
	return plan, nil
}

func cleanOptions(o *game.Options) (err error) {
	if o.Name, err = cleanText(o.Name, 100); err != nil {
		return err
	}
	if o.Name == "" {
		o.Name = "BeamMP Server"
	}
	if !mapFile.MatchString(o.Map) {
		o.Map = "/levels/gridmap_v2/info.json"
	}
	o.AuthKey = strings.TrimSpace(o.AuthKey)
	if o.Port < 1024 || o.Port > 65535 {
		return invalid("The port must be between 1024 and 65535")
	}
	o.MaxPlayers = min(max(o.MaxPlayers, 1), 200)
	o.MaxCars = min(max(o.MaxCars, 1), 1000)
	return nil
}

// defaults help to fill in the form.
func defaults() map[string]any {
	unsupported := ""
	if err := game.Supported(); err != nil {
		unsupported = err.Error()
	}
	return map[string]any{"unsupported": unsupported, "port": servers.FreePort()}
}

func (s *Site) panelServers(in serverInput) (any, error) {
	panel, err := s.panelOf(in)
	if err != nil {
		return nil, err
	}
	list, err := pterodactyl.NewClient(panel).Servers()
	if err != nil {
		return nil, invalid(err.Error())
	}
	if len(list) == 0 {
		return nil, invalid("The key sees no server. In the Pterodactyl panel, add its user to the game server under Users")
	}
	offers := []panelServer{}
	for _, one := range list {
		offer := panelServer{ServerName: one}
		if here := s.servers.WithPanelID(one.ID); here != nil {
			offer.Used = here.Name()
		}
		offers = append(offers, offer)
	}
	return offers, nil
}

// panelServer is a server in the panel that could be added.
type panelServer struct {
	pterodactyl.ServerName
	Used string `json:"used,omitempty"` // how it is called here, if it was added before
}

// findFolders looks for the folder of the chosen server, see servers.FindFolders.
func (s *Site) findFolders(in serverInput) (any, error) {
	panel, err := s.panelOf(in)
	if err != nil {
		return nil, err
	}
	client := pterodactyl.NewClient(panel)
	files, _ := client.Names("/") // without, only the name of a folder tells
	mods, _ := client.Names("/Resources/Client")
	node, address := client.Node()
	folders := servers.FindFolders(panel.Server, func(dir string) bool {
		return looksLike(dir, files, 3) || looksLike(config.Server{Dir: dir}.ModDir(), mods, 2)
	})
	for i, found := range folders {
		if here := s.servers.WithFolder(found.Path); here != nil {
			folders[i].Used = here.Name()
		}
	}
	answer := map[string]any{
		"folders": folders,
		"node":    node, "address": address, // where the files are
		"docker": os.Getenv("BEAMSERV_DOCKER") != "",
	}
	if locked := servers.Locked(); len(locked) > 0 {
		answer["locked"] = locked
		answer["unlock"] = unlock(locked)
	}
	return answer, nil
}

// unlock is what somebody has to enter on the machine so that this program may open the folders.
func unlock(locked []string) string {
	if runtime.GOOS != "linux" || os.Getenv("BEAMSERV_DOCKER") != "" {
		return ""
	}
	group := strconv.Itoa(os.Getgid())
	if g, err := user.LookupGroupId(group); err == nil {
		group = g.Name
	}
	folders := strings.Join(locked, " ")
	return "sudo chgrp " + group + " " + folders + "\nsudo chmod g+rx " + folders
}

// looksLike tells whether a folder holds what the panel shows: the same names and sizes, at least as many as given.
func looksLike(dir string, shown map[string]int64, atLeast int) bool {
	entries, err := os.ReadDir(dir)
	if err != nil || len(shown) == 0 {
		return false
	}
	same := 0
	for _, e := range entries {
		size, ok := shown[e.Name()]
		if !ok {
			continue
		}
		if info, err := e.Info(); err == nil && (e.IsDir() && size < 0 || !e.IsDir() && info.Size() == size) {
			same++
		}
	}
	return same >= atLeast && same*10 >= max(len(entries), len(shown))*8
}

func browse(in serverInput) (any, error) {
	listing, err := servers.Browse(strings.TrimSpace(in.Path))
	if err != nil {
		return nil, invalid(err.Error())
	}
	return listing, nil
}

func (s *Site) checkFolder(in serverInput) (any, error) {
	dir := strings.TrimSpace(in.Dir)
	if filepath.IsAbs(dir) {
		dir = servers.ServerFolder(dir, in.Panel.Server)
	}
	if here := s.servers.WithFolder(dir); here != nil {
		return nil, invalid("This folder already belongs to another server")
	}
	mods, err := servers.CheckFolder(dir)
	if err != nil {
		return nil, invalid(err.Error())
	}
	return map[string]any{"dir": dir, "mods": mods}, nil
}

// checkDatabase makes sure that panel accounts could sign in with these details.
func (s *Site) checkDatabase(in serverInput) error {
	accounts, err := pterodactyl.OpenAccounts(in.Database, s.config.Servers)
	if err == nil {
		defer accounts.Close()
		err = accounts.Test(in.Panel.Server)
	}
	if err != nil {
		return invalid(err.Error())
	}
	return nil
}

func (s *Site) useDatabase(d config.Database) error {
	if d.Host == "" {
		return nil
	}
	if err := s.config.SetPanelDB(d); err != nil {
		return err
	}
	return s.connectPanel()
}

// ---------------------------------------------------------------- Progress

// installation runs in the background, as downloads take a while.
type installation struct {
	mu    sync.Mutex
	state installState
}

type installState struct {
	Busy   bool    `json:"busy"`
	Done   bool    `json:"done"`
	Step   string  `json:"step"`
	Part   float64 `json:"part"`
	Error  string  `json:"error,omitempty"`
	Server string  `json:"server,omitempty"` // ID, when done
}

func (i *installation) progress() installState {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state
}

// start runs the work unless something is running already.
func (i *installation) start(work func(context.Context, game.Progress) (*servers.Server, error)) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state.Busy {
		return refusal{409, "Another server is being added right now"}
	}
	i.state = installState{Busy: true}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		server, err := work(ctx, func(step string, part float64) {
			i.mu.Lock()
			defer i.mu.Unlock()
			i.state.Step, i.state.Part = step, part
		})
		i.mu.Lock()
		defer i.mu.Unlock()
		i.state = installState{Done: err == nil}
		if err != nil {
			slog.Warn("adding a server", "error", err)
			i.state.Error = err.Error()
		}
		if server != nil {
			i.state.Server = server.ID
		}
	}()
	return nil
}

// ---------------------------------------------------------------- Routes for another server

// knownPanel is a panel with a key that managed servers use already.
type knownPanel struct {
	ID      string   `json:"id"` // of one of these servers, see serverInput
	URL     string   `json:"url"`
	Servers []string `json:"servers"` // names

	access config.Panel
}

func (s *Site) addingDefaults(r *request) (any, error) {
	d := defaults()
	panels := []*knownPanel{}
	for _, server := range s.servers.All() {
		if server.Kind != config.Pterodactyl {
			continue
		}
		access := server.Panel
		access.Server = ""
		i := slices.IndexFunc(panels, func(p *knownPanel) bool { return p.access == access })
		if i < 0 {
			i = len(panels)
			panels = append(panels, &knownPanel{ID: server.ID, URL: access.URL, access: access})
		}
		panels[i].Servers = append(panels[i].Servers, server.Name())
	}
	d["panels"], d["accounts"] = panels, s.auth.HasPanel()
	return d, nil
}

func (s *Site) addingPanel(r *request) (any, error) {
	var in serverInput
	if err := r.read(&in); err != nil {
		return nil, err
	}
	return s.panelServers(in)
}

func (s *Site) addingFind(r *request) (any, error) {
	var in serverInput
	if err := r.read(&in); err != nil {
		return nil, err
	}
	return s.findFolders(in)
}

func (s *Site) addingBrowse(r *request) (any, error) {
	var in serverInput
	if err := r.read(&in); err != nil {
		return nil, err
	}
	return browse(in)
}

func (s *Site) addingFolder(r *request) (any, error) {
	var in serverInput
	if err := r.read(&in); err != nil {
		return nil, err
	}
	return s.checkFolder(in)
}

func (s *Site) addingStart(r *request) (any, error) {
	var in serverInput
	if err := r.read(&in); err != nil {
		return nil, err
	}
	plan, err := s.planOf(in)
	if err != nil {
		return nil, err
	}
	return nil, s.adding.start(func(ctx context.Context, progress game.Progress) (*servers.Server, error) {
		server, err := s.servers.Add(ctx, plan, progress)
		if server != nil {
			s.audit(r.user.Name, "Server added", server.Name(), true)
		}
		return server, err
	})
}

func (s *Site) addingProgress(r *request) (any, error) { return s.adding.progress(), nil }

func (s *Site) removeServer(r *request) (any, error) {
	name := r.server.Name()
	if err := s.servers.Remove(r.server); err != nil {
		return nil, invalid(err.Error())
	}
	s.audit(r.user.Name, "Server removed", name, true)
	return nil, nil
}

type serverView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Players int    `json:"players"`
	Console bool   `json:"console"` // the website can show its output
}

func (s *Site) listServers(r *request) (any, error) {
	views := []serverView{}
	for _, server := range s.servers.All() {
		if !r.user.Sees(server.ID) {
			continue
		}
		_, console := server.Game.(game.Console)
		views = append(views, serverView{server.ID, server.Name(), server.Kind, server.Power().Status, len(server.State().Players()), console})
	}
	return views, nil
}
