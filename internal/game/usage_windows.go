package game

import (
	"syscall"
	"time"
	"unsafe"
)

type usage struct {
	busy int64
	at   time.Time
	cpu  float64
}

var memInfo = syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

type counters struct {
	size, faults                                      uint32
	peak, working, _, _, _, _, pagefile, peakPagefile uintptr
}

func (u *usage) read(pid int) (cpu float64, mem int64) {
	h, err := syscall.OpenProcess(0x0400|0x0010, false, uint32(pid))
	if err != nil {
		return 0, 0
	}
	defer syscall.CloseHandle(h)
	var created, exited, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil {
		ticks := func(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 + int64(f.LowDateTime) }
		busy, now := ticks(kernel)+ticks(user), time.Now()
		if d := now.Sub(u.at).Seconds(); d > .5 {
			if !u.at.IsZero() {
				u.cpu = float64(int(float64(busy-u.busy)/1e5/d*10)) / 10
			}
			u.busy, u.at = busy, now
		}
	}
	var c counters
	c.size = uint32(unsafe.Sizeof(c))
	if ok, _, _ := memInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.size)); ok != 0 {
		mem = int64(c.working)
	}
	return u.cpu, mem
}
