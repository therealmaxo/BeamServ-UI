package main

import (
	_ "embed"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// window is what each system has to offer. Its frame is drawn by the page, see frame.js.
type window interface {
	navigate(address string) // may be called from anywhere
	ask(question string) bool
	run() // returns when the window was closed

	drag()              // moves the window until the mouse button is released
	resize(side string) // the same for an edge: n, ne, e, ...
	minimize()
	maximize() // or back
	close()
	showFrame()              // may be called from anywhere
	runScript(script string) // the same
	setZoom(factor float64)  // the same; 1 is the normal size
}

// events are called by the window, all on its own thread.
type events struct {
	start    func()
	open     func(address string)
	failed   func() // a page could not be loaded
	update   func()
	mayClose func() bool
	shutdown func() // the computer goes off
	frame    func(maximized bool) frameState
	zoom     func(how string) // in, out, reset or a factor
}

// frameState is what a page needs to know to draw the frame.
type frameState struct {
	Maximized bool       `json:"maximized"`
	Update    string     `json:"update"` // a newer version of this app
	Updating  bool       `json:"updating"`
	Zoom      float64    `json:"zoom"`
	Words     frameWords `json:"words"`
}

type frameWords struct {
	Minimize string `json:"minimize"`
	Maximize string `json:"maximize"`
	Restore  string `json:"restore"`
	Close    string `json:"close"`
	Update   string `json:"update"`
}

//go:embed frame.js
var frameSource string

// script runs in every page before anything else. tell is how a page sends a text to the program on this system.
func script(tell, options string) string {
	return "(() => {\n" + frameSource + "\nframe({ tell: " + tell + ", " + options + " });\n})();"
}

// frameScript tells a page how the frame looks right now.
func (e events) frameScript(maximized bool) string {
	state, _ := json.Marshal(e.frame(maximized))
	return "window.beamservFrame?.(" + string(state) + ")"
}

// receive takes what a page sends with tell. A website can do no more than this.
func (e events) receive(w window, message string) {
	if side, ok := strings.CutPrefix(message, "size-"); ok {
		w.resize(side)
		return
	}
	if how, ok := strings.CutPrefix(message, "zoom-"); ok {
		e.zoom(how)
		return
	}
	switch message {
	case "start":
		e.start()
	case "frame":
		w.showFrame()
	case "update":
		e.update()
	case "drag":
		w.drag()
	case "minimize":
		w.minimize()
	case "maximize":
		w.maximize()
	case "close":
		w.close()
	default:
		e.open(message)
	}
}

// zoomSteps are the sizes a page can have, as in a browser with Ctrl and + or -.
var zoomSteps = []float64{0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

// nextZoom answers in, out, reset or a factor such as 1.25.
func nextZoom(now float64, how string) float64 {
	const near = 0.001
	switch how {
	case "reset":
		return 1
	case "in":
		for _, step := range zoomSteps {
			if step > now+near {
				return step
			}
		}
		return zoomSteps[len(zoomSteps)-1]
	case "out":
		for i := len(zoomSteps) - 1; i >= 0; i-- {
			if zoomSteps[i] < now-near {
				return zoomSteps[i]
			}
		}
		return zoomSteps[0]
	}
	factor, err := strconv.ParseFloat(how, 64)
	if err != nil || factor != factor { // not a number
		return now
	}
	return min(max(factor, zoomSteps[0]), zoomSteps[len(zoomSteps)-1])
}

func zoomFile(folder string) string { return filepath.Join(folder, "zoom") }

func loadZoom(folder string) float64 {
	raw, _ := os.ReadFile(zoomFile(folder))
	return nextZoom(1, strings.TrimSpace(string(raw)))
}

func saveZoom(folder string, factor float64) {
	if err := os.WriteFile(zoomFile(folder), []byte(strconv.FormatFloat(factor, 'f', -1, 64)), 0o600); err != nil {
		slog.Error("saving the zoom", "error", err)
	}
}

// shape is where the window was when it was closed.
type shape struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`
}

func shapeFile(folder string) string { return filepath.Join(folder, "window.json") }

// loadShape returns false when the window opens for the first time.
func loadShape(folder string) (s shape, ok bool) {
	raw, err := os.ReadFile(shapeFile(folder))
	return s, err == nil && json.Unmarshal(raw, &s) == nil && s.Width > 0 && s.Height > 0
}

func (s shape) save(folder string) {
	raw, err := json.Marshal(s)
	if err == nil {
		err = os.WriteFile(shapeFile(folder), raw, 0o600)
	}
	if err != nil {
		slog.Error("saving window.json", "error", err)
	}
}
