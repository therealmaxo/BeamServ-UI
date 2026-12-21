package main

import (
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// instance is a BeamServ-UI that runs in the playground.
type instance struct {
	name, port string

	mu      sync.Mutex
	process *os.Process
	wipe    bool // start from the beginning next time
}

func newInstance(name, port string) *instance { return &instance{name: name, port: port} }

func (i *instance) dir() string     { return "/data/" + i.name }
func (i *instance) address() string { return "http://127.0.0.1:" + i.port }

// run keeps it running, also after an update.
func (i *instance) run() {
	for {
		if err := i.start(); err != nil {
			slog.Warn(i.name+" has ended", "error", err)
		}
		pause(1)
	}
}

func (i *instance) start() error {
	i.mu.Lock()
	if i.wipe {
		must(os.RemoveAll(i.dir()))
		i.wipe = false
	}
	// its own copy, as an update replaces the file
	program := filepath.Join(i.dir(), "program", "beamserv-ui")
	if _, err := os.Stat(program); err != nil {
		must(os.MkdirAll(filepath.Dir(program), 0o755))
		raw, err := os.ReadFile(filepath.Join(programs, "beamserv-ui"))
		must(err)
		must(os.WriteFile(program, raw, 0o755))
	}
	cmd := exec.Command(program)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(),
		"DATA_DIR="+i.dir(), "LISTEN=:"+i.port, "HTTPS_PROXY=http://"+proxyAddress, "HTTP_PROXY=http://"+proxyAddress, "SSL_CERT_FILE="+certificateFile,
		"SOURCE_AGE=5", "SOURCE_EVERY=10", "MIN_FREE_GB=1", // nobody wants to wait here
	)
	err := cmd.Start()
	i.process = cmd.Process
	i.mu.Unlock()
	if err != nil {
		return err
	}
	return cmd.Wait()
}

// reset throws everything away and starts again.
func (i *instance) reset() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.wipe = true
	return i.process.Signal(syscall.SIGTERM)
}

// code is what the setup asks for first. It is empty once the setup is done.
func (i *instance) code() string {
	raw, _ := os.ReadFile(filepath.Join(i.dir(), "setup-code"))
	return strings.TrimSpace(string(raw))
}

func (i *instance) running() bool {
	res, err := http.Get(i.address() + "/healthz")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
