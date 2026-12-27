package node

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

const (
	dialTimeout = 4 * time.Second
	silence     = 40 * time.Second // a node says something every 15 seconds
	firstPause  = 2 * time.Second
	longPause   = 30 * time.Second
)

// ErrAway is the answer while a machine cannot be reached.
var ErrAway = errors.New("The other machine does not answer")

// Refused is an error that the node itself answered with.
type Refused struct {
	Status  int
	Message string
}

func (r Refused) Error() string { return r.Message }

// Host gets what happens on the other machines.
type Host interface {
	Audit(store.AuditEntry)
	Get(name string, into any)
	Set(name string, value any) error
}

// Manager keeps the connections to all other machines.
type Manager struct {
	ctx    context.Context
	config *config.Config
	host   Host
	center *notify.Center

	mu    sync.Mutex
	nodes []*Node
	asked map[string]*Node // by fingerprint: reached with a code, but not kept yet
}

// Start connects to all known machines. The connections end with ctx.
func Start(ctx context.Context, c *config.Config, host Host, center *notify.Center) *Manager {
	m := &Manager{ctx: ctx, config: c, host: host, center: center, asked: map[string]*Node{}}
	for _, known := range c.Nodes() {
		n := newNode(known)
		m.nodes = append(m.nodes, n)
		m.run(n)
	}
	return m
}

// Node is one other machine.
type Node struct {
	calls  *http.Client    // for short questions
	Stream *http.Transport // for everything else
	stop   context.CancelFunc

	mu      sync.Mutex
	known   config.Node
	hello   Hello
	servers []Server
	online  bool
	session context.Context // ends when the connection breaks
	problem error
}

func newNode(known config.Node) *Node {
	n := &Node{known: known, stop: func() {}, session: context.Background()}
	n.Stream = &http.Transport{
		DialTLSContext: n.dial, MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute, DisableCompression: true,
	}
	n.calls = &http.Client{Transport: n.Stream}
	for _, s := range known.Servers {
		n.servers = append(n.servers, Server{ID: s.ID, Name: s.Name, Kind: s.Kind, PanelID: s.PanelID, Console: s.Console, Status: "unknown"})
	}
	return n
}

var errOther = errors.New("another machine answers at this address")

// dial tries all addresses of the machine at once and takes the first where the right one answers.
func (n *Node) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	n.mu.Lock()
	addresses, print := slices.Clone(n.known.Addresses), n.known.Print
	n.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	settings := &tls.Config{
		MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
		InsecureSkipVerify: true, // the certificate is signed by nobody, so its fingerprint is compared instead
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 || fingerprint(s.PeerCertificates[0].Raw) != print {
				return errOther
			}
			return nil
		},
	}
	type result struct {
		address string
		conn    net.Conn
		err     error
	}
	results := make(chan result, len(addresses))
	for i, address := range addresses {
		go func() {
			select { // the one that worked last gets a head start
			case <-time.After(time.Duration(min(i, 1)) * 300 * time.Millisecond):
			case <-ctx.Done():
				results <- result{err: ctx.Err()}
				return
			}
			conn, err := (&tls.Dialer{Config: settings}).DialContext(ctx, "tcp", address)
			results <- result{address, conn, err}
		}()
	}
	var failed error
	for i := range addresses {
		r := <-results
		if r.err != nil {
			failed = errors.Join(failed, r.err)
			continue
		}
		go func() { // nobody needs the slower ones
			for range len(addresses) - i - 1 {
				if late := <-results; late.conn != nil {
					late.conn.Close()
				}
			}
		}()
		n.prefer(r.address)
		return r.conn, nil
	}
	return nil, failed
}

func (n *Node) prefer(address string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.known.Addresses[0] != address {
		n.known.Addresses = append([]string{address}, slices.DeleteFunc(slices.Clone(n.known.Addresses), func(a string) bool { return a == address })...)
	}
}

// Host is what stands in the address of requests. The transport finds the way by itself.
const urlHost = "node"

