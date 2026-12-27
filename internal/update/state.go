package update

import (
	"encoding/json"
	"log/slog"
	"os"
	"sync"
)

// The steps of an update. The interface translates them.
const (
	starting    = "Starting"
	downloading = "Downloading"
	installing  = "Installing"
	confirming  = "Confirm the installation with your password"
	restarting  = "Restarting"
)

// downloaded is the part of an update that is done after the download.
const downloaded = 0.9

// Progress is told what happens right now and which part of the whole update is done, from 0 to 1.
type Progress func(step string, part float64)

// State tells how far an update is.
type State struct {
	Step  string  `json:"step,omitempty"` // empty if there is none
	Part  float64 `json:"part"`
	Error string  `json:"error,omitempty"` // why the last one failed
}

// Tracker remembers the state for those who show it.
type Tracker struct {
	mu    sync.Mutex
	state State
}

// Begin returns false if an update is going on already.
func (t *Tracker) Begin() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state.Step != "" {
		return false
	}
	t.state = State{Step: starting}
	return true
}

func (t *Tracker) Progress(step string, part float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = State{Step: step, Part: part}
}

// End says that the new version is about to start, or what went wrong.
func (t *Tracker) End(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = ended(err)
}

func (t *Tracker) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func ended(err error) State {
	if err != nil {
		return State{Error: err.Error()}
	}
	return State{Step: restarting, Part: 1}
}

// stateFile is where an update that runs as root tells the website how far it is. Only root may write there.
var stateFile = "/run/beamserv-ui-update.json"

// Publish is for updates that the website started through systemd. For everybody else it does nothing.
func Publish() (progress Progress, end func(error)) {
	if os.Geteuid() != 0 { // also on Windows
		return func(string, float64) {}, func(error) {}
	}
	last := State{Part: -1}
	progress = func(step string, part float64) {
		if step == last.Step && part-last.Part < 0.01 {
			return
		}
		last = State{Step: step, Part: part}
		last.save()
	}
	return progress, func(err error) { ended(err).save() }
}

func (s State) save() {
	raw, err := json.Marshal(s)
	if err == nil {
		err = os.WriteFile(stateFile+".new", raw, 0o644)
	}
	if err == nil {
		err = os.Rename(stateFile+".new", stateFile)
	}
	if err != nil {
		slog.Warn("telling how far the update is", "error", err)
	}
}
