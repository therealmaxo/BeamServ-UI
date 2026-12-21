package mods

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// signature changes whenever a file changes.
func signature(info fs.FileInfo) string {
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

// remember looks into the mod and notes what it is.
func (l *Library) remember(info fs.FileInfo, hash, origin string) error {
	sig := signature(info)
	about, err := Describe(l.modPath(info.Name()), sig, l.thumbs)
	if err != nil {
		about = Info{Kind: "broken", IDs: []string{}}
	}
	return l.db.SaveMod(store.Mod{
		File: info.Name(), Sig: sig, Size: info.Size(), Hash: hash, Added: info.ModTime().Unix(), Origin: origin,
		Kind: about.Kind, Title: about.Title, IDs: about.IDs, Thumb: about.Thumb,
	})
}

// scan compares what is known with the folder, as people may also put files there directly.
// It takes up at most one mod and then returns true.
func (l *Library) scan() bool {
	files, err := l.files()
	if err != nil {
		return false
	}
	index, err := l.readIndex()
	if err != nil {
		return false
	}
	mods, err := l.db.Mods()
	if err != nil {
		slog.Error("reading the mods", "error", err)
		return false
	}
	known := map[string]string{}
	for _, m := range mods {
		known[m.File] = m.Sig
	}
	l.forgetGone(files, known)
	for _, info := range files {
		entry, listed := index[info.Name()]
		upToDate := listed && entry.fits(info)
		if known[info.Name()] == signature(info) && upToDate || l.stillCopied(info) {
			continue
		}
		if !upToDate && !l.enterHash(info, &entry) {
			continue
		}
		if known[info.Name()] != signature(info) {
			if err := l.remember(info, entry.Hash, "folder"); err != nil {
				slog.Error("remembering a mod", "error", err)
				continue
			}
		}
		return true
	}
	return false
}

func (l *Library) forgetGone(files []fs.FileInfo, known map[string]string) {
	present := map[string]bool{}
	for _, info := range files {
		present[info.Name()] = true
	}
	for name := range known {
		if !present[name] {
			if err := l.db.ForgetMod(name); err != nil {
				slog.Error("forgetting a mod", "error", err)
			}
		}
	}
}

// stillCopied waits until a new file looks the same twice in a row.
func (l *Library) stillCopied(info fs.FileInfo) bool {
	name, sig := info.Name(), signature(info)
	if time.Since(info.ModTime()) < 2*time.Minute && l.copying[name] != sig {
		l.copying[name] = sig
		return true
	}
	delete(l.copying, name)
	return false
}

func (l *Library) enterHash(info fs.FileInfo, entry *indexEntry) bool {
	path := l.modPath(info.Name())
	hash, err := hashFile(path, func(float64) {})
	if err != nil {
		return false
	}
	if now, err := os.Stat(path); err != nil || signature(now) != signature(info) {
		return false // changed while reading
	}
	*entry = newIndexEntry(info, hash, entry.Protected)
	l.changeIndex(func(index map[string]any) { index[info.Name()] = *entry })
	return true
}
