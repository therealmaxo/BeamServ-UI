package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

const password = "correct-password"

// testSite is a website with the servers "one" and "two", which are off.
type testSite struct {
	*testing.T
	url     string
	db      *store.Site
	dir     string
	servers *servers.Manager
	center  *notify.Center
}

func newTestSite(t *testing.T, serverIDs ...string) *testSite {
	dir := t.TempDir()
	var list []config.Server
	for _, id := range serverIDs {
		list = append(list, config.Server{ID: id, Kind: config.Local, Dir: filepath.Join(dir, id)})
	}
	return newTestSiteWith(t, dir, list...)
}

func newTestSiteWith(t *testing.T, dir string, list ...config.Server) *testSite {
	data := t.TempDir()
	for _, s := range list {
		if err := os.MkdirAll(s.ModDir(), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := json.Marshal(map[string]any{"servers": list})
	if err := os.WriteFile(filepath.Join(data, "config.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := config.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenSite(data)
	if err != nil {
		t.Fatal(err)
	}
	center := notify.NewCenter(db, func() notify.Look { return Look(db, "") })
	manager, err := servers.Start(t.Context(), settings, db, center)
	if err != nil {
		t.Fatal(err)
	}
	accounts := auth.New(db, func(string) {})
	updates := update.NewChecker(update.Program{Version: "1.0.0", DataDir: data}, db, center, manager, func() {})
	site, err := New(settings, db, accounts, manager, center, updates, node.Start(t.Context(), settings, db, center))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(site)
	t.Cleanup(func() {
		server.Close()
		manager.Close()
		db.Close()
	})
	s := &testSite{t, server.URL, db, dir, manager, center}
	s.account("boss", true, nil)
	return s
}

func (s *testSite) account(name string, owner bool, rights map[string][]string) {
	s.Helper()
	if err := s.db.SaveAccount(store.Account{Name: name, Password: auth.Hash(password), Owner: owner, Active: true, Rights: rights}); err != nil {
		s.Fatal(err)
	}
}

// browser keeps cookies and sends what the website's own code would send.
type browser struct {
	*testing.T
	url    string
	client http.Client
}

func (s *testSite) browser(name string) *browser {
	s.Helper()
	jar, _ := cookiejar.New(nil)
	b := &browser{s.T, s.url, http.Client{Jar: jar}}
	if name != "" {
		if status, body := b.do("POST", "/api/login", map[string]string{"name": name, "password": password}); status != 200 {
			s.Fatal("sign in:", status, body)
		}
	}
	return b
}

func (b *browser) do(method, path string, body any) (status int, answer string) {
	b.Helper()
	var reader io.Reader
	switch x := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(x)
	default:
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, b.url+path, reader)
	req.Header.Set("Origin", b.url)
	req.Header.Set("X-App", "1")
	res, err := b.client.Do(req)
	if err != nil {
		b.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func (b *browser) expect(status int, method, path string, body any) string {
	b.Helper()
	got, answer := b.do(method, path, body)
	if got != status {
		b.Errorf("%s %s: got %d, want %d: %s", method, path, got, status, answer)
	}
	return answer
}

func TestNothingWithoutSigningIn(t *testing.T) {
	s := newTestSite(t, "one")
	b := s.browser("")
	for _, path := range []string{"me", "accounts", "audit", "site", "channels", "servers", "servers/one/live", "servers/one/console", "servers/one/trash", "servers/one/mods/x.zip", "unknown"} {
		b.expect(401, "GET", "/api/"+path, nil)
	}
	b.expect(401, "POST", "/api/servers/one/command", map[string]any{"name": "say", "args": []string{"x"}})
	b.expect(404, "POST", "/api/setup/finish", map[string]string{"code": ""})
	b.expect(404, "GET", "/..%2f..%2fetc/passwd.txt", nil)
	if body := b.expect(200, "GET", "/api/hello", nil); strings.Contains(body, "1.0.0") {
		t.Error("the version is nobody's business:", body)
	}
}

func TestForeignWebsitesAreRefused(t *testing.T) {
	s := newTestSite(t, "one")
	b := s.browser("boss")
	for _, change := range []func(http.Header){
		func(h http.Header) { h.Set("Origin", "https://evil.example") },
		func(h http.Header) { h.Del("Origin") },
		func(h http.Header) { h.Del("X-App") },
	} {
		req, _ := http.NewRequest("POST", s.url+"/api/logout", nil)
		req.Header.Set("Origin", s.url)
		req.Header.Set("X-App", "1")
		change(req.Header)
		res, err := b.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Error("got", res.StatusCode, "for", req.Header)
		}
	}
	b.expect(200, "GET", "/api/me", nil)
}

func TestRightsCountPerServer(t *testing.T) {
	s := newTestSite(t, "one", "two")
	s.account("anna", false, map[string][]string{"one": {auth.Upload, auth.Start}})
	b := s.browser("anna")
	b.expect(200, "POST", "/api/servers/one/jobs/hide", map[string]int{"id": 0})
	b.expect(403, "GET", "/api/servers/one/trash", nil)
	b.expect(403, "GET", "/api/servers/one/console", nil)
	b.expect(403, "POST", "/api/servers/one/power", map[string]string{"signal": "stop"})
	b.expect(403, "POST", "/api/servers/one/command", map[string]any{"name": "say", "args": []string{"x"}})
	b.expect(404, "POST", "/api/servers/two/jobs/hide", map[string]int{"id": 0})
	b.expect(403, "GET", "/api/accounts", nil)
	b.expect(403, "GET", "/api/channels", nil)
	b.expect(403, "DELETE", "/api/servers/one", nil)
	if list := b.expect(200, "GET", "/api/servers", nil); !strings.Contains(list, `"one"`) || strings.Contains(list, `"two"`) {
		t.Error(list)
	}
}

func TestNobodyGrantsMoreThanTheyHave(t *testing.T) {
	s := newTestSite(t, "one", "two")
	s.account("anna", false, map[string][]string{"one": {auth.Accounts, auth.Upload}})
	s.account("otto", false, map[string][]string{"two": {auth.Upload}})
	b := s.browser("anna")
	account := func(id int, owner bool, rights map[string][]string) map[string]any {
		return map[string]any{"id": id, "name": "fresh", "password": password, "active": true, "owner": owner, "rights": rights}
	}
	b.expect(403, "POST", "/api/accounts", account(0, true, nil))
	b.expect(403, "POST", "/api/accounts", account(0, false, map[string][]string{"one": {auth.Stop}}))
	b.expect(403, "POST", "/api/accounts", account(0, false, map[string][]string{"two": {auth.Upload}}))
	b.expect(403, "POST", "/api/accounts", account(1, false, nil)) // the owner
	b.expect(403, "POST", "/api/accounts", account(3, false, nil)) // somebody on another server
	b.expect(403, "DELETE", "/api/accounts/1", nil)
	b.expect(403, "DELETE", "/api/accounts/2", nil) // oneself
	b.expect(200, "POST", "/api/accounts", account(0, false, map[string][]string{"one": {auth.Upload}}))
	list := b.expect(200, "GET", "/api/accounts", nil)
	if !strings.Contains(list, "fresh") || strings.Contains(list, "boss") || strings.Contains(list, "otto") || strings.Contains(list, "$2") {
		t.Error(list)
	}
}

func TestUploadContinuesAndBecomesAMod(t *testing.T) {
	s := newTestSite(t, "one")
	b := s.browser("boss")
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	w, _ := z.Create("vehicles/x/info.json")
	w.Write([]byte(`{"Name":"X"}`))
	z.Close()
	data := archive.Bytes()
	deadline := time.Now().Add(20 * time.Second)
	for !s.servers.Get("one").Mods.Health().Folder && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	var started struct{ Key string }
	json.Unmarshal([]byte(b.expect(200, "POST", "/api/servers/one/uploads", map[string]any{"name": "my mod.zip", "size": len(data)})), &started)
	path := "/api/servers/one/uploads/" + started.Key
	b.expect(200, "PUT", path+"?offset=0", data[:50])
	if answer := b.expect(409, "PUT", path+"?offset=0", data[:50]); !strings.Contains(answer, `"have":50`) {
		t.Error(answer)
	}
	b.expect(400, "POST", path, nil)
	b.expect(200, "PUT", path+"?offset=50", data[50:])
	b.expect(400, "PUT", path+fmt.Sprintf("?offset=%d", len(data)), []byte("more"))
	// the surplus byte made the file unusable on purpose, so start again
	b.expect(200, "DELETE", path, nil)
	json.Unmarshal([]byte(b.expect(200, "POST", "/api/servers/one/uploads", map[string]any{"name": "my mod.zip", "size": len(data)})), &started)
	path = "/api/servers/one/uploads/" + started.Key
	b.expect(200, "PUT", path+"?offset=0", data)
	b.expect(200, "POST", path, nil)
	for status := 0; status != 200 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		var body string
		if status, body = b.do("GET", "/api/servers/one/mods/my%20mod.zip", nil); status == 200 && body != string(data) {
			t.Error("another file came back")
		}
	}
	b.expect(200, "GET", "/api/servers/one/mods/my%20mod.zip", nil)
	b.expect(404, "GET", "/api/servers/one/mods/..%2f..%2fServerConfig.toml", nil)
	b.expect(400, "POST", "/api/servers/one/uploads", map[string]any{"name": "evil.exe", "size": 5})
}

func TestSecretsStayOnTheServer(t *testing.T) {
	s := newTestSite(t, "one")
	b := s.browser("boss")
	dir := t.TempDir()
	b.expect(200, "POST", "/api/servers/one/sources", map[string]any{"kind": "folder", "enabled": true, "settings": map[string]string{"path": dir}})
	b.expect(502, "POST", "/api/servers/one/sources", map[string]any{"kind": "folder", "enabled": true, "settings": map[string]string{"path": dir + "/missing"}})
	b.expect(400, "POST", "/api/servers/one/sources", map[string]any{"kind": "onedrive", "enabled": false, "settings": map[string]string{}})
	b.expect(200, "POST", "/api/channels", map[string]any{"kind": "discord", "enabled": true, "events": []string{"mod", "evil"}, "settings": map[string]string{"url": "https://discord.com/api/webhooks/1/topsecret"}})
	list := b.expect(200, "GET", "/api/channels", nil)
	if strings.Contains(list, "topsecret") || !strings.Contains(list, `"secrets":["url"]`) || strings.Contains(list, "evil") {
		t.Error(list)
	}
	b.expect(200, "POST", "/api/channels", map[string]any{"id": 1, "enabled": true, "settings": map[string]string{"url": ""}})
	if c, _ := s.db.Channel(1); c.Settings["url"] != "https://discord.com/api/webhooks/1/topsecret" {
		t.Error("an empty password must keep the old one")
	}
}

func TestSetupNeedsTheCode(t *testing.T) {
	s := newTestSite(t)
	b := s.browser("")
	if body := b.expect(200, "GET", "/api/hello", nil); !strings.Contains(body, `"setup":true`) {
		t.Fatal(body)
	}
	b.expect(428, "POST", "/api/login", map[string]string{"name": "boss", "password": password})
	for range 10 {
		b.expect(401, "POST", "/api/setup/finish", map[string]string{"code": "WRONGXYZ"})
	}
	b.expect(429, "POST", "/api/setup/finish", map[string]string{"code": "WRONGXYZ"})
}

func TestTheLastServerStays(t *testing.T) {
	s := newTestSite(t, "one", "two")
	b := s.browser("boss")
	b.expect(200, "DELETE", "/api/servers/two", nil)
	b.expect(404, "GET", "/api/servers/two/console", nil)
	b.expect(400, "DELETE", "/api/servers/one", nil)
	if _, err := os.Stat(filepath.Join(s.dir, "two", "Resources")); err != nil {
		t.Error("the files must stay")
	}
}

func TestFilesChangeTheirAddressWithTheirContent(t *testing.T) {
	get := func(address string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		assets.ServeHTTP(w, httptest.NewRequest("GET", address, nil))
		return w
	}
	page := get("/mods").Body.String()
	found := regexp.MustCompile(`src="(/assets/[0-9a-f]+/app\.js)"`).FindStringSubmatch(page)
	if found == nil || strings.Contains(page, `"/assets/app.js`) || !strings.Contains(page, "modulepreload") {
		t.Fatal(page)
	}
	if w := get(found[1]); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Error("the file may be kept forever", w.Code, w.Header())
	}
	if w := get("/mods"); w.Header().Get("Cache-Control") != "no-cache" {
		t.Error("the page itself must be asked for again", w.Header())
	}
	for _, address := range []string{"/assets/000000000000/app.js", "/assets/", "/assets/missing.js", "/app.js", "/assets/lang"} {
		if w := get(address); w.Code != 404 {
			t.Error(address, w.Code)
		}
	}
}
