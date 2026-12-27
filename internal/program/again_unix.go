//go:build !windows

package program

import (
	"os"
	"syscall"
)

// StartAgain replaces this process with the new version.
func StartAgain() error {
	if fileErr != nil {
		return fileErr
	}
	return HandOver(file)
}

// HandOver replaces this process with another program. It only returns if that did not work.
func HandOver(program string) error { return syscall.Exec(program, os.Args, os.Environ()) }
