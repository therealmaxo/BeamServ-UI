package game

import (
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	crashWindow = 10 * time.Minute
	maxCrashes  = 5 // within the window, then it stays off
	stopTimeout = 15 * time.Second
)

// Local runs the BeamMP server as a child process and keeps it running. It is a Server and a Console.
type Local struct {
	folder
	output
	remember func(on bool) // stores whether the server is meant to run

	mu      sync.Mutex
	process *process // nil: off
	wanted  bool
	crashes []time.Time
}

type process struct {
	cmd      *exec.Cmd
	input    io.WriteCloser
	ended    chan struct{}
	since    time.Time
	stopping bool
	usage    usage
}

func NewLocal(dir string, remember func(on bool)) *Local {
	return &Local{folder: folder(dir), remember: remember}
}

func (l *Local) Power() (Power, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.process
	if p == nil {
		return Power{Status: Offline}, nil
	}
	status := Running
	if p.stopping {
		status = Stopping
	}
	cpu, memory := p.usage.read(p.cmd.Process.Pid)
	return Power{Status: status, CPU: cpu, Memory: memory, Uptime: int64(time.Since(p.since).Seconds())}, nil
}

func (l *Local) Command(line string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.process == nil {
		return ErrOff
	}
	_, err := io.WriteString(l.process.input, strings.NewReplacer("\r", " ", "\n", " ").Replace(line)+"\n")
	return err
}

func (l *Local) Signal(signal string) error {
	switch signal {
	case Start:
		l.want(true)
		return l.start()
	case Stop:
		l.want(false)
		go l.Shutdown()
	case Restart:
		l.want(true)
		go func() {
			l.Shutdown()
			l.startOrSay()
		}()
	default:
		return errors.New("Unknown command")
	}
	return nil
}

func (l *Local) want(on bool) {
	l.mu.Lock()
	l.wanted, l.crashes = on, nil
	l.mu.Unlock()
	if l.remember != nil {
		l.remember(on)
	}
}

// Resume starts the server if it was running before BeamServ-UI ended.
func (l *Local) Resume() {
	l.mu.Lock()
	l.wanted = true
	l.mu.Unlock()
	l.startOrSay()
}

func (l *Local) startOrSay() {
	if err := l.start(); err != nil {
		l.add("BeamServ-UI: " + err.Error())
	}
}

func (l *Local) start() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.process != nil {
		return nil
	}
	program, err := filepath.Abs(filepath.Join(string(l.folder), Binary()))
	if err != nil {
		return err
	}
	if !exists(program) {
		return errors.New("The BeamMP server is missing in the server folder")
	}
	cmd := exec.Command(program)
	cmd.Dir = string(l.folder)
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	reader, writer := io.Pipe()
	cmd.Stdout, cmd.Stderr = writer, writer
	withoutWindow(cmd)
	if err := cmd.Start(); err != nil {
		slog.Error("starting the BeamMP server", "error", err)
		return errors.New("The BeamMP server does not start")
	}
	endWithProgram(cmd)
	p := &process{cmd: cmd, input: input, ended: make(chan struct{}), since: time.Now()}
	l.process = p
	go l.output.read(reader)
	go func() {
		err := cmd.Wait()
		writer.Close()
		l.ended(p, err)
		close(p.ended)
	}()
	return nil
}

// ended runs when the process is gone. After a crash it is started again, but not forever.
func (l *Local) ended(p *process, err error) {
	l.mu.Lock()
	l.process = nil
	crashed := l.wanted && !p.stopping
	if crashed {
		l.crashes = append(recent(l.crashes), time.Now())
	}
	count := len(l.crashes)
	l.mu.Unlock()
	if !crashed {
		return
	}
	text := "BeamServ-UI: the server has ended"
	if err != nil {
		text += " (" + err.Error() + ")"
	}
	if count > maxCrashes {
		l.add(text + ", giving up after several attempts")
		l.want(false)
		return
	}
	wait := time.Duration(count*count) * 2 * time.Second
	l.add(text + ", starting again in " + wait.String())
	time.AfterFunc(wait, func() {
		l.mu.Lock()
		wanted := l.wanted
		l.mu.Unlock()
		if wanted {
			l.startOrSay()
		}
	})
}

func recent(crashes []time.Time) (kept []time.Time) {
	for _, t := range crashes {
		if time.Since(t) < crashWindow {
			kept = append(kept, t)
		}
	}
	return kept
}

// Shutdown ends the server properly and waits until it is gone.
func (l *Local) Shutdown() {
	l.mu.Lock()
	p := l.process
	if p == nil {
		l.mu.Unlock()
		return
	}
	p.stopping = true
	l.mu.Unlock()
	io.WriteString(p.input, "exit\n")
	p.input.Close() // otherwise the server keeps waiting for input after shutting down
	select {
	case <-p.ended:
	case <-time.After(stopTimeout):
		slog.Warn("the BeamMP server does not react, killing it")
		p.cmd.Process.Kill()
		<-p.ended
	}
}