func (n *Node) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, method, "https://"+urlHost+path, reader)
	if err != nil {
		return nil, err
	}
	n.Sign(r)
	answer, err := n.calls.Do(r)
	if err != nil {
		slog.Debug("asking another machine", "path", path, "error", err)
		return nil, ErrAway
	}
	if answer.StatusCode == http.StatusOK {
		return answer, nil
	}
	defer answer.Body.Close()
	var refused struct{ Error string }
	json.NewDecoder(io.LimitReader(answer.Body, 64<<10)).Decode(&refused)
	if answer.StatusCode == http.StatusUnauthorized {
		return nil, Refused{http.StatusBadGateway, "The other machine has a new code. Connect it again"}
	}
	if refused.Error == "" {
		refused.Error = "That did not work"
	}
	return nil, Refused{answer.StatusCode, refused.Error}
}

// Sign makes the node trust a request.
func (n *Node) Sign(r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r.URL.Scheme, r.URL.Host, r.Host = "https", urlHost, urlHost
	r.Header.Set("Authorization", bearer+n.known.Key)
}

// Ask sends a question and decodes the answer.
func (n *Node) Ask(ctx context.Context, method, path string, body, into any) error {
	answer, err := n.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if into == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(answer.Body, 8<<20)).Decode(into)
}

// Refresh asks who is there now.
func (n *Node) Refresh(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*dialTimeout)
	defer cancel()
	var hello Hello
	if err := n.Ask(ctx, http.MethodGet, "/node/hello", nil, &hello); err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if hello.API != API {
		n.hello = hello
		return errors.New("The service on the other machine has another version. Install the same one there")
	}
	n.hello, n.known.Name, n.servers = hello, hello.Name, hello.Servers
	return nil
}

// Info is what the website shows about a machine.
type Info struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Version string   `json:"version"`
	Way     string   `json:"way"`
	Online  bool     `json:"online"`
	Foreign bool     `json:"foreign,omitempty"` // it answers, but with another API. Only an update helps
	Problem string   `json:"problem,omitempty"`
	Servers []Server `json:"servers"`
}

func (n *Node) Info() Info {
	n.mu.Lock()
	defer n.mu.Unlock()
	i := Info{ID: n.known.ID, Name: n.known.Name, Address: n.known.Addresses[0], Version: n.hello.Version, Way: n.hello.Way, Online: n.online, Foreign: n.hello.API != 0 && n.hello.API != API, Servers: slices.Clone(n.servers)}
	if n.problem != nil && !n.online {
		i.Problem = n.problem.Error()
	}
	return i
}

// Panel is the access to the panel that was used for the last server there.
func (n *Node) Panel() config.Panel {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.known.Panel
}

// UsePanel remembers the access for the next server. Keep saves it.
func (n *Node) UsePanel(p config.Panel) {
	p.Server = ""
	n.mu.Lock()
	defer n.mu.Unlock()
	n.known.Panel = p
}

// Session ends when the connection to the machine breaks.
func (n *Node) Session() (ctx context.Context, online bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.session, n.online
}

// ---------------------------------------------------------------- All machines

func (m *Manager) All() []*Node {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.nodes)
}

func (m *Manager) Get(id string) *Node {
	for _, n := range m.All() {
		if n.Info().ID == id {
			return n
		}
	}
	return nil
}

// Server finds the machine with this game server.
func (m *Manager) Server(id string) (*Node, Server) {
	return m.find(func(s Server) bool { return s.ID == id })
}

// WithPanelID finds the machine with the server that has this ID in the panel.
func (m *Manager) WithPanelID(id string) (*Node, Server) {
	return m.find(func(s Server) bool { return id != "" && s.PanelID == id })
}

func (m *Manager) find(is func(Server) bool) (*Node, Server) {
	for _, n := range m.All() {
		servers := n.Info().Servers
		if i := slices.IndexFunc(servers, is); i >= 0 {
			return n, servers[i]
		}
	}
	return nil, Server{}
}

// Reach returns a machine by its ID or by a code. One that is new is only kept after Keep.
func (m *Manager) Reach(ctx context.Context, idOrCode string) (*Node, error) {
	if n := m.Get(idOrCode); n != nil {
		return n, nil
	}
	access, err := ParseCode(idOrCode)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	n := m.asked[access.Print]
	for _, known := range m.nodes {
		if known.known.Print == access.Print { // connected already, but maybe the address or the key is new
			n = known
		}
	}
	if n == nil {
		id := make([]byte, 4)
		rand.Read(id)
		n = newNode(config.Node{ID: hex.EncodeToString(id), Print: access.Print})
		if len(m.asked) > 20 {
			clear(m.asked)
		}
		m.asked[access.Print] = n
	}
	m.mu.Unlock()
	n.mu.Lock()
	n.known.Key, n.known.Addresses = access.Key, access.Addresses
	n.mu.Unlock()
	if err := n.Refresh(ctx); err != nil {
		return nil, err
	}
	return n, nil
}

