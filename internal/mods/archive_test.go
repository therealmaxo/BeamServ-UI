package mods

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	names := []string{}
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[n]))
	}
	z.Close()
	p := filepath.Join(t.TempDir(), "a.zip")
	os.WriteFile(p, buf.Bytes(), 0o644)
	return p
}

func read(t *testing.T, p string) string { b, _ := os.ReadFile(p); return string(b) }

func collect(t *testing.T, file, name string) (names []string, paths []string, notes []string, err error) {
	t.Helper()
	found, notes, err := Collect(file, name, t.TempDir(), 1<<30, func(string, float64) {})
	for _, f := range found {
		names, paths = append(names, f.Name), append(paths, f.Path)
	}
	sort.Strings(names)
	return names, paths, notes, err
}

var car = map[string]string{"vehicles/alpha/info.json": `{"Brand":"Test","Name":"Alpha"}`, "vehicles/alpha/alpha.jbeam": "x"}

func under(prefix string, files map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range files {
		out[prefix+k] = v
	}
	return out
}

func TestCollect(t *testing.T) {
	inner := read(t, makeZip(t, car))
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // names, or ! and the reason
	}{
		{"ready.zip", car, "ready.zip"},
		{"bundle.zip", map[string]string{"My bundle/Bravo Äuto.zip": inner, "My bundle/c.zip": inner, "read.txt": "x", "__MACOSX/._b": "x"}, "Bravo Aeuto.zip c.zip"},
		{"deep.zip", map[string]string{"e.zip": read(t, makeZip(t, map[string]string{"c.zip": inner}))}, "c.zip"},
		{"folder.zip", map[string]string{"Vehicles/Delta.zip": inner, "Vehicles/preview.png": "x"}, "Delta.zip"},
		{"above.zip", under("EchoMod_v2/", car), "EchoMod_v2.zip"},
		{"plugin.zip", map[string]string{"Resources/Client/india.zip": inner, "Resources/Server/P/lua/ge/x.lua": "x"}, "india.zip"},
		{"text.zip", map[string]string{"a.txt": "x"}, "!No BeamNG mod found"},
		{"cobalt.zip", map[string]string{"lua/main.lua": "x"}, "!No BeamNG mod found"},
		{"evil.zip", map[string]string{"../../evil.jbeam": "x", "vehicles/x/x.jbeam": "y"}, "!Unsafe file path in the archive"},
		{"evil2.zip", map[string]string{`C:\x.jbeam`: "x"}, "!Unsafe file path in the archive"},
	} {
		names, _, _, err := collect(t, makeZip(t, c.files), c.name)
		got := strings.Join(names, " ")
		if err != nil {
			got = "!" + err.Error()
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	raw := []byte(inner)
	raw[len(raw)/2] ^= 255
	for name, data := range map[string][]byte{"half.zip": raw[:len(raw)/2], "none.zip": []byte("hello")} {
		p := filepath.Join(t.TempDir(), name)
		os.WriteFile(p, data, 0o644)
		_, _, _, err := collect(t, p, name)
		if !errors.As(err, new(Rejected)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Other compression methods are unpacked and packed again. The content must be the same byte by byte.
func TestMethods(t *testing.T) {
	var first string
	for _, m := range []string{"Deflate64", "BZip2", "LZMA"} {
		names, paths, _, err := collect(t, "testdata/"+m+".zip", m+".zip")
		if err != nil || len(names) != 1 {
			t.Fatalf("%s: %v %v", m, names, err)
		}
		z, err := zip.OpenReader(paths[0])
		if err != nil {
			t.Fatal(m, err)
		}
		for _, f := range z.File {
			if f.Method != zip.Deflate || f.Flags&8 != 0 {
				t.Errorf("%s: %s has method %d, flags %x", m, f.Name, f.Method, f.Flags)
			}
			data, err := readEntry(f, 1<<30)
			if err != nil {
				t.Fatal(m, f.Name, err)
			}
			if f.Name == "vehicles/probe/lang.jbeam" {
				if first == "" {
					first = string(data)
				}
				if string(data) != first || len(data) < 500_000 {
					t.Errorf("%s: the content differs (%d bytes)", m, len(data))
				}
			}
		}
		z.Close()
	}
}

func TestInflate64Broken(t *testing.T) {
	raw := []byte(read(t, "testdata/Deflate64.zip"))
	for i := 60; i < len(raw)-200; i += 997 {
		bad := bytes.Clone(raw)
		bad[i] ^= 0x55
		p := filepath.Join(t.TempDir(), "x.zip")
		os.WriteFile(p, bad, 0o644)
		if _, _, _, err := collect(t, p, "x.zip"); err != nil && !errors.As(err, new(Rejected)) {
			t.Fatalf("byte %d: %v", i, err)
		}
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{`bö;s/../"x" ü.zip`: "x_ ue.zip", "...zip": "mod.zip", "Ä;B$.rar": "Ae_B.zip", "été.7z": "ete.zip", "a b+c (1).zip": "a b+c (1).zip"} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestBomb(t *testing.T) {
	_, _, err := Collect(makeZip(t, map[string]string{"x/a.bin": strings.Repeat("\x00", 5<<20)}), "b.zip", t.TempDir(), 1<<20, func(string, float64) {})
	if err == nil || err.Error() != "Far too large when unpacked" {
		t.Error(err)
	}
}

// A larger collection of real RAR and 7z archives, only if there is one.
func TestArchives(t *testing.T) {
	dir := os.Getenv("BS_ARCHIVES")
	if dir == "" {
		t.Skip("BS_ARCHIVES is not set")
	}
	for name, want := range map[string]string{
		"einzel.zip": "einzel.zip", "paket.zip": "Bravo Aeuto.zip m.zip", "tief.zip": "c.zip", "vehicles_ordner.zip": "Delta.zip", "ueberordner.zip": "EchoMod_v2.zip",
		"paarlose.zip": "Foxtrot.zip Golf GTI.zip", "teils_kaputt.zip": "gut.zip", "serverplugin.zip": "india.zip", "mod.rar": "mod.zip", "paket.rar": "kilo.zip", "mod.7z": "mod.zip",
		"lzma.zip": "lzma.zip", "symlink.7z": "symlink.zip", "defekt.zip": "!", "defekt_crc.zip": "!", "keinarchiv.zip": "!", "nurtext.zip": "!", "traversal.zip": "!Unsafe file path in the archive",
		"passwort.zip": "!Password protected", "passwort.7z": "!Password protected", "passwort.rar": "!Password protected", "passwort2.rar": "!Password protected",
	} {
		names, paths, notes, err := collect(t, filepath.Join(dir, name), name)
		got := strings.Join(names, " ")
		if err != nil {
			got = "!" + err.Error()
		}
		if got != want && !(want == "!" && strings.HasPrefix(got, "!")) {
			t.Errorf("%s: got %q, want %q %v", name, got, want, notes)
		}
		for _, p := range paths {
			z, err := zip.OpenReader(p)
			if err != nil {
				t.Error(name, err)
				continue
			}
			for _, f := range z.File {
				if strings.Contains(f.Name, "link") {
					t.Errorf("%s: link %s was taken over", name, f.Name)
				}
			}
			z.Close()
		}
	}
}
