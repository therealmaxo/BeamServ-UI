package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// Game servers on other machines: requests about them go to the node there.

// elsewhere turns an error of a node into one that visitors may read.
func elsewhere(err error) error {
	var refused node.Refused
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refused):
		return refusal{refused.Status, refused.Message}
	}
	return refusal{http.StatusBadGateway, err.Error()}
}

// forward passes a request on to the machine of the server, together with who asks and what they may do.
func (s *Site) forward(r *request) error {
	session, online := r.node.Session()
	if !online {
		return refusal{http.StatusBadGateway, node.ErrAway.Error()}
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(session, cancel)()
	if r.Header.Get("Upgrade") != "" {
		if !s.sameOrigin(r.Request) {
			return errForbidden
		}
		go s.guard(ctx, cancel, r)
	}
	var w http.ResponseWriter = r.w
	if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/mods/") {
		w = &throttled{r.w, ctx, &s.throttle}
	}
	proxy := httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			for _, private := range []string{"Cookie", "Origin", "Referer"} {
				p.Out.Header.Del(private)
			}
			r.node.Sign(p.Out)
			node.SetUser(p.Out.Header, r.user, r.serverID)
		},
		Transport:     r.node.Stream,
		FlushInterval: -1,
		ModifyResponse: func(answer *http.Response) error {
			answer.Header.Del("Set-Cookie")
			if answer.StatusCode == http.StatusUnauthorized { // about the website, not about the visitor
				return errors.New("the key is wrong")
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			refuse(w, refusal{http.StatusBadGateway, node.ErrAway.Error()})
		},
		ErrorLog: log.New(io.Discard, "", 0),
	}
	proxy.ServeHTTP(w, r.Request.WithContext(ctx))
	return errAnswered
}

// guard ends a standing connection as soon as its visitor may no longer see the server.
func (s *Site) guard(ctx context.Context, cancel context.CancelFunc, r *request) {
	check := time.NewTicker(10 * time.Second)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			if user := s.identify(r.Request); user == nil || !user.Sees(r.serverID) {
				cancel()
				return
			}
		}
	}
}

// knows tells whether there is such a server, here or on another machine.
func (s *Site) knows(id string) bool {
	n, _ := s.nodes.Server(id)
	return n != nil || s.servers.Get(id) != nil
}

// everyServer lists all servers, as far as accounts of the panel need to know them.
func (s *Site) everyServer() []config.Server {
	all := s.config.Servers()
	for _, n := range s.nodes.All() {
		for _, x := range n.Info().Servers {
			all = append(all, config.Server{ID: x.ID, Kind: x.Kind, Panel: config.Panel{Server: x.PanelID}})
		}
	}
	return all
}

// nameByPanelID tells how a server from the panel is called here, or nothing if it is new.
func (s *Site) nameByPanelID(id string) string {
	if here := s.servers.WithPanelID(id); here != nil {
		return here.Name()
	}
	_, there := s.nodes.WithPanelID(id)
	return there.Name
}

// ---------------------------------------------------------------- Adding a server there

// there lets the chosen machine answer a step, or this one if none is chosen.
func (s *Site) there(ctx context.Context, step string, in serverInput, here func(serverInput) (any, error)) (any, error) {
	if in.Node == "" {
		return here(in)
	}
	n, err := s.nodes.Reach(ctx, in.Node)
	if err != nil {
		return nil, elsewhere(err)
	}
	return s.askThere(ctx, n, step, in)
}

func (s *Site) askThere(ctx context.Context, n *node.Node, step string, in serverInput) (any, error) {
	if in.Kind == config.Pterodactyl {
		panel, err := s.panelOf(in)
		if err != nil {
			return nil, err
		}
		in.Panel.URL, in.Panel.Key, in.Panel.Like = panel.URL, panel.Key, ""
	}
	in.Database, in.Node = config.Database{}, ""
	var answer json.RawMessage
	if err := n.Ask(ctx, http.MethodPost, "/node/adding/"+step, in, &answer); err != nil {
		return nil, elsewhere(err)
	}
	return answer, nil
}

