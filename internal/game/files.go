package game

import (
	"errors"
	"os"
	"path/filepath"
)

// folder gives access to the files of a server on this machine.
type folder string

func (f folder) path(name string) (string, error) {
	name = filepath.FromSlash(name)
	if !filepath.IsLocal(name) {
		return "", errors.New("Invalid path")
	}
	return filepath.Join(string(f), name), nil
}

func (f folder) ReadFile(name string) ([]byte, error) {
	path, err := f.path(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// WriteFile replaces the file as a whole, so that nobody reads half of it.
func (f folder) WriteFile(name string, data []byte) error {
	path, err := f.path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
