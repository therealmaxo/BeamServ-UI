// Package web is the website and its API.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/pterodactyl"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// Site answers all requests. Until there is a server, it offers nothing but the setup.
type Site struct {
	config  *config.Config
	db      *store.Site
	auth    *auth.Auth
	servers *servers.Manager
	center  *notify.Center
	updates *update.Checker
	nodes   *node.Manager // other machines

	identify  func(*http.Request) *auth.User // who is asking, or nil
	isService bool                           // belongs to a website on another machine, see Service

	setup    *setup
	adding   installation
	routes   *http.ServeMux
	throttle throttle
	uploads  uploads
}

func New(c *config.Config, db *store.Site, a *auth.Auth, m *servers.Manager, center *notify.Center, updates *update.Checker, nodes *node.Manager) (*Site, error) {
	s := &Site{config: c, db: db, auth: a, servers: m, center: center, updates: updates, nodes: nodes, routes: http.NewServeMux()}
	s.identify = func(r *http.Request) *auth.User { return s.auth.Session(s.token(r)) }
	s.uploads.open = map[string]*upload{}
	s.throttle.set(s.downloadRate())
	if err := s.connectPanel(); err != nil {
		return nil, err
	}
	var err error
	if s.setup, err = newSetup(s); err != nil {
		return nil, err
	}
	s.route()
	return s, nil
}

// SetupCode is needed for the setup. It is empty if that is done.
func (s *Site) SetupCode() string { return s.setup.code }

// connectPanel lets accounts of the panel sign in, if its database is known.
func (s *Site) connectPanel() error {
	database := s.config.PanelDB()
	if database.Host == "" {
		return nil
	}
	accounts, err := pterodactyl.OpenAccounts(database, s.everyServer)
	if err != nil {
		return err
	}
	s.auth.UseDirectory(accounts)
	return nil
}

// ---------------------------------------------------------------- Routes

// What a route asks for, besides the rights in package auth.
const (
	anybody = ""      // who is signed in
	owner   = "owner" // of the website
)

func (s *Site) route() {
	s.routes.HandleFunc("GET /api/hello", s.hello)
	s.routes.HandleFunc("POST /api/login", s.login)
	s.routes.HandleFunc("/api/", s.notFound)

	s.handle("POST /api/logout", anybody, s.logout)
	s.handle("GET /api/me", anybody, s.me)
	s.handle("POST /api/profile", anybody, s.saveProfile)
	s.handle("POST /api/profile/password", anybody, s.savePassword)
	s.handle("POST /api/profile/stay", anybody, s.saveStay)
	s.handle("GET /api/profile/devices", anybody, s.listDevices)
	s.handle("POST /api/profile/signout", anybody, s.signOutOthers)
	s.handle("DELETE /api/profile/devices/{id}", anybody, s.signOutDevice)

	s.handle("GET /api/accounts", auth.Accounts, s.listAccounts)
	s.handle("POST /api/accounts", auth.Accounts, s.saveAccount)
	s.handle("DELETE /api/accounts/{id}", auth.Accounts, s.deleteAccount)
	s.handle("GET /api/audit", auth.Accounts, s.listAudit)

	s.handle("GET /api/site", owner, s.showSite)
	s.handle("POST /api/site", owner, s.saveSite)
	s.handle("GET /api/update", owner, s.showUpdate)
	s.handle("POST /api/update/check", owner, s.checkUpdate)
	s.handle("POST /api/update/install", owner, s.installUpdate)
	s.handle("GET /api/channels", owner, s.listChannels)
	s.handle("POST /api/channels", owner, s.saveChannel)
	s.handle("POST /api/channels/test", owner, s.testChannel)
	s.handle("DELETE /api/channels/{id}", owner, s.deleteChannel)

	s.handle("GET /api/nodes", owner, s.listNodes)
	s.handle("POST /api/nodes", owner, s.addNode)
	s.handle("DELETE /api/nodes/{id}", owner, s.removeNode)
	s.handle("GET /api/nodes/{id}/update", owner, s.showNodeUpdate)
	s.handle("POST /api/nodes/{id}/update", owner, s.updateNode)

	s.handle("GET /api/servers", anybody, s.listServers)
	s.handle("GET /api/adding", owner, s.addingDefaults)
	s.handle("POST /api/adding/defaults", owner, s.addingDefaultsThere)
	s.handle("POST /api/adding/panel", owner, s.addingPanel)
	s.handle("POST /api/adding/folder", owner, s.addingFolder)
	s.handle("POST /api/adding/find", owner, s.addingFind)
	s.handle("POST /api/adding/browse", owner, s.addingBrowse)
	s.handle("POST /api/adding/start", owner, s.addingStart)
	s.handle("GET /api/adding/progress", owner, s.addingProgress)
	s.handle(removing, owner, s.removeServer)
	s.routeServers()
}

