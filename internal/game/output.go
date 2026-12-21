package game

import (
	"bufio"
	"io"
	"regexp"
	"strings"
	"sync"
)

const keepLines = 600

// output keeps the last lines of the console.
type output struct {
	mu    sync.Mutex
	lines []Line
	last  int64
}

// Lines returns everything after the line with the given number.
func (o *output) Lines(after int64) (lines []Line, last int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	lines = []Line{}
	for _, l := range o.lines {
		if l.Number > after {
			lines = append(lines, l)
		}
	}
	return lines, o.last
}

var ansiCode = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func (o *output) add(text string) {
	text = strings.TrimRight(ansiCode.ReplaceAllString(text, ""), " \t")
	if text == "" || strings.Contains(text, "> webbridge ") {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.last++
	o.lines = append(o.lines, Line{o.last, text})
	if len(o.lines) > keepLines {
		o.lines = append([]Line(nil), o.lines[len(o.lines)-keepLines:]...)
	}
}

func (o *output) read(from io.Reader) {
	s := bufio.NewScanner(from)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	s.Split(splitLines)
	for s.Scan() {
		o.add(s.Text())
	}
	io.Copy(io.Discard, from)
}

// splitLines also splits at a lone \r, which the BeamMP server uses.
func splitLines(data []byte, eof bool) (advance int, token []byte, err error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
