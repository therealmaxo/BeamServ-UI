package update

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.9", true}, {"1.10.0", "1.9.0", true}, {"1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.1", false}, {"broken", "1.0.0", false}, {"1.0.0", "dev", true}, {"", "1.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("%s newer than %s: %v", c.a, c.b, got)
		}
	}
}

// release plays GitHub with version 2.0.0. The forged files are not what their checksum says.
func release(t *testing.T, files map[string][]byte, forged ...string) Source {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/v2.0.0/")
		content, ok := files[name]
		switch {
		case r.URL.Path == "/api":
			fmt.Fprint(w, `{"tag_name":"v2.0.0"}`)
		case name == "SHA256SUMS":
			for name, content := range files {
				fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(content), name)
			}
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			if slices.Contains(forged, name) {
				content = []byte("something else")
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			w.Write(content)
		}
	}))
	t.Cleanup(server.Close)
	return Source{server.URL + "/api", server.URL}
}

func TestProgramIsChecked(t *testing.T) {
	content := []byte(strings.Repeat("#", 200_000))
	from := release(t, map[string][]byte{"program": content, "forged": content}, "forged")
	last := 0.0
	got, err := from.Load(t.Context(), "2.0.0", "program", func(part float64) {
		if part < last || part > 1 {
			t.Error("the progress goes from", last, "to", part)
		}
		last = part
	})
	if err != nil || string(got) != string(content) || last != 1 {
		t.Fatal(err, last)
	}
	for _, name := range []string{"forged", "missing"} {
		if _, err := from.Load(t.Context(), "2.0.0", name, nil); err == nil {
			t.Error("this file must be refused:", name)
		}
	}
}

func TestReplaceKeepsTheOldProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	path := filepath.Join(t.TempDir(), "program")
	os.WriteFile(path, []byte("old"), 0o755)
	if err := Replace(path, []byte("no program")); err == nil {
		t.Error("something that does not start must be refused")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "old" {
		t.Fatal("the old program is gone")
	}
	if err := Replace(path, []byte("#!/bin/sh\nexit 0\n")); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path + ".old"); string(raw) != "old" {
		t.Error("there is no way back")
	}
}

// A container keeps new versions in its data folder.
func TestContainer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("containers run Linux")
	}
	t.Setenv("BEAMSERV_DOCKER", "1")
	p := Program{Name: "beamserv-ui", Version: "1.0.0", DataDir: t.TempDir()}
	if got := p.Kept(); got != "" {
		t.Fatal("found", got)
	}
	works := []byte("#!/bin/sh\nexit 0\n")
	if err := p.keep("1.5.0", works); err != nil {
		t.Fatal(err)
	}
	var steps []string
	from := release(t, map[string][]byte{p.file(): works})
	if err := p.Update(t.Context(), from, func(step string, _ float64) {
		if !slices.Contains(steps, step) {
			steps = append(steps, step)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{downloading, installing}; !slices.Equal(steps, want) {
		t.Error("the steps were", steps)
	}
	if got, want := p.Kept(), filepath.Join(p.DataDir, "program", "beamserv-ui-2.0.0"); got != want {
		t.Error("the newest version is", got)
	}
	if left, _ := os.ReadDir(p.keptFolder()); len(left) != 1 {
		t.Error("old versions stay behind:", left)
	}
	if err := p.keep("3.0.0", []byte("no program")); err == nil {
		t.Error("something that does not start must be refused")
	}
	p.Version = "2.0.0" // the version that runs now, or a newer image
	if got := p.Kept(); got != "" {
		t.Error("it would start itself again and again:", got)
	}
	if err := p.Update(t.Context(), from, func(string, float64) {}); err != ErrNewest {
		t.Error("there is nothing newer, but:", err)
	}
}

// systemd runs the update as root, and the website reads how far it is.
func TestService(t *testing.T) {
	t.Setenv("BEAMSERV_SERVICE", "1")
	stateFile = filepath.Join(t.TempDir(), "state.json")
	State{Step: downloading, Part: 0.3}.save() // from an earlier update
	os.Chtimes(stateFile, time.Time{}, time.Now().Add(-time.Hour))
	c := NewChecker(Program{Version: "1.0.0", DataDir: t.TempDir()}, nil, nil, nil, nil)
	if got := c.Progress(); got != (State{}) {
		t.Error("before the update:", got)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Program.DataDir, TriggerFile)); err != nil {
		t.Error(err)
	}
	if got := c.Progress(); got != (State{Step: starting}) {
		t.Error("right after the start:", got)
	}
	want := State{Step: downloading, Part: 0.5}
	want.save()
	os.Chtimes(stateFile, time.Time{}, time.Now().Add(time.Second))
	if got := c.Progress(); got != want {
		t.Error("meanwhile:", got)
	}
	c.asked = time.Now().Add(-time.Hour)
	os.Remove(stateFile)
	if got := c.Progress(); got.Error == "" {
		t.Error("nothing happens, and nobody is told")
	}
}

func TestOnlyOneUpdate(t *testing.T) {
	var tracker Tracker
	if !tracker.Begin() || tracker.Begin() {
		t.Error("two updates at the same time")
	}
	tracker.End(errors.New("Broken"))
	if got := tracker.State(); got != (State{Error: "Broken"}) || !tracker.Begin() {
		t.Error("no second try after", got)
	}
}
