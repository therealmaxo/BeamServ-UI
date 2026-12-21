package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

const laterVersion = "99.0.0"

// releases plays GitHub. BeamServ-UI has a new version here whenever somebody wants to see an update.
// BeamMP and Cobalt Essentials come from the real GitHub, but only once.
type releases struct{ later atomic.Bool }

func (g *releases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch path := r.URL.Path; {
	case path == "/repos/therealmaxo/BeamServ-UI/releases/latest":
		latest := version
		if g.later.Load() {
			latest = laterVersion
		}
		fmt.Fprintf(w, `{"tag_name":"v%s"}`, latest)
	case strings.HasPrefix(path, "/therealmaxo/BeamServ-UI/releases/download/v"+laterVersion+"/"):
		program := filepath.Join(programs, laterVersion, "beamserv-ui")
		if filepath.Base(path) == "SHA256SUMS" {
			fmt.Fprintf(w, "%s  beamserv-ui-linux-amd64\n%[1]s  beamserv-ui-linux-arm64\n", checksum(program))
			return
		}
		http.ServeFile(w, r, program)
	default:
		real(w, "https://"+r.Host+r.URL.RequestURI())
	}
}

func checksum(file string) string {
	raw, _ := os.ReadFile(file)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// real fetches something from the actual internet and keeps it.
func real(w http.ResponseWriter, address string) {
	sum := sha256.Sum256([]byte(address))
	file := filepath.Join("/data/cache", hex.EncodeToString(sum[:8]))
	if raw, err := os.ReadFile(file); err == nil {
		w.Write(raw)
		return
	}
	res, err := http.Get(address)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if res.StatusCode == http.StatusOK {
		os.WriteFile(file, raw, 0o644)
	}
	w.WriteHeader(res.StatusCode)
	w.Write(raw)
}
