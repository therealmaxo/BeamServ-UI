package mods

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

// BeamMP keeps the checksums of all mods in mods.json. It computes them only for mods that are missing there,
// and stands still meanwhile. So BeamServ-UI enters them beforehand.

type indexEntry struct {
	Size      int64  `json:"filesize"`
	Hash      string `json:"hash"`
	Written   int64  `json:"lastwrite"`
	Protected bool   `json:"protected"`
}

func (l *Library) indexPath() string { return l.modPath("mods.json") }

// readIndex returns an empty index if there is no file yet.
func (l *Library) readIndex() (map[string]indexEntry, error) {
	index := map[string]indexEntry{}
	raw, err := os.ReadFile(l.indexPath())
	if missing(err) {
		return index, nil
	}
	if err != nil {
		return nil, err
	}
	return index, json.Unmarshal(raw, &index)
}

// changeIndex edits the file but keeps everything in it that BeamServ-UI does not know.
func (l *Library) changeIndex(edit func(map[string]any)) {
	index := map[string]any{}
	raw, err := os.ReadFile(l.indexPath())
	if err == nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		err = d.Decode(&index)
	}
	if err != nil && !missing(err) {
		slog.Warn("mods.json is not readable, leaving it alone", "error", err)
		return
	}
	before := mustJSON(index)
	edit(index)
	after := mustJSON(index)
	if bytes.Equal(before, after) {
		return
	}
	draft := filepath.Join(l.server.StagingDir(), "mods."+randomName()+".json")
	err = os.WriteFile(draft, after, 0o644)
	if err == nil {
		err = os.Rename(draft, l.indexPath())
	}
	if err != nil {
		slog.Warn("writing mods.json", "error", err)
		os.Remove(draft)
	}
}

func mustJSON(v any) []byte {
	raw, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		panic(err) // only plain data
	}
	return raw
}

func newIndexEntry(info fs.FileInfo, hash string, protected bool) indexEntry {
	return indexEntry{info.Size(), hash, fileClock(info.ModTime().UnixNano()), protected}
}

func (e indexEntry) fits(info fs.FileInfo) bool {
	return e.Size == info.Size() && e.Written >= fileClock(info.ModTime().UnixNano())
}

func hashFile(path string, progress func(float64)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	var done int64
	count := countWriter(func(n int64) {
		done += n
		progress(float64(done) / float64(max(info.Size(), 1)))
	})
	if _, err := io.CopyBuffer(io.MultiWriter(sum, count), f, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