// routeServers holds everything about one game server. If that is on another machine, the same routes there answer.
func (s *Site) routeServers() {
	s.handle("GET /api/servers/{server}/live", anybody, s.live)
	s.handle("POST /api/servers/{server}/command", anybody, s.command)
	s.handle("POST /api/servers/{server}/power", anybody, s.power)
	s.handle("GET /api/servers/{server}/stats", anybody, s.stats)
	s.handle("GET /api/servers/{server}/console", owner, s.readConsole)
	s.handle("POST /api/servers/{server}/console", owner, s.writeConsole)
	s.handle("GET /api/servers/{server}/program", owner, s.showProgram)
	s.handle("POST /api/servers/{server}/program", owner, s.updateProgram)

	s.handle("POST /api/servers/{server}/uploads", auth.Upload, s.startUpload)
	s.handle("PUT /api/servers/{server}/uploads/{key}", auth.Upload, s.continueUpload)
	s.handle("POST /api/servers/{server}/uploads/{key}", auth.Upload, s.finishUpload)
	s.handle("DELETE /api/servers/{server}/uploads/{key}", auth.Upload, s.cancelUpload)
	s.handle("GET /api/servers/{server}/mods/{file}", auth.Download, s.downloadMod)
	s.handle("DELETE /api/servers/{server}/mods/{file}", auth.Delete, s.deleteMod)
	s.handle("POST /api/servers/{server}/mods/reload", auth.Upload, s.reloadMods)
	s.handle("GET /api/servers/{server}/trash", auth.Delete, s.listTrash)
	s.handle("POST /api/servers/{server}/trash/{id}", auth.Delete, s.restoreMod)
	s.handle("POST /api/servers/{server}/jobs/hide", auth.Upload, s.hideJobs)
	s.handle("GET /api/servers/{server}/thumbs/{key}", anybody, s.showThumb)
	s.handle("GET /api/servers/{server}/sources", owner, s.listSources)
	s.handle("POST /api/servers/{server}/sources", owner, s.saveSource)
	s.handle("DELETE /api/servers/{server}/sources/{id}", owner, s.deleteSource)
}

// removing is the only route about a server that the website answers itself, even if the server is elsewhere.
const removing = "DELETE /api/servers/{server}"

// request is a request by somebody who is signed in and has the right for it.
type request struct {
	*http.Request
	w    http.ResponseWriter
	user *auth.User

	// Only on routes with {server}
	serverID string
	server   *servers.Server // nil if it is on another machine
	node     *node.Node      // that machine
}

type handler func(r *request) (answer any, err error)

// errAnswered means that the handler has written the answer itself.
var errAnswered = errors.New("answered")

var (
	errSignedOut = refusal{401, "Not signed in"}
	errForbidden = refusal{403, "You are not allowed to do that"}
	errNotFound  = refusal{404, "Not found"}
)

func (s *Site) handle(pattern, right string, h handler) {
	s.routes.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		answer, err := s.call(h, right, w, r)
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

func (s *Site) call(h handler, right string, w http.ResponseWriter, r *http.Request) (any, error) {
	user := s.identify(r)
	if user == nil {
		return nil, errSignedOut
	}
	ask := &request{Request: r, w: w, user: user}
	if id := r.PathValue("server"); id != "" {
		ask.serverID, ask.server = id, s.servers.Get(id)
		if ask.server == nil {
			ask.node, _ = s.nodes.Server(id)
		}
		if ask.server == nil && ask.node == nil || !user.Sees(id) {
			return nil, errNotFound
		}
	}
	if !ask.may(right) {
		return nil, errForbidden
	}
	if ask.node != nil && r.Pattern != removing {
		return nil, s.forward(ask)
	}
	return h(ask)
}

// may tells whether the user has a right, on the server of the request or else on any.
func (r *request) may(right string) bool {
	switch {
	case right == anybody || r.user.Owner:
		return true
	case right == owner:
		return false
	case r.serverID != "":
		return r.user.Can(r.serverID, right)
	}
	for id := range r.user.Rights {
		if r.user.Can(id, right) {
			return true
		}
	}
	return false
}

// read decodes the JSON in the body of the request.
func (r *request) read(into any) error { return readJSON(r.w, r.Request, into) }

func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(20 * time.Second))
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(into); err != nil {
		return invalid("Invalid request")
	}
	return nil
}

