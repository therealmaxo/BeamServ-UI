package program

import (
	"os"
	"os/exec"
)

// StartAgain starts the new version in the same window.
func StartAgain() error {
	if fileErr != nil {
		return fileErr
	}
	cmd := exec.Command(file, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
