package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// updates remembers whether there is a newer version of this app.
type updates struct {
	from   update.Source
	busy   atomic.Bool
	mu     sync.Mutex
	latest string
}

func (u *updates) newer() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.latest
}

// lookForUpdates asks GitHub once a day. A button for the new version then appears next to the buttons of the window.
func (a *app) lookForUpdates() {
	for version != "dev" {
		// While it runs servers, the website of this computer takes care of updates, also of this app
		if latest, err := a.updates.from.Latest(context.Background()); err == nil && update.Newer(latest, version) && !a.host.running() {
			a.updates.mu.Lock()
			a.updates.latest = latest
			a.updates.mu.Unlock()
			a.window.showFrame()
		}
		time.Sleep(24 * time.Hour)
	}
}

// installUpdate replaces this program and starts it again.
func (a *app) installUpdate() {
	if !update.MayReplace() { // it came with a package
		openOutside(update.Repository + "/releases/latest")
		return
	}
	if a.host.running() && !a.window.ask(a.text("Your servers on this computer stop for the update. Continue?")) {
		return
	}
	if a.updates.busy.Swap(true) {
		return
	}
	a.window.showFrame()
	go func() {
		_, err := update.Program{Name: name, Version: version}.Update(context.Background(), a.updates.from)
		if err == nil {
			a.host.stop()
			err = startAgain()
		}
		slog.Error("updating the app", "error", err)
		a.updates.busy.Store(false)
		a.window.showFrame()
		text, _ := json.Marshal(err.Error())
		a.window.runScript("window.beamservPage?.say(" + string(text) + ")")
	}()
}
