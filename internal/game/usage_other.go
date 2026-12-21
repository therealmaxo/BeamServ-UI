//go:build !linux && !windows

package game

type usage struct{}

func (u *usage) read(int) (float64, int64) { return 0, 0 }
