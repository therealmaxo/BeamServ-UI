package mods

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

type Tick func(phase string, p float64)

type unpacker struct {
	work  string
	limit int64
	tick  Tick
	next  int
}

func kindOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 8)
	n, _ := io.ReadFull(f, head)
	switch s := string(head[:n]); {
	case strings.HasPrefix(s, "PK\x03\x04"), strings.HasPrefix(s, "PK\x05\x06"):
		return "zip", nil
	case strings.HasPrefix(s, "7z\xbc\xaf\x27\x1c"):
		return "7z", nil
	case strings.HasPrefix(s, "Rar!\x1a\x07"):
		return "rar", nil
	}
	return "", Rejected("Not a valid archive")
}

// put writes one file from the archive. Links and devices never reach the disk.
func (a *unpacker) put(dest, name string, r io.Reader, seen func(int64) error) error {
	p := parts(name)
	if len(p) == 0 || junk[strings.ToLower(p[0])] {
		return nil
	}
	rel := filepath.Join(p...)
	if !filepath.IsLocal(rel) {
		return Rejected("Unsafe file path in the archive")
	}
	target := filepath.Join(dest, rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 256<<10)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			if err := seen(int64(n)); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return out.Close()
		}
		if err != nil {
			return readError{err}
		}
	}
}

// readError separates damaged archives from disk errors.
type readError struct{ error }

func (r readError) Unwrap() error { return r.error }

func verdict(err error) error {
	var rej Rejected
	var pe *fs.PathError
	var enc *sevenzip.ReadError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rej):
		return rej
	case errors.As(err, &enc) && enc.Encrypted, errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted), errors.Is(err, rardecode.ErrBadPassword):
		return Rejected("Password protected")
	case errors.As(err, &pe) && !errors.As(err, new(readError)):
		return err
	}
	return damaged
}

func (a *unpacker) extract(file, kind, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	st, err := os.Stat(file)
	if err != nil {
		return err
	}
	g := &guard{limit: a.limit, packed: st.Size()}
	switch kind {
	case "zip":
		return a.extractZip(file, dest, g)
	case "7z":
		return a.extract7z(file, dest, g)
	default:
		return a.extractRar(file, dest, g)
	}
}

// counter reports progress against total and lets the guard check every step.
func (a *unpacker) counter(g *guard, total int64) func(int64) error {
	var done int64
	return func(n int64) error {
		done += n
		a.tick("unpacking", min(1, float64(done)/float64(max(total, 1))))
		return g.add(n)
	}
}

func (a *unpacker) extractZip(file, dest string, g *guard) error {
	z, err := a.readZip(file)
	if err != nil {
		return err
	}
	defer z.Close()
	var total int64
	for _, f := range z.File {
		total += int64(f.UncompressedSize64)
	}
	count := a.counter(g, total)
	for _, f := range z.File {
		name := zipName(f)
		if isDir(name) || f.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		r, err := openZip(f)
		if err != nil {
			return verdict(readError{err})
		}
		err = a.put(dest, name, r, count)
		r.Close()
		if err != nil {
			return verdict(err)
		}
	}
	return nil
}

func (a *unpacker) extract7z(file, dest string, g *guard) error {
	z, err := sevenzip.OpenReader(file)
	if err != nil {
		return verdict(readError{err})
	}
	defer z.Close()
	var total int64
	plan := *g
	for _, f := range z.File {
		total += int64(f.UncompressedSize)
		if err := plan.entry(f.Name, int64(f.UncompressedSize)); err != nil {
			return err
		}
	}
	count := a.counter(g, total)
	for _, f := range z.File {
		if !f.Mode().IsRegular() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return verdict(readError{err})
		}
		err = a.put(dest, f.Name, r, count)
		r.Close()
		if err != nil {
			return verdict(err)
		}
	}
	return nil
}

func (a *unpacker) extractRar(file, dest string, g *guard) error {
	z, err := rardecode.OpenReader(file, rardecode.MaxDictionarySize(256<<20))
	if err != nil {
		return verdict(readError{err})
	}
	defer z.Close()
	count := a.counter(g, 2*g.packed) // RAR does not tell the size in advance
	for {
		h, err := z.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return verdict(readError{err})
		}
		if h.Encrypted || h.HeaderEncrypted {
			return Rejected("Password protected")
		}
		if err := g.entry(h.Name, 0); err != nil {
			return err
		}
		if h.IsDir || !h.Mode().IsRegular() {
			continue
		}
		if err := a.put(dest, h.Name, z, count); err != nil {
			return verdict(err)
		}
	}
	if g.count == 0 {
		return damaged
	}
	return nil
}
