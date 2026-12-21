package mods

import (
	"archive/zip"
	"compress/flate"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type packItem struct {
	path, name string
	info       fs.FileInfo
}

// pack turns an unpacked mod into a ZIP with vehicles/, levels/ and so on at the top level.
func (a *unpacker) pack(folder, target string) error {
	var files []packItem
	var total, done int64
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || junk[strings.ToLower(d.Name())] {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(folder, p)
		files = append(files, packItem{p, filepath.ToSlash(rel), info})
		total += info.Size()
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()
	side, err := os.Create(target + ".part")
	if err != nil {
		return err
	}
	defer os.Remove(side.Name())
	defer side.Close()
	deflate, err := flate.NewWriter(side, 5)
	if err != nil {
		return err
	}
	p := &packer{zip: zip.NewWriter(out), side: side, deflate: deflate, buf: make([]byte, 256<<10)}
	p.count = func(n int64) {
		done += n
		a.tick("packing", float64(done)/float64(max(total, 1)))
	}
	for _, f := range files {
		if err := p.add(f); err != nil {
			return err
		}
	}
	if err := p.zip.Close(); err != nil {
		return err
	}
	return out.Close()
}

type packer struct {
	zip     *zip.Writer
	side    *os.File
	deflate *flate.Writer
	buf     []byte
	count   func(int64)
}

// add compresses into a side file first: that way size and checksum come
// before the data in the ZIP, which every program understands.
func (p *packer) add(f packItem) error {
	if err := p.side.Truncate(0); err != nil {
		return err
	}
	if _, err := p.side.Seek(0, io.SeekStart); err != nil {
		return err
	}
	src, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer src.Close()
	p.deflate.Reset(p.side)
	sum := crc32.NewIEEE()
	size, err := io.CopyBuffer(io.MultiWriter(sum, p.deflate, countWriter(p.count)), src, p.buf)
	if err != nil {
		return err
	}
	if err := p.deflate.Close(); err != nil {
		return err
	}
	packed, err := p.side.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if size >= 1<<32-1 || packed >= 1<<32-1 {
		return Rejected("A file in the mod is larger than 4 GB")
	}
	h := &zip.FileHeader{Name: f.name, Method: zip.Deflate, CRC32: sum.Sum32(), CompressedSize64: uint64(packed), UncompressedSize64: uint64(size)}
	h.SetMode(0o644)
	h.SetModTime(clampTime(f.info.ModTime()))
	if !isASCII(f.name) {
		h.Flags |= 0x800 // name is UTF-8
	}
	w, err := p.zip.CreateRaw(h)
	if err != nil {
		return err
	}
	if _, err := p.side.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = io.CopyBuffer(w, p.side, p.buf)
	return err
}

type countWriter func(int64)

func (c countWriter) Write(p []byte) (int, error) {
	c(int64(len(p)))
	return len(p), nil
}

func isASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r >= 128 })
}

// clampTime keeps dates within what a ZIP can store.
func clampTime(t time.Time) time.Time {
	if t.Year() < 1980 || t.Year() > 2107 {
		return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return t.UTC()
}
