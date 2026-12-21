//go:build !windows

package mods

// fileClock converts to what BeamMP writes. The C++ library counts in nanoseconds since the year 2174 on Linux.
func fileClock(unixNano int64) int64 { return unixNano - 6_437_664_000*1_000_000_000 }
