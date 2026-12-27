package servers

import (
	"os"
	"path/filepath"
	"testing"
)

func gameServer(t *testing.T, dir string, mods ...string) {
	t.Helper()
	client := filepath.Join(dir, "Resources", "Client")
	if err := os.MkdirAll(client, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, mod := range mods {
		os.WriteFile(filepath.Join(client, mod), nil, 0o644)
	}
}

func TestFindFolders(t *testing.T) {
	volumes := t.TempDir()
	const id = "aaaaaaaa-1111-4111-8111-111111111111"
	gameServer(t, filepath.Join(volumes, id), "a.zip", "b.zip")
	gameServer(t, filepath.Join(volumes, "other"))
	os.MkdirAll(filepath.Join(volumes, "minecraft", "world"), 0o755)
	before := volumeRoots
	volumeRoots = []string{volumes, filepath.Join(volumes, "missing")}
	defer func() { volumeRoots = before }()

	found := FindFolders(id, nil)
	if len(found) != 2 || found[0].Path != filepath.Join(volumes, id) || !found[0].Sure || found[0].Mods != 2 || found[1].Sure {
		t.Fatalf("%+v", found)
	}
	// Without the name, the panel has to show the same files
	found = FindFolders("bbbbbbbb-2222-4222-8222-222222222222", func(dir string) bool { return filepath.Base(dir) == "other" })
	sure := 0
	for _, f := range found {
		if f.Sure {
			sure++
			if filepath.Base(f.Path) != "other" {
				t.Fatal(f)
			}
		}
	}
	if sure != 1 {
		t.Fatalf("%+v", found)
	}
	if _, err := os.Stat(filepath.Join(volumes, id, "Resources", "Client", ".beamserv-test")); err == nil {
		t.Fatal("looking must not write anything")
	}
}

func TestBrowse(t *testing.T) {
	top := t.TempDir()
	gameServer(t, filepath.Join(top, "Server1"), "a.zip")
	os.WriteFile(filepath.Join(top, "Server1", "ServerConfig.toml"), []byte("[General]\nName = \"^4My ^lserver\"\n"), 0o644)
	os.MkdirAll(filepath.Join(top, "alpha"), 0o755)
	os.MkdirAll(filepath.Join(top, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(top, "file.txt"), nil, 0o644)
	os.Symlink(filepath.Join(top, "alpha"), filepath.Join(top, "link"))

	l, err := Browse(top)
	if err != nil || l.Path != top || l.Up != filepath.Dir(top) || l.Server != "" || len(l.Folders) != 3 {
		t.Fatalf("%+v %v", l, err)
	}
	server := filepath.Join(top, "Server1")
	if l.Folders[1].Name != "alpha" || l.Folders[2].Name != "link" || !l.Folders[0].Server || l.Folders[0].Path != server || l.Folders[0].Title != "My server" {
		t.Fatalf("%+v", l.Folders)
	}
	for _, inside := range []string{"", "Resources", "Resources/Client"} { // whoever goes too far still gets the server
		l, err = Browse(filepath.Join(server, inside))
		if err != nil || l.Server != server || l.Mods != 1 || l.Title != "My server" {
			t.Fatalf("%+v %v", l, err)
		}
	}
	for _, bad := range []string{"relative/path", filepath.Join(top, "missing"), filepath.Join(top, "file.txt")} {
		if _, err := Browse(bad); err == nil {
			t.Error(bad)
		}
	}
	if l, err := Browse(""); err != nil || l.Path == "" && len(l.Folders) == 0 {
		t.Fatalf("top: %+v %v", l, err)
	}
}

func TestServerFolder(t *testing.T) {
	volumes := t.TempDir()
	const id = "aaaaaaaa-1111-4111-8111-111111111111"
	server := filepath.Join(volumes, id)
	gameServer(t, server)
	for _, chosen := range []string{volumes, server, filepath.Join(server, "Resources"), filepath.Join(server, "Resources", "Client")} {
		if got := ServerFolder(chosen, id); got != server {
			t.Errorf("%s: %s", chosen, got)
		}
	}
	if got := ServerFolder(volumes, ""); got != volumes {
		t.Error(got)
	}
}

// A folder deep down is found as well, but nothing in hidden folders.
func TestEverywhere(t *testing.T) {
	top := t.TempDir()
	const id = "aaaaaaaa-1111-4111-8111-111111111111"
	named := filepath.Join(top, "a", "b", "c", "d", id)
	other := filepath.Join(top, "home", "me", "games", "server")
	gameServer(t, named)
	gameServer(t, other)
	gameServer(t, filepath.Join(top, ".cache", "server"))
	var found []string
	everywhere([]string{top}, "", func(dir string) { found = append(found, dir) })
	if len(found) != 2 {
		t.Fatal(found)
	}
	found = nil
	everywhere([]string{top}, id, func(dir string) { found = append(found, dir) })
	if len(found) == 0 || found[len(found)-1] != named {
		t.Fatal(found)
	}
}
