package web

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// machine is a node with its own game servers.
type machine struct {
	*testing.T
	data, address, code string
	servers             *servers.Manager
	db                  *store.Site
	outbox              node.Outbox
	stop                func()
}

func newMachine(t *testing.T, serverIDs ...string) *machine {
	m := &machine{T: t, data: t.TempDir()}
	list := []config.Server{}
	for _, id := range serverIDs {
		s := config.Server{ID: id, Kind: config.Local, Dir: filepath.Join(m.data, "game-"+id)}
		if err := os.MkdirAll(s.ModDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		list = append(list, s)
	}
	raw, _ := json.Marshal(map[string]any{"servers": list})
	if err := os.WriteFile(filepath.Join(m.data, "config.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m.start("127.0.0.1:0")
	return m
}

func (m *machine) start(address string) {
	m.Helper()
	must := func(err error) {
		if err != nil {
			m.Fatal(err)
		}
	}
	settings, err := config.Load(m.data)
	must(err)
	m.db, err = store.OpenSite(m.data)
	must(err)
	identity, err := node.LoadIdentity(m.data)
	must(err)
	m.outbox = node.NewOutbox()
	m.servers, err = servers.Start(context.Background(), settings, m.db, m.outbox)
	must(err)
	updates := update.NewChecker(update.Program{Version: "1.0.0", DataDir: m.data}, m.db, m.outbox, m.servers, func() {})
	listener, err := net.Listen("tcp", address)
	must(err)
	m.address = listener.Addr().String()
	m.code, err = identity.Code(m.address, "")
	must(err)
	server := &http.Server{Handler: NewService(settings, m.db, m.servers, updates, identity, m.outbox)}
	go server.Serve(identity.Listener(listener))
	stopped := false
	m.stop = func() {
		if stopped {
			return
		}
		stopped = true
		server.Close()
		m.servers.Close()
		m.db.Close()
	}
	m.Cleanup(func() { m.stop() })
}

func (s *testSite) wait(what string, is func() bool) {
	s.Helper()
	for range 150 {
		if is() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.Fatal("waited in vain: ", what)
}

func TestOtherMachine(t *testing.T) {
	s := newTestSite(t, "one")
	m := newMachine(t, "far")
	s.account("guest", false, map[string][]string{"far": {auth.Upload}, "one": {}})
	s.account("stranger", false, map[string][]string{"one": {auth.Upload}})
	boss, guest, stranger := s.browser("boss"), s.browser("guest"), s.browser("stranger")

	guest.expect(403, "POST", "/api/nodes", map[string]string{"code": m.code})
	boss.expect(400, "POST", "/api/nodes", map[string]string{"code": m.code[:60]})
	answer := boss.expect(200, "POST", "/api/nodes", map[string]string{"code": m.code})
	access, _ := node.ParseCode(m.code)
	if strings.Contains(answer+boss.expect(200, "GET", "/api/nodes", nil), access.Key) {
		t.Error("the key is shown")
	}
	s.wait("the server of the other machine", func() bool { return strings.Contains(boss.expect(200, "GET", "/api/nodes", nil), `"online":true`) })

	if list := guest.expect(200, "GET", "/api/servers", nil); !strings.Contains(list, `"id":"far"`) || !strings.Contains(list, `"machine":"`) {
		t.Error("the list lacks the server:", list)
	}
	if list := stranger.expect(200, "GET", "/api/servers", nil); strings.Contains(list, "far") {
		t.Error("somebody without rights sees the server:", list)
	}

	// Rights count there as they do here
	stranger.expect(404, "GET", "/api/servers/far/stats?period=day", nil)
	stranger.expect(404, "DELETE", "/api/servers/far/mods/x.zip", nil)
	guest.expect(200, "GET", "/api/servers/far/stats?period=day", nil)
	guest.expect(403, "GET", "/api/servers/far/console", nil)
	guest.expect(403, "POST", "/api/servers/far/command", map[string]any{"name": "CEISetEnv", "args": []any{"ToD", 0.5}})
	guest.expect(403, "POST", "/api/servers/far/power", map[string]string{"signal": "start"})
	guest.expect(403, "GET", "/api/servers/far/mods/x.zip", nil)
	guest.expect(403, "DELETE", "/api/servers/far", nil)
	boss.expect(200, "GET", "/api/servers/far/console", nil)

	// An upload arrives there, and the download brings the same back
	mod := zipOf(t, "vehicles/car/car.jbeam", strings.Repeat("content ", 5000))
	var started struct{ Key string }
	json.Unmarshal([]byte(guest.expect(200, "POST", "/api/servers/far/uploads", map[string]any{"name": "car.zip", "size": len(mod)})), &started)
	guest.expect(200, "PUT", "/api/servers/far/uploads/"+started.Key+"?offset=0", mod)
	guest.expect(200, "POST", "/api/servers/far/uploads/"+started.Key, nil)
	file := filepath.Join(m.data, "game-far", "Resources", "Client", "car.zip")
	s.wait("the mod on the other machine", func() bool { _, err := os.Stat(file); return err == nil })
	raw, _ := os.ReadFile(file)
	s.wait("the download", func() bool {
		status, body := boss.do("GET", "/api/servers/far/mods/car.zip", nil)
		return status == 200 && bytes.Equal([]byte(body), raw)
	})

	// The log and notifications come here
	s.wait("the log", func() bool { return strings.Contains(boss.expect(200, "GET", "/api/audit", nil), `"server":"far"`) })

	// Live data
	header := http.Header{"Origin": {s.url}, "Cookie": {boss.cookies()}}
	socket, _, err := websocket.Dial(t.Context(), strings.Replace(s.url, "http", "ws", 1)+"/api/servers/far/live", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.CloseNow()
	if _, data, err := socket.Read(t.Context()); err != nil || !bytes.Contains(data, []byte("{")) {
		t.Error("no live data:", err)
	}
	header.Set("Origin", "https://evil.example")
	if _, _, err := websocket.Dial(t.Context(), strings.Replace(s.url, "http", "ws", 1)+"/api/servers/far/live", &websocket.DialOptions{HTTPHeader: header}); err == nil {
		t.Error("another website may listen")
	}

	// The machine goes and comes back
	m.stop()
	s.wait("the end of the connection", func() bool { return strings.Contains(boss.expect(200, "GET", "/api/nodes", nil), `"online":false`) })
	if _, _, err := socket.Read(t.Context()); err == nil {
		socket.Read(t.Context())
	}
	boss.expect(502, "GET", "/api/servers/far/stats?period=day", nil)
	if list := boss.expect(200, "GET", "/api/servers", nil); !strings.Contains(list, `"id":"far"`) {
		t.Error("the server is forgotten while its machine is off")
	}
	m.start(m.address)
	s.wait("the machine again", func() bool { return strings.Contains(boss.expect(200, "GET", "/api/nodes", nil), `"online":true`) })
	boss.expect(200, "GET", "/api/servers/far/stats?period=day", nil)

	// Removing
	var nodes []node.Info
	json.Unmarshal([]byte(boss.expect(200, "GET", "/api/nodes", nil)), &nodes)
	if now := boss.expect(200, "GET", "/api/nodes/"+nodes[0].ID+"/update", nil); !strings.Contains(now, `"version":"1.0.0"`) {
		t.Error("the state of an update there:", now)
	}
	for _, method := range []string{"GET", "POST"} {
		guest.expect(403, method, "/api/nodes/"+nodes[0].ID+"/update", nil)
	}
	guest.expect(403, "GET", "/api/update", nil)
	guest.expect(403, "DELETE", "/api/nodes/"+nodes[0].ID, nil)
	boss.expect(200, "DELETE", "/api/servers/far", nil)
	if m.servers.Get("far") != nil || strings.Contains(boss.expect(200, "GET", "/api/servers", nil), "far") {
		t.Error("the server is still there")
	}
	boss.expect(400, "DELETE", "/api/servers/one", nil)
	boss.expect(200, "DELETE", "/api/nodes/"+nodes[0].ID, nil)
	if _, err := os.Stat(file); err != nil {
		t.Error("removing deleted files:", err)
	}
}

func TestOnlyTheWebsiteMayAsk(t *testing.T) {
	m := newMachine(t, "far")
	access, err := node.ParseCode(m.code)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: insecure}
	for _, key := range []string{"", "Bearer ", "Bearer " + strings.Repeat("0", 64), access.Key, "Bearer " + access.Key[:63]} {
		for _, path := range []string{"/node/hello", "/node/events", "/api/servers/far/stats?period=day", "/"} {
			r, _ := http.NewRequest("GET", "https://"+m.address+path, nil)
			r.Header.Set("Authorization", key)
			node.SetUser(r.Header, &auth.User{Name: "boss", Owner: true}, "far")
			answer, err := client.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			answer.Body.Close()
			if answer.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s with %q: %d", path, key, answer.StatusCode)
			}
		}
	}
}

// Somebody who took over the address of a machine must not get the key.
func TestWrongMachine(t *testing.T) {
	s := newTestSite(t, "one")
	right, wrong := newMachine(t, "far"), newMachine(t, "near")
	good, _ := node.ParseCode(right.code)
	good.Addresses = []string{wrong.address}
	s.browser("boss").expect(502, "POST", "/api/nodes", map[string]string{"code": good.Code()})
}

func TestNotificationsFromThere(t *testing.T) {
	got := make(chan string, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got <- string(raw)
	}))
	defer hook.Close()
	s, m := newTestSite(t, "one"), newMachine(t, "far")
	if err := s.db.SaveChannel(store.Channel{Kind: "webhook", Name: "x", Settings: form.Values{"url": hook.URL}, Events: []string{string(notify.Moderation)}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	go s.center.Run(t.Context())
	s.browser("boss").expect(200, "POST", "/api/nodes", map[string]string{"code": m.code})
	m.servers.Get("far").Notify(notify.Moderation, "somebody was kicked")
	select {
	case message := <-got:
		if !strings.Contains(message, "somebody was kicked") {
			t.Error(message)
		}
	case <-time.After(20 * time.Second):
		t.Error("the notification did not arrive")
	}
}

var insecure = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}

func zipOf(t *testing.T, name, content string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(content))
	z.Close()
	return b.Bytes()
}

// cookies is what the browser would send along.
func (b *browser) cookies() string {
	r, _ := http.NewRequest("GET", b.url, nil)
	var all []string
	for _, c := range b.client.Jar.Cookies(r.URL) {
		all = append(all, c.Name+"="+c.Value)
	}
	return strings.Join(all, "; ")
}
