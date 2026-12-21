package mods

import (
	"bufio"
	"errors"
	"io"
)

// Windows compresses large ZIPs with "Deflate64". The Go library does not know it, hence this small decoder.

var errInflate = errors.New("deflate64: damaged")

type huff struct {
	count [16]int
	syms  []uint16
}

func newHuff(lens []byte) (h huff) {
	for _, l := range lens {
		h.count[l]++
	}
	h.count[0] = 0
	var at [16]int
	for i := 1; i < 16; i++ {
		at[i] = at[i-1] + h.count[i-1]
	}
	h.syms = make([]uint16, len(lens))
	for s, l := range lens {
		if l > 0 {
			h.syms[at[l]] = uint16(s)
			at[l]++
		}
	}
	return h
}

var (
	lenBase   = [...]int{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 3}
	lenExtra  = [...]uint{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 16}
	distBase  = [...]int{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577, 32769, 49153}
	distExtra = [...]uint{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14}
	codeOrder = [...]int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}
)

type inflate64 struct {
	in       *bufio.Reader
	bits     uint32
	n        uint
	win      [1 << 16]byte
	pos      int // write position in the window
	total    int64
	out      []byte // done, not yet fetched
	last     bool
	kind     int // 0 new block, 1 stored, 2 Huffman
	stored   int
	lit, dst huff
	copyN    int
	copyD    int
	err      error
}

func newInflate64(r io.Reader) io.Reader { return &inflate64{in: bufio.NewReaderSize(r, 64<<10)} }

func (z *inflate64) need(n uint) bool {
	for z.n < n {
		b, err := z.in.ReadByte()
		if err != nil {
			z.err = io.ErrUnexpectedEOF
			return false
		}
		z.bits |= uint32(b) << z.n
		z.n += 8
	}
	return true
}

func (z *inflate64) take(n uint) int {
	if !z.need(n) {
		return 0
	}
	v := z.bits & (1<<n - 1)
	z.bits >>= n
	z.n -= n
	return int(v)
}

func (z *inflate64) symbol(h *huff) int {
	code, first, index := 0, 0, 0
	for l := 1; l < 16; l++ {
		code |= z.take(1)
		if z.err != nil {
			return 0
		}
		c := h.count[l]
		if code-c < first {
			return int(h.syms[index+code-first])
		}
		index += c
		first = (first + c) << 1
		code <<= 1
	}
	z.err = errInflate
	return 0
}

func (z *inflate64) header() {
	if z.last {
		z.err = io.EOF
		return
	}
	z.last = z.take(1) == 1
	switch z.take(2) {
	case 0:
		z.bits, z.n = 0, 0 // the rest of the byte is dropped
		size, inv := z.take(16), z.take(16)
		if z.err == nil && size != ^inv&0xffff {
			z.err = errInflate
		}
		z.kind, z.stored = 1, size
	case 1:
		lens := make([]byte, 320)
		for i := range lens {
			switch {
			case i < 144:
				lens[i] = 8
			case i < 256:
				lens[i] = 9
			case i < 280:
				lens[i] = 7
			case i < 288:
				lens[i] = 8
			default:
				lens[i] = 5
			}
		}
		z.lit, z.dst, z.kind = newHuff(lens[:288]), newHuff(lens[288:]), 2
	case 2:
		nl, nd, nc := z.take(5)+257, z.take(5)+1, z.take(4)+4
		lens := make([]byte, 19)
		for _, i := range codeOrder[:nc] {
			lens[i] = byte(z.take(3))
		}
		codes := newHuff(lens)
		lens = make([]byte, nl+nd)
		for i := 0; i < len(lens) && z.err == nil; {
			s := z.symbol(&codes)
			rep, v := 1, byte(s)
			switch s {
			case 16:
				if i == 0 {
					z.err = errInflate
					return
				}
				v, rep = lens[i-1], 3+z.take(2)
			case 17:
				v, rep = 0, 3+z.take(3)
			case 18:
				v, rep = 0, 11+z.take(7)
			}
			if i+rep > len(lens) {
				z.err = errInflate
				return
			}
			for ; rep > 0; rep-- {
				lens[i] = v
				i++
			}
		}
		z.lit, z.dst, z.kind = newHuff(lens[:nl]), newHuff(lens[nl:]), 2
	default:
		z.err = errInflate
	}
}

func (z *inflate64) put(b byte) {
	z.win[z.pos] = b
	z.pos = (z.pos + 1) & 0xffff
	z.total++
	z.out = append(z.out, b)
}

func (z *inflate64) Read(p []byte) (int, error) {
	for len(z.out) == 0 && z.err == nil {
		z.fill()
	}
	if len(z.out) == 0 {
		return 0, z.err
	}
	n := copy(p, z.out)
	z.out = z.out[n:]
	return n, nil
}

func (z *inflate64) fill() {
	z.out = make([]byte, 0, 32<<10)
	for len(z.out) < 32<<10 && z.err == nil {
		switch {
		case z.copyN > 0:
			z.put(z.win[(z.pos-z.copyD)&0xffff])
			z.copyN--
		case z.kind == 0:
			z.header()
		case z.kind == 1:
			if z.stored == 0 {
				z.kind = 0
				continue
			}
			b := byte(z.take(8))
			if z.err == nil {
				z.put(b)
				z.stored--
			}
		default:
			s := z.symbol(&z.lit)
			switch {
			case z.err != nil:
			case s < 256:
				z.put(byte(s))
			case s == 256:
				z.kind = 0
			case s > 285:
				z.err = errInflate
			default:
				n := lenBase[s-257] + z.take(lenExtra[s-257])
				d := z.symbol(&z.dst)
				if z.err != nil || d > 31 {
					if z.err == nil {
						z.err = errInflate
					}
					return
				}
				dist := distBase[d] + z.take(distExtra[d])
				if int64(dist) > z.total {
					z.err = errInflate
					return
				}
				z.copyN, z.copyD = n, dist
			}
		}
	}
}