// findEverywhere looks on this machine and, if the folder is not here, on all others.
func (s *Site) findEverywhere(ctx context.Context, in serverInput) (any, error) {
	here, err := s.findFolders(in)
	if err != nil || here.sure() {
		return here, err
	}
	for _, n := range s.nodes.All() {
		info := n.Info()
		if !info.Online {
			continue
		}
		raw, err := s.askThere(ctx, n, "find", in)
		var there found
		if err != nil || json.Unmarshal(raw.(json.RawMessage), &there) != nil || !there.sure() {
			continue
		}
		there.Machine, there.MachineName = info.ID, info.Name
		return there, nil
	}
	return here, nil
}

// addThere adds a server on another machine and waits until that is done.
func (s *Site) addThere(ctx context.Context, in serverInput, progress game.Progress) (id string, err error) {
	n, err := s.nodes.Reach(ctx, in.Node)
	if err != nil {
		return "", err
	}
	if _, err := s.askThere(ctx, n, "start", in); err != nil {
		return "", err
	}
	for state := (installState{Busy: true}); state.Busy; {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(700 * time.Millisecond):
		}
		if err := n.Ask(ctx, http.MethodPost, "/node/adding/progress", serverInput{}, &state); err != nil {
			return "", err
		}
		progress(state.Step, state.Part)
		if !state.Busy {
			id = state.Server
			if state.Error != "" {
				err = errors.New(state.Error)
			}
		}
	}
	if id == "" {
		return "", err
	}
	if panel, err := s.panelOf(in); err == nil && in.Kind == config.Pterodactyl {
		n.UsePanel(panel)
	}
	if problem := errors.Join(n.Refresh(ctx), s.nodes.Keep(n)); problem != nil {
		return "", problem
	}
	return id, err
}

// ---------------------------------------------------------------- Routes for the machines

func (s *Site) listNodes(r *request) (any, error) {
	list := []node.Info{}
	for _, n := range s.nodes.All() {
		list = append(list, n.Info())
	}
	return list, nil
}

func (s *Site) addNode(r *request) (any, error) {
	var input struct{ Code string }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	n, err := s.nodes.Reach(r.Context(), input.Code)
	if err != nil {
		return nil, elsewhere(err)
	}
	for _, x := range n.Info().Servers {
		if s.servers.Get(x.ID) != nil {
			return nil, invalid("This is the machine of the website itself")
		}
	}
	if err := s.nodes.Keep(n); err != nil {
		return nil, err
	}
	s.audit(r.user.Name, "Machine connected", n.Info().Name, true)
	return n.Info(), nil
}

func (s *Site) removeNode(r *request) (any, error) {
	n := s.nodes.Get(r.PathValue("id"))
	if n == nil {
		return nil, errNotFound
	}
	info := n.Info()
	if len(s.everyServer()) == len(info.Servers) {
		return nil, invalid("The last server cannot be removed")
	}
	if err := s.nodes.Remove(n); err != nil {
		return nil, err
	}
	s.audit(r.user.Name, "Machine removed", info.Name, true)
	return nil, nil
}

// updateView is what somebody needs who waits for an update.
type updateView struct {
	Version  string       `json:"version"` // of the program that answers
	Progress update.State `json:"progress"`
}

func (s *Site) showNodeUpdate(r *request) (any, error) {
	n := s.nodes.Get(r.PathValue("id"))
	if n == nil {
		return nil, errNotFound
	}
	var now updateView
	if err := n.Ask(r.Context(), http.MethodGet, "/node/update", nil, &now); err != nil {
		return nil, elsewhere(err)
	}
	return now, nil
}

func (s *Site) updateNode(r *request) (any, error) {
	n := s.nodes.Get(r.PathValue("id"))
	if n == nil {
		return nil, errNotFound
	}
	if err := n.Ask(r.Context(), http.MethodPost, "/node/update", struct{}{}, nil); err != nil {
		return nil, elsewhere(err)
	}
	s.audit(r.user.Name, "Update started", n.Info().Name, true)
	return nil, nil
}

// UpdateNodes asks all machines to update as soon as nobody plays there.
func UpdateNodes(ctx context.Context, m *node.Manager) {
	for _, n := range m.All() {
		if i := n.Info(); i.Online || i.Foreign {
			n.Ask(ctx, http.MethodPost, "/node/update", map[string]bool{"Quiet": true}, nil)
		}
	}
}
