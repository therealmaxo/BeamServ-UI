package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// Service runs on a machine without a website of its own. It answers what the website on another one asks.
// Whom to trust with what is decided there, so a request only has to prove that it comes from the website.
type Service struct {
	site     *Site
	identity *node.Identity
	outbox   node.Outbox
	routes   *http.ServeMux
}

func NewService(c *config.Config, db *store.Site, m *servers.Manager, updates *update.Checker, identity *node.Identity, outbox node.Outbox) *Service {
	s := &Site{config: c, db: db, servers: m, updates: updates, routes: http.NewServeMux(), isService: true}
	s.uploads.open = map[string]*upload{}
	s.identify = func(r *http.Request) *auth.User { return node.User(r, r.PathValue("server")) }
	s.routeServers()
	v := &Service{s, identity, outbox, s.routes}
	v.routes.HandleFunc("GET /node/hello", func(w http.ResponseWriter, r *http.Request) { reply(w, http.StatusOK, v.hello()) })
	v.routes.HandleFunc("GET /node/events", v.events)
	v.handle("POST /node/adding/{step}", v.adding)
	v.handle("DELETE /node/servers/{id}", v.remove)
	v.handle("GET /node/update", v.showUpdate)
	v.handle("POST /node/update", v.update)
	v.routes.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { refuse(w, errNotFound) })
	return v
}

func (v *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		reply(w, http.StatusOK, struct{}{})
	case !v.identity.Trusts(r):
		refuse(w, errSignedOut)
	default:
		v.routes.ServeHTTP(w, r)
	}
}

func (v *Service) handle(pattern string, h func(w http.ResponseWriter, r *http.Request) (any, error)) {
	v.routes.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		answer, err := h(w, r)
		if err != nil {
			refuse(w, err)
			return
		}
		if answer == nil {
			answer = struct{}{}
		}
		reply(w, http.StatusOK, answer)
	})
}

func (v *Service) hello() node.Hello {
	name, _ := os.Hostname()
	status := v.site.updates.Status()
	h := node.Hello{API: node.API, Name: name, Version: status.Version, Way: status.Way, Servers: v.servers()}
	if last, err := v.site.db.Audits(1<<62, 1); err == nil && len(last) > 0 {
		h.LastAudit = last[0].ID
	}
	return h
}

func (v *Service) servers() []node.Server {
	list := []node.Server{}
	for _, s := range v.site.servers.All() {
		_, console := s.Game.(game.Console)
		list = append(list, node.Server{
			ID: s.ID, Name: s.Name(), Kind: s.Kind, Status: s.Power().Status, Players: len(s.State().Players()), Console: console, PanelID: s.Panel.Server,
		})
	}
	return list
}

const (
	eventPause = time.Second
	heartbeat  = 15 * time.Second
)

// events tells the website all the time what is going on, one JSON object per line.
func (v *Service) events(w http.ResponseWriter, r *http.Request) {
	ask := &request{Request: r, w: w}
	after := ask.number("after", 0)
	out, line := http.NewResponseController(w), json.NewEncoder(w)
	send := func(e node.Event) bool {
		out.SetWriteDeadline(time.Now().Add(20 * time.Second))
		return line.Encode(e) == nil && out.Flush() == nil
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	var shown []node.Server
	var spoke time.Time
	for first := true; r.Context().Err() == nil; first = false {
		said := false
		if now := v.servers(); first || !slices.Equal(now, shown) {
			shown, said = now, true
			if !send(node.Event{Changed: true, Servers: now}) {
				return
			}
		}
		entries, err := v.site.db.AuditsAfter(after, 100)
		if err != nil {
			return
		}
		for _, entry := range entries {
			after, said = entry.ID, true
			if !send(node.Event{Audit: &entry}) {
				return
			}
		}
		for m := v.outbox.Next(); m != nil; m = v.outbox.Next() {
			said = true
			if !send(node.Event{Message: m}) {
				v.outbox.Send(*m)
				return
			}
		}
		if said {
			spoke = time.Now()
		} else if time.Since(spoke) > heartbeat {
			spoke = time.Now()
			if !send(node.Event{}) {
				return
			}
		}
		select {
		case <-r.Context().Done():
		case <-time.After(eventPause):
		}
	}
}

// adding answers the steps for a new server on this machine, see adding.go.
func (v *Service) adding(w http.ResponseWriter, r *http.Request) (any, error) {
	s := v.site
	var in serverInput
	if err := readJSON(w, r, &in); err != nil {
		return nil, err
	}
	switch r.PathValue("step") {
	case "defaults":
		return defaults(), nil
	case "find":
		return s.findFolders(in)
	case "browse":
		return browse(in)
	case "folder":
		return s.checkFolder(in)
	case "progress":
		return s.adding.progress(), nil
	case "start":
		if here := s.servers.WithPanelID(in.Panel.Server); here != nil && s.adopts(here, in) {
			return nil, s.adding.start(func(context.Context, game.Progress) (string, error) { return here.ID, nil })
		}
		plan, err := s.planOf(in)
		if err != nil {
			return nil, err
		}
		return nil, s.adding.start(func(ctx context.Context, progress game.Progress) (string, error) {
			return idOf(s.servers.Add(ctx, plan, progress))
		})
	}
	return nil, errNotFound
}

func (v *Service) remove(w http.ResponseWriter, r *http.Request) (any, error) {
	server := v.site.servers.Get(r.PathValue("id"))
	if server == nil {
		return nil, errNotFound
	}
	if err := v.site.servers.Remove(server); err != nil {
		return nil, invalid(err.Error())
	}
	return nil, nil
}

func (v *Service) update(w http.ResponseWriter, r *http.Request) (any, error) {
	var input struct{ Quiet bool }
	if err := readJSON(w, r, &input); err != nil {
		return nil, err
	}
	if input.Quiet {
		go v.site.updates.InstallQuietly(context.WithoutCancel(r.Context()))
		return nil, nil
	}
	if err := v.site.updates.Start(); err != nil {
		return nil, invalid(err.Error())
	}
	return nil, nil
}

func (v *Service) showUpdate(http.ResponseWriter, *http.Request) (any, error) {
	status := v.site.updates.Status()
	return updateView{status.Version, status.Progress}, nil
}
