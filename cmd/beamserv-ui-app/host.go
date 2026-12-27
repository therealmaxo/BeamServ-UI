package main

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/program"
)

// host runs BeamServ-UI within this program.
type host struct {
	dataDir string
	restart func() // after an update

	mu     sync.Mutex
	now    *hosting
	cancel context.CancelFunc
}

type hosting struct {
	address string
	ended   chan struct{}
}

func newHost(dataDir string) *host { return &host{dataDir: dataDir} }

func (h *host) running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.now != nil
}

// start returns the address of the website on this computer, once it answers.
func (h *host) start() (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now != nil {
		return h.now.address, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	failed := make(chan error, 1)
	run := &hosting{ended: make(chan struct{})}
	go func() {
		again, err := program.Run(ctx, program.Options{
			Name: self.Name, Version: self.Version, DataDir: h.dataDir,
			Ready: func(listen, code string) { ready <- onThisComputer(listen, code) },
		})
		if err != nil {
			slog.Error("running BeamServ-UI", "error", err)
		}
		close(run.ended)
		failed <- err
		h.mu.Lock()
		if h.now == run {
			h.now = nil
		}
		h.mu.Unlock()
		if again {
			h.restart()
		}
	}()
	select {
	case run.address = <-ready:
		h.now, h.cancel = run, cancel
		return run.address, nil
	case err := <-failed:
		cancel()
		// maybe it runs already, as a service or in another window
		if found, findErr := greet("http://localhost:3010"); findErr == nil {
			return found.Address, nil
		}
		return "", err
	}
}

// stop ends the website and the game servers on this computer.
func (h *host) stop() {
	h.mu.Lock()
	now := h.now
	h.mu.Unlock()
	if now == nil {
		return
	}
	h.cancel()
	select {
	case <-now.ended:
	case <-time.After(20 * time.Second):
	}
}

func onThisComputer(listen, code string) string {
	_, port, _ := net.SplitHostPort(listen)
	address := "http://localhost:" + port
	if code != "" {
		address += "/#" + code
	}
	return address
}
