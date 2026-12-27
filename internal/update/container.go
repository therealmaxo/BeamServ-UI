package update

import (
	"os"
	"path/filepath"
	"strings"
)

// A container cannot replace the program of its image. Newer versions go into the data folder, and whichever
// program is started hands over to the newest one there, see cmd/beamserv-ui.

func (p Program) keptFolder() string { return filepath.Join(p.DataDir, "program") }

// Kept returns the newest program in the data folder, or nothing if there is none newer than this one.
func (p Program) Kept() (path string) {
	entries, _ := os.ReadDir(p.keptFolder())
	newest := p.Version
	for _, e := range entries {
		version, ok := strings.CutPrefix(e.Name(), p.Name+"-")
		if ok && !strings.HasSuffix(version, newSuffix) && Newer(version, newest) {
			newest, path = version, filepath.Join(p.keptFolder(), e.Name())
		}
	}
	return path
}

// keep puts a new version into the data folder and removes the ones before it.
func (p Program) keep(version string, program []byte) error {
	if err := os.MkdirAll(p.keptFolder(), 0o700); err != nil {
		return err
	}
	name := p.Name + "-" + version
	path := filepath.Join(p.keptFolder(), name)
	if err := try(path+newSuffix, program); err != nil {
		return err
	}
	if err := os.Rename(path+newSuffix, path); err != nil {
		return err
	}
	running, _ := ownFile() // still needed for the new start
	entries, _ := os.ReadDir(p.keptFolder())
	for _, e := range entries {
		if old := filepath.Join(p.keptFolder(), e.Name()); e.Name() != name && old != running {
			os.Remove(old)
		}
	}
	return nil
}
