package update

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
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

func TestProgramIsChecked(t *testing.T) {
	program := []byte("#!/bin/sh\necho new\n")
	sum := fmt.Sprintf("%x", sha256.Sum256(program))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			fmt.Fprint(w, `{"tag_name":"v2.0.0"}`)
		case "/v2.0.0/SHA256SUMS":
			fmt.Fprintf(w, "%s  other\n%s  %s\n", sum, sum, "program")
		case "/v2.0.0/" + "program":
			w.Write(program)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	from := Source{server.URL + "/api", server.URL}
	version, err := from.Latest(t.Context())
	if err != nil || version != "2.0.0" {
		t.Fatal(version, err)
	}
	got, err := from.Load(t.Context(), version, "program")
	if err != nil || string(got) != string(program) {
		t.Fatal(err)
	}
	program = []byte("something else")
	if _, err := from.Load(t.Context(), version, "program"); err == nil {
		t.Error("a wrong checksum must be refused")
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
