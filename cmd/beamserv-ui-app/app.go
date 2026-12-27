package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"

	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/ui"
)

// here is stored instead of an address for the servers on this computer.
const here = "here"

type app struct {
	places   *places
	host     *host
	window   window
	updates  updates
	language atomic.Value // string; what the first page is shown in
	notice   atomic.Value // string; what the first page says once
	folder   string
	zoom     atomic.Uint64 // the bits of a float64, see window.go
	first    string        // address of the first page
	visits   atomic.Int64  // of the first page
}

// showFirst opens the first page. view is empty, choose or update, see ui/static/start/start.js.
func (a *app) showFirst(view string) {
	// Always a new address, as otherwise nothing happens if the page is open already
	a.window.navigate(fmt.Sprintf("%s?%d#%s", a.first, a.visits.Add(1), view))
}

func (a *app) zoomNow() float64 { return math.Float64frombits(a.zoom.Load()) }

// changeZoom makes all pages larger or smaller and remembers that.
func (a *app) changeZoom(how string) {
	factor := nextZoom(a.zoomNow(), how)
	a.zoom.Store(math.Float64bits(factor))
	saveZoom(a.folder, factor)
	a.window.setZoom(factor)
	a.window.showFrame()
}

// serve offers the first page under an address that nobody else on this computer can guess.
func (a *app) serve() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := "/" + rand.Text() + "/"
	routes := http.NewServeMux()
	files := http.StripPrefix(secret, http.FileServerFS(ui.Files()))
	routes.Handle("GET "+secret, files)
	answer := func(name string, f func(url.Values) (any, error)) {
		routes.HandleFunc("GET "+secret+"api/"+name, func(w http.ResponseWriter, r *http.Request) {
			reply, err := f(r.URL.Query())
			if err != nil {
				reply = map[string]string{"error": err.Error()}
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(reply)
		})
	}
	answer("state", a.state)
	answer("open", a.open)
	answer("forget", a.forget)
	answer("host", a.startHost)
	answer("update", a.updateState)
	go func() { slog.Error("first page", "error", http.Serve(listener, routes)) }()
	a.first = "http://" + listener.Addr().String() + secret + "start/"
	return nil
}

func (a *app) state(in url.Values) (any, error) {
	a.language.Store(in.Get("language"))
	slog.Info("the first page is open", "version", version) // the CI waits for this
	all, last := a.places.list()
	notice := a.notice.Swap("")
	return map[string]any{"version": version, "canHost": true, "hosting": a.host.running(), "places": all, "last": last, "notice": notice}, nil
}

type destination struct {
	Address string `json:"address"`
}

func (a *app) open(in url.Values) (any, error) {
	found, err := find(in.Get("address"))
	if err != nil {
		return nil, err
	}
	a.places.use(found)
	return destination{found.Address}, nil
}

func (a *app) forget(in url.Values) (any, error) {
	a.places.forget(in.Get("address"))
	return struct{}{}, nil
}

func (a *app) startHost(url.Values) (any, error) {
	address, err := a.host.start()
	if err != nil {
		return nil, err
	}
	a.places.useHere()
	return destination{address}, nil
}

func (a *app) mayClose() bool {
	if !a.host.running() {
		return true
	}
	return a.window.ask(a.text("Your servers on this computer stop when you close this window. Close it?"))
}

func (a *app) text(english string) string {
	language, _ := a.language.Load().(string)
	return i18n.Text(language, english)
}

func (a *app) frame(maximized bool) frameState {
	return frameState{
		Maximized: maximized, Update: a.updates.newer(), Updating: a.updates.State().Step != "", Zoom: a.zoomNow(),
		Words: frameWords{
			Minimize: a.text("Minimize"), Maximize: a.text("Maximize"), Restore: a.text("Restore"), Close: a.text("Close"),
			Update: a.text("Update the app"),
		},
	}
}
