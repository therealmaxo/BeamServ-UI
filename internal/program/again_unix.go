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
	return syscall.Exec(file, os.Args, os.Environ())
}
