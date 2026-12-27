package servers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func TestNameOfNewServer(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ServerConfig.toml"), []byte("[General]\nName = \"^4Race ^lTrack\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (Plan{Kind: config.Pterodactyl, Dir: dir}).remember(data); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenServer(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if name := (&Server{DB: db}).Name(); name != "Race Track" {
		t.Errorf("the new server is called %q", name)
	}
}
