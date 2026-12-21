// BeamServ-UI with a window of its own, for Windows and Linux. It shows the website of a BeamServ-UI
// somewhere else, or runs one on this computer.
package main

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"

	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

const name = "beamserv-ui-app"

var version = "dev" // set by the build

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" { // an update asks that before it replaces the program
		fmt.Println(version)
		return
	}
	if isOpenAlready() {
		return
	}
	if err := run(); err != nil {
		showError(err)
		os.Exit(1)
	}
}

func run() error {
	folder, err := homeFolder()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	writeLog(filepath.Join(folder, "app.log"))
	a := &app{places: loadPlaces(filepath.Join(folder, "places.json")), host: newHost(filepath.Join(folder, "data")), updates: updates{from: update.GitHub}, folder: folder}
	a.zoom.Store(math.Float64bits(loadZoom(folder)))
	defer a.host.stop()
	address, err := a.serve()
	if err != nil {
		return err
	}
	visit := 0
	choose := func() {
		visit++ // a new address, as otherwise nothing happens if this page is open already
		a.window.navigate(fmt.Sprintf("%s?%d#choose", address, visit))
	}
	w, err := newWindow(folder, events{
		start:    choose,
		open:     openOutside,
		failed:   func() { a.notice.Store("Not reachable"); choose() },
		update:   a.installUpdate,
		mayClose: a.mayClose,
		shutdown: a.host.stop,
		frame:    a.frame,
		zoom:     a.changeZoom,
	})
	if err != nil {
		return err
	}
	a.window = w
	w.setZoom(a.zoomNow())
	a.host.restart = func() {
		if err := startAgain(); err != nil {
			slog.Error("starting the new version", "error", err)
		}
	}
	go a.lookForUpdates()
	w.navigate(address)
	w.run()
	return nil
}

// writeLog keeps the messages of the last start, as there is no console.
func writeLog(path string) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(file, os.Stderr), nil)))
}
