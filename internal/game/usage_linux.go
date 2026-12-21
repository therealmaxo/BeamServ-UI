package game

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"
)

type usage struct {
	ticks float64
	at    time.Time
	cpu   float64
}

func (u *usage) read(pid int) (cpu float64, mem int64) {
	dir := "/proc/" + strconv.Itoa(pid)
	if raw, err := os.ReadFile(dir + "/stat"); err == nil {
		if i := bytes.LastIndexByte(raw, ')'); i > 0 {
			if f := strings.Fields(string(raw[i+1:])); len(f) > 12 {
				a, _ := strconv.ParseFloat(f[11], 64)
				b, _ := strconv.ParseFloat(f[12], 64)
				now := time.Now()
				if d := now.Sub(u.at).Seconds(); d > .5 {
					if !u.at.IsZero() { // 100 ticks per second, so this is already percent of one core
						u.cpu = float64(int((a+b-u.ticks)/d*10)) / 10
					}
					u.ticks, u.at = a+b, now
				}
			}
		}
	}
	if raw, err := os.ReadFile(dir + "/statm"); err == nil {
		if f := strings.Fields(string(raw)); len(f) > 1 {
			pages, _ := strconv.ParseInt(f[1], 10, 64)
			mem = pages * int64(os.Getpagesize())
		}
	}
	return u.cpu, mem
}
