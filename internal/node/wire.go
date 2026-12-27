package node

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// API grows when website and node of different versions would no longer understand each other.
const API = 1

// Server is what the website knows about a game server on another machine without asking.
type Server struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Players int    `json:"players"`
	Console bool   `json:"console"`
	PanelID string `json:"panelId,omitempty"`
}

// Hello is how a node introduces itself.
type Hello struct {
	API       int      `json:"api"`
	Name      string   `json:"name"` // of the machine
	Version   string   `json:"version"`
	Way       string   `json:"way"` // how it gets updates, see package update
	LastAudit int64    `json:"lastAudit"`
	Servers   []Server `json:"servers"`
}

// Event is one line of what a node tells all the time. Most fields are empty. All of them means: still here.
type Event struct {
	Servers []Server          `json:"servers,omitempty"`
	Changed bool              `json:"changed,omitempty"` // Servers counts, even if it is empty
	Audit   *store.AuditEntry `json:"audit,omitempty"`
	Message *notify.Message   `json:"message,omitempty"`
}

const userHeader = "X-Beamserv-User"

type wireUser struct {
	Kind   string
	ID     int64
	Name   string
	Owner  bool
	Rights []string
}

// SetUser tells the node who asks, and what this account may do on the server.
func SetUser(h http.Header, u *auth.User, server string) {
	raw, _ := json.Marshal(wireUser{u.Kind, u.ID, u.Name, u.Owner, u.Rights[server]})
	h.Set(userHeader, url.QueryEscape(string(raw)))
}

// User reads who asks. Only for requests that Identity.Trusts.
func User(r *http.Request, server string) *auth.User {
	raw, err := url.QueryUnescape(r.Header.Get(userHeader))
	var u wireUser
	if err != nil || json.Unmarshal([]byte(raw), &u) != nil || u.Name == "" {
		return nil
	}
	return &auth.User{Kind: u.Kind, ID: u.ID, Name: u.Name, Owner: u.Owner, Rights: map[string][]string{server: u.Rights}}
}
