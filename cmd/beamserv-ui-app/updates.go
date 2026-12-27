package main

import (
	"context"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// updates remembers whether there is a newer version of this app and how far its installation is.
type updates struct {
	update.Tracker
	from   update.Source
	mu     sync.Mutex
	latest string
	way    string
}

func (u *updates) newer() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.latest
}

var self = update.Program{Name: update.AppName, Version: version}

// lookForUpdates asks GitHub once a day. A button for the new version then appears next to the buttons of the window.
func (a *app) lookForUpdates() {
	for version != "dev" {
		// While it runs servers, the website of this computer takes care of updates, also of this app
		if latest, err := a.updates.from.Latest(context.Background()); err == nil && update.Newer(latest, version) && !a.host.running() {
			way := self.Way()
			a.updates.mu.Lock()
			a.updates.latest, a.updates.way = latest, way
			a.updates.mu.Unlock()
			a.window.showFrame()
		}
		time.Sleep(24 * time.Hour)
	}
}

const timeToSee = 2200 * time.Millisecond // that it worked, before the app starts again

// installUpdate installs the new version and starts it. Meanwhile the first page shows how far it is.
func (a *app) installUpdate() {
	a.updates.mu.Lock()
	way := a.updates.way
	a.updates.mu.Unlock()
	if way == "" { // nothing was found
		return
	}
	if way == update.ByHand {
		openOutside(update.Repository + "/releases/latest")
		return
	}
	if a.host.running() && !a.window.ask(a.text("Your servers on this computer stop for the update. Continue?")) {
		return
	}
	if !a.updates.Begin() {
		return
	}
	a.showFirst("update")
	a.window.showFrame()
	go func() {
		err := self.Update(context.Background(), a.updates.from, a.updates.Progress)
		if err == nil {
			a.host.stop()
			a.updates.End(nil)
			time.Sleep(timeToSee)
			err = startAgain()
		}
		slog.Error("updating the app", "error", err)
		a.updates.End(err)
		a.window.showFrame()
	}()
}

func (a *app) updateState(url.Values) (any, error) {
	return map[string]any{"version": a.updates.newer(), "progress": a.updates.State()}, nil
}
