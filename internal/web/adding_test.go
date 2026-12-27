package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
)

const (
	firstID  = "11111111-1111-4111-8111-111111111111"
	secondID = "22222222-2222-4222-8222-222222222222"
	thirdID  = "33333333-3333-4333-8333-333333333333"
)

// fakePanel lists two servers of the user and, for its administrators, a third one.
func fakePanel(t *testing.T) string {
	panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/client" && r.URL.Path != "/api/client/" {
			http.Error(w, "{}", http.StatusNotFound)
			return
		}
		one := func(id, name string) string {
			return fmt.Sprintf(`{"attributes":{"uuid":%q,"name":%q}}`, id, name)
		}
		list := one(firstID, "Freeroam") + "," + one(secondID, "Race")
		if r.URL.Query().Get("type") == "admin-all" {
			list = one(thirdID, "Of somebody else")
		}
		fmt.Fprintf(w, `{"data":[%s],"meta":{"pagination":{"total_pages":1}}}`, list)
	}))
	t.Cleanup(panel.Close)
	return panel.URL
}

func TestAddingFromAPanel(t *testing.T) {
	url, dir := fakePanel(t), t.TempDir()
	onPanel := func(id, uuid string) config.Server {
		return config.Server{ID: id, Kind: config.Pterodactyl, Dir: filepath.Join(dir, id), Panel: config.Panel{URL: url, Key: "ptlc_secret", Server: uuid}}
	}
	s := newTestSiteWith(t, dir, onPanel("one", firstID), onPanel("two", secondID))
	b := s.browser("boss")

	// Two servers with the same access are one choice, and the key stays here
	raw := b.expect(200, "GET", "/api/adding", nil)
	var known struct {
		Panels []struct {
			ID, URL string
			Servers []string
		}
	}
	if err := json.Unmarshal([]byte(raw), &known); err != nil {
		t.Fatal(err)
	}
	if len(known.Panels) != 1 || len(known.Panels[0].Servers) != 2 || known.Panels[0].URL != url {
		t.Errorf("known panels: %s", raw)
	}
	if strings.Contains(raw, "secret") {
		t.Error("the key left the server")
	}

	// Every server of the panel is there, with a note at those that were added before
	input := map[string]any{"kind": "pterodactyl", "panel": map[string]string{"like": "one"}}
	raw = b.expect(200, "POST", "/api/adding/panel", input)
	var offers []struct{ ID, Name, Used string }
	if err := json.Unmarshal([]byte(raw), &offers); err != nil {
		t.Fatal(err)
	}
	if len(offers) != 3 || offers[0].Used == "" || offers[1].Used == "" || offers[2].ID != thirdID || offers[2].Used != "" {
		t.Errorf("offers: %s", raw)
	}

	// Neither a server nor a folder can be added twice
	twice := map[string]any{"kind": "pterodactyl", "dir": filepath.Join(dir, "new"), "panel": map[string]string{"like": "one", "server": secondID}}
	if answer := b.expect(400, "POST", "/api/adding/start", twice); !strings.Contains(answer, "already here") {
		t.Error("the same server again:", answer)
	}
	if answer := b.expect(400, "POST", "/api/adding/folder", map[string]any{"dir": filepath.Join(dir, "one")}); !strings.Contains(answer, "already belongs") {
		t.Error("the same folder again:", answer)
	}
}
