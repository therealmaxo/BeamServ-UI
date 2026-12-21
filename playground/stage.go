package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/ui"
)

//go:embed page
var pages embed.FS

// stage is the website of the playground, where everything can be set off.
type stage struct {
	inbox    *inbox
	cloud    *cloud
	releases *releases
	setup    *instance
	demo     *instance
}

func (s *stage) routes() http.Handler {
	page, err := fs.Sub(pages, "page")
	must(err)
	routes := http.NewServeMux()
	routes.Handle("GET /", http.FileServerFS(page))
	routes.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(ui.Files())))
	routes.Handle("GET /apps/", http.StripPrefix("/apps/", http.FileServer(http.Dir(appsDir))))
	routes.HandleFunc("GET /examples/{id}", func(w http.ResponseWriter, r *http.Request) {
		file, content, ok := example(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
		w.Write(content)
	})
	routes.HandleFunc("GET /api/values", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, allValues()) })
	routes.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, s.state()) })
	routes.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Action, Value string
			On            bool
		}
		if r.Header.Get("X-App") == "" || json.NewDecoder(r.Body).Decode(&in) != nil { // other websites cannot set that header
			http.Error(w, "unreadable", http.StatusBadRequest)
			return
		}
		if err := s.do(in.Action, in.Value, in.On); err != nil {
			slog.Error("playground", "action", in.Action, "error", err)
			reply(w, 500, object{"error": err.Error()})
			return
		}
		reply(w, 200, s.state())
	})
	return noCache(routes)
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

type app struct {
	File string `json:"file"`
	Size int64  `json:"size"`
}

func apps() []app {
	list := []app{}
	entries, _ := os.ReadDir(appsDir)
	for _, e := range entries {
		if f, err := e.Info(); err == nil && strings.HasPrefix(e.Name(), "beamserv-ui-app-") {
			list = append(list, app{e.Name(), f.Size()})
		}
	}
	return list
}

func (s *stage) state() object {
	return object{
		"setup":     object{"port": s.setup.port, "running": s.setup.running(), "code": s.setup.code()},
		"demo":      object{"port": s.demo.port, "running": s.demo.running(), "code": s.demo.code()},
		"cloudAway": s.cloud.away.Load(), "modsAway": len(modFolders(awayName)) > 0, "later": s.releases.later.Load(),
		"messages": s.inbox.list(), "apps": apps(), "version": version,
	}
}

func (s *stage) do(action, value string, on bool) error {
	switch action {
	case "reset":
		if value == "setup" {
			return s.setup.reset()
		}
		return s.demo.reset()
	case "join":
		return somebodyJoins()
	case "leave":
		return everybodyLeaves()
	case "crash":
		return errors.Join(crash("/data/demo/servers/*/game"), crash(panelServers[0].dir()))
	case "guess":
		return s.guess()
	case "modsAway":
		return moveMods(on)
	case "later":
		s.releases.later.Store(on)
	case "cloudAway":
		s.cloud.away.Store(on)
	case "cloud":
		file, content, ok := example(value)
		if !ok {
			return errors.New("there is no such example")
		}
		return os.WriteFile(filepath.Join(cloudDir, file), content, 0o666)
	case "clear":
		s.inbox.clear()
	default:
		return errors.New("unknown action")
	}
	return nil
}

// guess tries wrong passwords until BeamServ-UI blocks the account and tells the owner.
func (s *stage) guess() error {
	v := visit(s.demo)
	for range 7 {
		if v.signIn("friend", "wrong-password") == nil {
			return errors.New("the demo takes any password")
		}
	}
	return nil
}

const modsName, awayName = "Client", "Client.away"

func modFolders(name string) []string {
	folders, _ := filepath.Glob("/data/demo/servers/*/game/Resources/" + name)
	return folders
}

// moveMods lets the mod folder of the demo disappear, as if a network drive was gone.
func moveMods(away bool) error {
	from, to := modsName, awayName
	if !away {
		from, to = to, from
	}
	var all error
	for _, folder := range modFolders(from) {
		all = errors.Join(all, os.Rename(folder, filepath.Join(filepath.Dir(folder), to)))
	}
	return all
}
