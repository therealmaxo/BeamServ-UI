//go:build !windows

package game

import "os/exec"

func withoutWindow(*exec.Cmd) {}

func endWithProgram(*exec.Cmd) {}
