package program

import (
	"os"
	"path/filepath"
)

// file is the path of this program. It is found out early, because an update moves the file.
var file, fileErr = os.Executable()

func File() (string, error) { return file, fileErr }

// Folder is where this program lies, or empty if that cannot be found out.
func Folder() string {
	if fileErr != nil {
		return ""
	}
	return filepath.Dir(file)
}
