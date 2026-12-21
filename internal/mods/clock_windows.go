package mods

// fileClock converts to what BeamMP writes. The C++ library counts in 100 ns since the year 1601 on Windows.
func fileClock(unixNano int64) int64 { return unixNano/100 + 116_444_736_000_000_000 }
