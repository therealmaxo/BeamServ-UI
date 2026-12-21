package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServersSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil || c.Ready() {
		t.Fatal("a fresh installation is not ready", err)
	}
	for _, id := range []string{"one", "two"} {
		if err := c.AddServer(Server{ID: id, Kind: Local, Dir: "/srv/" + id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.RemoveServer("one"); err != nil {
		t.Fatal(err)
	}
	c, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s := c.Servers(); len(s) != 1 || s[0].ID != "two" || !c.Ready() {
		t.Fatal("wrong servers:", s)
	}
}

func TestEnvironmentStaysOutOfTheFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LISTEN", ":9999")
	t.Setenv("PANEL_KEY", "secret-key")
	t.Setenv("SERVER_UUID", "abc")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9999" || c.Servers()[0].ID != FixedID {
		t.Fatal("environment is ignored")
	}
	if err := c.AddServer(Server{ID: "extra", Kind: Local}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if strings.Contains(string(raw), "9999") || strings.Contains(string(raw), "secret-key") {
		t.Fatal("values from the environment were saved")
	}
	if len(c.Servers()) != 2 {
		t.Fatal("both servers are needed")
	}
}
