package mods

import (
	"archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Found struct{ Path, Name string }

// Collect finds the mods inside an archive. They end up in work, or it is the file itself.
func Collect(file, name, work string, limit int64, tick Tick) ([]Found, []string, error) {
	a := &unpacker{work: work, limit: limit, tick: tick}
	return a.collect(file, name, 0)
}

func (a *unpacker) fresh(prefix, suffix string) string {
	a.next++
	return filepath.Join(a.work, fmt.Sprintf("%s%d%s", prefix, a.next, suffix))
}

func (a *unpacker) collect(file, name string, depth int) ([]Found, []string, error) {
	kind, err := kindOf(file)
	if err != nil {
		return nil, nil, err
	}
	if kind == "zip" {
		ready, err := a.readyMod(file)
		if err != nil {
			return nil, nil, err
		}
		if ready {
			return []Found{{file, CleanName(name)}}, nil, nil
		}
	}
	if depth >= maxDepth {
		return nil, nil, Rejected("Nested too deeply")
	}
	root := a.fresh("x", "")
	if err := a.extract(file, kind, root); err != nil {
		return nil, nil, err
	}
	w := &walker{unpacker: a, root: root, depth: depth}
	if err := w.walk(root, name); err != nil {
		return nil, nil, err
	}
	if len(w.found) > 0 {
		return w.found, w.notes, nil
	}
	switch len(w.notes) {
	case 0:
		return nil, nil, Rejected("No BeamNG mod found")
	case 1:
		return nil, nil, Rejected(w.notes[0])
	}
	return nil, nil, Rejected(fmt.Sprintf("No BeamNG mod found (%d problems)", len(w.notes)))
}

// readyMod tells whether a ZIP can be used as it is.
func (a *unpacker) readyMod(file string) (bool, error) {
	z, err := a.readZip(file)
	if err != nil {
		return false, err
	}
	defer z.Close()
	var names []string
	for _, f := range z.File {
		names = append(names, zipName(f))
		if f.Method != zip.Store && f.Method != zip.Deflate || strings.Contains(f.Name, `\`) {
			return false, nil
		}
	}
	if !isMod(names) {
		return false, nil
	}
	return true, a.verify(z)
}

// walker searches an unpacked archive for mods, also in archives within it.
type walker struct {
	*unpacker
	root  string
	depth int
	found []Found
	notes []string
}

func (w *walker) walk(folder, label string) error {
	if w.isServerPlugin(folder) {
		w.notes = append(w.notes, "Server plugin skipped")
		return nil
	}
	names, err := filesBelow(folder)
	if err != nil {
		return err
	}
	if isMod(names) {
		target := w.fresh("p", ".zip")
		if err := w.pack(folder, target); err != nil {
			return err
		}
		w.found = append(w.found, Found{target, CleanName(label)})
		return nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name()) })
	for _, e := range entries {
		path := filepath.Join(folder, e.Name())
		switch {
		case junk[strings.ToLower(e.Name())]:
		case e.IsDir():
			err = w.walk(path, e.Name())
		case IsArchive(e.Name()):
			err = w.nested(path, e.Name())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// nested handles an archive inside the archive. If it is unusable, the others still count.
func (w *walker) nested(path, name string) error {
	found, notes, err := w.collect(path, name, w.depth+1)
	var rejected Rejected
	if errors.As(err, &rejected) {
		notes = append(notes, name+": "+rejected.Error())
	} else if err != nil {
		return err
	}
	w.found, w.notes = append(w.found, found...), append(w.notes, notes...)
	return nil
}

// isServerPlugin recognises Resources/Server, which does not belong to the players.
func (w *walker) isServerPlugin(folder string) bool {
	rel, _ := filepath.Rel(w.root, folder)
	return strings.Contains("/"+strings.ToLower(filepath.ToSlash(rel))+"/", "/resources/server/")
}

func filesBelow(folder string) ([]string, error) {
	var names []string
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(folder, p)
			names = append(names, filepath.ToSlash(rel))
		}
		return err
	})
	return names, err
}
