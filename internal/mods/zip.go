package mods

import (
	"archive/zip"
	"compress/bzip2"
	"encoding/binary"
	"errors"
	"hash"
	"hash/crc32"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz/lzma"
	"golang.org/x/text/encoding/charmap"
)

const damaged = Rejected("The archive is damaged")

func zipName(f *zip.File) string {
	if f.NonUTF8 || !utf8.ValidString(f.Name) {
		if s, err := charmap.CodePage437.NewDecoder().String(f.Name); err == nil {
			return s
		}
	}
	return f.Name
}

func (a *unpacker) readZip(path string) (*zip.ReadCloser, error) {
	z, err := zip.OpenReader(path)
	if errors.Is(err, zip.ErrInsecurePath) {
		z.Close()
		return nil, Rejected("Unsafe file path in the archive")
	}
	if err != nil {
		return nil, damaged
	}
	g := guard{limit: a.limit}
	for _, f := range z.File {
		g.packed += int64(f.CompressedSize64)
	}
	for _, f := range z.File {
		if f.Flags&1 != 0 {
			z.Close()
			return nil, Rejected("Password protected")
		}
		if f.UncompressedSize64 > 1<<50 {
			z.Close()
			return nil, damaged
		}
		if err := g.entry(zipName(f), int64(f.UncompressedSize64)); err != nil {
			z.Close()
			return nil, err
		}
	}
	return z, nil
}

type checked struct {
	r    io.Reader
	sum  hash.Hash32
	want uint32
	left int64
}

func (c *checked) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.sum.Write(p[:n])
	c.left -= int64(n)
	if c.left < 0 || err == io.EOF && (c.left != 0 || c.sum.Sum32() != c.want) {
		return n, zip.ErrChecksum
	}
	return n, err
}

// openZip supports more compression methods than the standard library.
func openZip(f *zip.File) (io.ReadCloser, error) {
	if f.Method == zip.Store || f.Method == zip.Deflate {
		return f.Open()
	}
	raw, err := f.OpenRaw()
	if err != nil {
		return nil, err
	}
	var r io.Reader
	switch f.Method {
	case 9:
		r = newInflate64(raw)
	case 12:
		r = bzip2.NewReader(raw)
	case 14:
		head := make([]byte, 9)
		if _, err := io.ReadFull(raw, head); err != nil || binary.LittleEndian.Uint16(head[2:]) != 5 {
			return nil, zip.ErrFormat
		}
		size := binary.LittleEndian.AppendUint64(nil, f.UncompressedSize64)
		if r, err = lzma.NewReader(io.MultiReader(strings.NewReader(string(head[4:])+string(size)), raw)); err != nil {
			return nil, err
		}
	case 93:
		d, err := zstd.NewReader(raw, zstd.WithDecoderMaxMemory(256<<20), zstd.WithDecoderConcurrency(1))
		if err != nil {
			return nil, err
		}
		return struct {
			io.Reader
			io.Closer
		}{&checked{d, crc32.NewIEEE(), f.CRC32, int64(f.UncompressedSize64)}, d.IOReadCloser()}, nil
	default:
		return nil, Rejected("Unknown compression method in the ZIP")
	}
	return io.NopCloser(&checked{r, crc32.NewIEEE(), f.CRC32, int64(f.UncompressedSize64)}), nil
}

func (a *unpacker) verify(z *zip.ReadCloser) error {
	var total, done int64 = 1, 0
	for _, f := range z.File {
		total += int64(f.UncompressedSize64)
	}
	buf := make([]byte, 256<<10)
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return damaged
		}
		for {
			n, err := r.Read(buf)
			done += int64(n)
			a.tick("checking", float64(done)/float64(total))
			if err == io.EOF {
				break
			}
			if err != nil {
				r.Close()
				return damaged
			}
		}
		r.Close()
	}
	return nil
}
