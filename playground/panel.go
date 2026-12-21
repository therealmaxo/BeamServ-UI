package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

const (
	panelURL = "https://panel.example"
	panelKey = "ptlc_playground"
	panelDir = "/data/panel/volumes"
)

// panelServer is a BeamMP server that the imitated panel takes care of.
type panelServer struct {
	uuid, name string
	port       int
	run        *game.Local
}

var panelServers = []*panelServer{
	{uuid: "aaaaaaaa-1111-4111-8111-111111111111", name: "Drift Night", port: 30901},
	{uuid: "bbbbbbbb-2222-4222-8222-222222222222", name: "Race Track", port: 30902},
}

func (s *panelServer) dir() string { return filepath.Join(panelDir, s.uuid) }

func (s *panelServer) ready() bool {
	_, err := os.Stat(filepath.Join(s.dir(), "ready"))
	return err == nil
}

// prepare installs the server once. It has Cobalt Essentials and CEI, but not yet what BeamServ-UI needs itself.
func (s *panelServer) prepare() error {
	if s.ready() {
		return nil
	}
	options := game.Options{Name: s.name, AuthKey: authKey, Map: "/levels/gridmap_v2/info.json", Port: s.port, MaxPlayers: 12, MaxCars: 3, Private: true}
	if err := game.InstallLocal(context.Background(), s.dir(), options, func(string, float64) {}); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.dir(), extensions, "WebBridge.lua")); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir(), "ready"), nil, 0o644)
}

// startPanel plays the part of the Pterodactyl API that BeamServ-UI uses.
func startPanel() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /api/client", func(w http.ResponseWriter, r *http.Request) {
		list := []object{}
		for _, s := range panelServers {
			list = append(list, object{"attributes": object{"uuid": s.uuid, "name": s.name}})
		}
		reply(w, 200, object{"data": list})
	})
	for _, s := range panelServers {
		s.run = game.NewLocal(s.dir(), nil)
		go func() {
			for err := s.prepare(); err != nil; err = s.prepare() {
				slog.Warn("preparing "+s.name, "error", err)
				pause(10)
			}
			s.run.Resume()
		}()
		s.addRoutes(routes, "/api/client/servers/"+s.uuid[:8])
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+panelKey {
			http.Error(w, "unknown key", http.StatusUnauthorized)
			return
		}
		routes.ServeHTTP(w, r)
	})
}

func (s *panelServer) addRoutes(routes *http.ServeMux, at string) {
	routes.HandleFunc("GET "+at+"/resources", func(w http.ResponseWriter, r *http.Request) {
		power, _ := s.run.Power()
		reply(w, 200, object{"attributes": object{"current_state": power.Status, "resources": object{
			"cpu_absolute": power.CPU, "memory_bytes": power.Memory, "uptime": power.Uptime * int64(time.Second/time.Millisecond)}}})
	})
	routes.HandleFunc("GET "+at+"/files/contents", func(w http.ResponseWriter, r *http.Request) {
		raw, err := s.run.ReadFile(r.URL.Query().Get("file")[1:])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Write(raw)
	})
	routes.HandleFunc("POST "+at+"/files/write", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err == nil {
			err = s.run.WriteFile(r.URL.Query().Get("file")[1:], raw)
		}
		done(w, err)
	})
	routes.HandleFunc("POST "+at+"/command", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Command string }
		json.NewDecoder(r.Body).Decode(&in)
		done(w, s.run.Command(in.Command))
	})
	routes.HandleFunc("POST "+at+"/power", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Signal string }
		json.NewDecoder(r.Body).Decode(&in)
		done(w, s.run.Signal(in.Signal))
	})
}

func done(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway) // the panel also says that when a server is off
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
