// Package game controls game servers. Every way to run one implements Server.
package game

import "errors"

// States of a server.
const (
	Offline  = "offline"
	Starting = "starting"
	Running  = "running"
	Stopping = "stopping"
	Unknown  = "unknown"
)

type Power struct {
	Status string  `json:"status"`
	CPU    float64 `json:"cpu"`    // percent of one core
	Memory int64   `json:"memory"` // bytes
	Uptime int64   `json:"uptime"` // seconds
	Error  string  `json:"error,omitempty"`
}

// Signals for Server.Signal.
const (
	Start   = "start"
	Stop    = "stop"
	Restart = "restart"
)

// Server is a BeamMP server, no matter who runs it. Paths are relative to the server folder.
type Server interface {
	Power() (Power, error)
	Signal(signal string) error
	Command(line string) error
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}

// Console is implemented by servers whose output BeamServ-UI can read.
type Console interface {
	Lines(after int64) (lines []Line, last int64)
}

type Line struct {
	Number int64  `json:"number"`
	Text   string `json:"text"`
}

var ErrOff = errors.New("The server is off")