// Keep remembers a machine from Reach.
func (m *Manager) Keep(n *Node) error {
	if err := m.save(n); err != nil {
		return errors.New("The settings cannot be saved")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.asked, n.known.Print)
	if !slices.Contains(m.nodes, n) {
		n.mu.Lock()
		last := n.hello.LastAudit // what happened there before is not our business
		n.mu.Unlock()
		m.host.Set(n.auditName(), last)
		m.nodes = append(m.nodes, n)
		m.run(n)
	}
	return nil
}

// Remove forgets a machine. Its game servers keep running.
func (m *Manager) Remove(n *Node) error {
	n.stop()
	m.mu.Lock()
	m.nodes = slices.DeleteFunc(m.nodes, func(x *Node) bool { return x == n })
	m.mu.Unlock()
	n.Stream.CloseIdleConnections()
	return m.config.RemoveNode(n.Info().ID)
}

func (m *Manager) save(n *Node) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.known.Servers = []config.NodeServer{}
	for _, s := range n.servers {
		n.known.Servers = append(n.known.Servers, config.NodeServer{ID: s.ID, Name: s.Name, Kind: s.Kind, PanelID: s.PanelID, Console: s.Console})
	}
	return m.config.SaveNode(n.known)
}

func (n *Node) auditName() string { return "node_audit_" + n.known.ID }

// ---------------------------------------------------------------- The standing connection

func (m *Manager) run(n *Node) {
	var ctx context.Context
	ctx, n.stop = context.WithCancel(m.ctx)
	go func() {
		pause := firstPause
		for ctx.Err() == nil {
			started := time.Now()
			err := m.listen(ctx, n)
			if ctx.Err() != nil {
				return
			}
			n.mu.Lock()
			if n.online || n.problem == nil {
				slog.Warn("no connection to another machine", "name", n.known.Name, "error", err)
			}
			n.problem = err
			n.mu.Unlock()
			if time.Since(started) > time.Minute {
				pause = firstPause
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
			pause = min(pause*2, longPause)
		}
	}()
}

// listen follows the events of a machine until the connection breaks.
func (m *Manager) listen(ctx context.Context, n *Node) error {
	if err := n.Refresh(ctx); err != nil {
		n.offline()
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer n.offline()
	n.mu.Lock()
	n.online, n.session, n.problem = true, ctx, nil
	last := n.hello.LastAudit
	n.mu.Unlock()
	if err := m.save(n); err != nil {
		slog.Error("remembering another machine", "error", err)
	}
	seen := int64(0)
	if m.host.Get(n.auditName(), &seen); seen > last { // that machine started all over
		seen = 0
	}
	answer, err := n.request(ctx, http.MethodGet, fmt.Sprintf("/node/events?after=%d", seen), nil)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	quiet := time.AfterFunc(silence, cancel)
	defer quiet.Stop()
	lines := bufio.NewScanner(answer.Body)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		quiet.Reset(silence)
		var e Event
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return err
		}
		m.take(n, e)
	}
	return ErrAway
}

func (m *Manager) take(n *Node, e Event) {
	if e.Changed {
		n.mu.Lock()
		before := n.known.Servers
		n.servers = e.Servers
		same := slices.EqualFunc(before, e.Servers, func(a config.NodeServer, b Server) bool {
			return a == config.NodeServer{ID: b.ID, Name: b.Name, Kind: b.Kind, PanelID: b.PanelID, Console: b.Console}
		})
		n.mu.Unlock()
		if !same {
			if err := m.save(n); err != nil {
				slog.Error("remembering another machine", "error", err)
			}
		}
	}
	if e.Audit != nil {
		m.host.Audit(*e.Audit)
		if err := m.host.Set(n.auditName(), e.Audit.ID); err != nil {
			slog.Error("remembering the log of another machine", "error", err)
		}
	}
	if e.Message != nil {
		m.center.Send(*e.Message)
	}
}

func (n *Node) offline() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.online = false
	for i := range n.servers {
		n.servers[i].Status, n.servers[i].Players = "unknown", 0
	}
}