func (r *request) id() int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (r *request) number(key string, fallback int64) int64 {
	if n, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64); err == nil {
		return n
	}
	return fallback
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, err error) {
	var r refusal
	switch {
	case errors.Is(err, errAnswered), errors.Is(err, context.Canceled):
	case errors.As(err, &r):
		reply(w, r.status, map[string]string{"error": r.message})
	default:
		slog.Error("request", "error", err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "That did not work"})
	}
}

func (s *Site) notFound(w http.ResponseWriter, r *http.Request) {
	if s.auth.Session(s.token(r)) == nil {
		refuse(w, errSignedOut)
		return
	}
	refuse(w, errNotFound)
}

// ---------------------------------------------------------------- Protection of every request

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.protect(w.Header(), r)
	reading := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case reading && s.config.Secure() && r.Header.Get("X-Forwarded-Proto") == "http":
		http.Redirect(w, r, s.config.Origin+r.URL.EscapedPath(), http.StatusMovedPermanently)
	case !strings.HasPrefix(r.URL.Path, "/api/"):
		assets.ServeHTTP(w, r)
	case !reading && (!s.sameOrigin(r) || r.Header.Get("X-App") != "1"):
		// Cookies are SameSite=Strict already. Other websites can neither fake the origin nor send this header.
		refuse(w, refusal{403, "Invalid request"})
	case strings.HasPrefix(r.URL.Path, "/api/setup/") || !s.config.Ready():
		s.setup.routes.ServeHTTP(w, r)
	default:
		s.routes.ServeHTTP(w, r)
	}
}

const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func (s *Site) protect(h http.Header, r *http.Request) {
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if s.encrypted(r) { // browsers ignore it otherwise and complain
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
	}
	if s.config.Secure() {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}

func (s *Site) sameOrigin(r *http.Request) bool {
	from := r.Header.Get("Origin")
	if s.config.Origin != "" {
		return from == s.config.Origin
	}
	u, err := url.Parse(from)
	return err == nil && u.Host != "" && (u.Host == r.Host || u.Host == r.Header.Get("X-Forwarded-Host"))
}

// encrypted tells whether the browser uses HTTPS. A reverse proxy passes that on in a header.
func (s *Site) encrypted(r *http.Request) bool {
	return s.config.Secure() || r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

const (
	sessionCookie = "beamng"
	deviceCookie  = "beamng-device"
)

// cookieName gets a prefix that makes browsers refuse the cookie from anywhere but this very address.
func (s *Site) cookieName(r *http.Request, name string) string {
	if s.encrypted(r) {
		return "__Host-" + name
	}
	return name
}

func (s *Site) cookie(r *http.Request, name string) string {
	c, err := r.Cookie(s.cookieName(r, name))
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Site) setCookie(w http.ResponseWriter, r *http.Request, name, value string, days int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(r, name), Value: value, MaxAge: days * 86400, Path: "/",
		HttpOnly: true, Secure: s.encrypted(r), SameSite: http.SameSiteStrictMode,
	})
}

// setSession keeps the sign-in, if wanted also after the browser was closed.
func (s *Site) setSession(w http.ResponseWriter, r *http.Request, token string, stay bool) {
	days := 0
	if stay {
		days = auth.SessionDays
	}
	s.setCookie(w, r, sessionCookie, token, days)
}

func (s *Site) clearCookie(w http.ResponseWriter, r *http.Request, name string) {
	s.setCookie(w, r, name, "", -1)
}

func (s *Site) token(r *http.Request) string { return s.cookie(r, sessionCookie) }
