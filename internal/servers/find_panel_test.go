package servers

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

func useRoots(t *testing.T, roots ...string) {
	t.Helper()
	before := volumeRoots
	volumeRoots = roots
	t.Cleanup(func() { volumeRoots = before })
}

// Two servers that were just installed hold the same files with the same sizes.
func TestFindAmongTwins(t *testing.T) {
	volumes := t.TempDir()
	const id, twin = "aaaaaaaa-1111-4111-8111-111111111111", "bbbbbbbb-2222-4222-8222-222222222222"
	gameServer(t, filepath.Join(volumes, twin))
	gameServer(t, filepath.Join(volumes, id))
	useRoots(t, volumes)
	found := FindFolders(id, func(string) bool { return true })
	if len(found) != 2 || filepath.Base(found[0].Path) != id || !found[0].Sure || found[1].Sure {
		t.Fatalf("%+v", found)
	}
}

// A server that never ran has settings, but no folder for mods yet.
func TestFindFreshServer(t *testing.T) {
	volumes := t.TempDir()
	const id = "aaaaaaaa-1111-4111-8111-111111111111"
	dir := filepath.Join(volumes, id)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, game.ConfigFile), nil, 0o644)
	useRoots(t, volumes)
	if found := FindFolders(id, nil); len(found) != 1 || !found[0].Sure || found[0].Problem != "" {
		t.Fatalf("%+v", found)
	}
	if mods, err := CheckFolder(dir); mods != 0 || err != nil {
		t.Fatal(mods, err)
	}
	if l, err := Browse(volumes); err != nil || !l.Folders[0].Server {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestLocked(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a user who may not open everything")
	}
	outer := filepath.Join(t.TempDir(), "pterodactyl")
	volumes := filepath.Join(outer, "volumes")
	os.MkdirAll(volumes, 0o755)
	useRoots(t, volumes, filepath.Join(outer, "missing"))
	if locked := Locked(); len(locked) != 0 {
		t.Fatal(locked)
	}
	os.Chmod(outer, 0)
	defer os.Chmod(outer, 0o755)
	if locked := Locked(); len(locked) != 3 || locked[0] != outer { // nobody can tell what is behind it
		t.Fatal(locked)
	}
}
