package main

import "testing"

func TestNextZoom(t *testing.T) {
	for _, c := range []struct {
		now  float64
		how  string
		want float64
	}{
		{1, "in", 1.1}, {1, "out", 0.9}, {1.1, "reset", 1}, {2, "in", 2}, {0.67, "out", 0.67},
		{1.05, "in", 1.1}, {1.05, "out", 1}, {1, "1.25", 1.25}, {1, "9", 2}, {1, "0.1", 0.67},
		{1.25, "NaN", 1.25}, {1.25, "nonsense", 1.25}, {1, "", 1},
	} {
		if got := nextZoom(c.now, c.how); got != c.want {
			t.Errorf("%v %q: %v, not %v", c.now, c.how, got, c.want)
		}
	}
	folder := t.TempDir()
	if loadZoom(folder) != 1 {
		t.Fatal("not 1 at first")
	}
	saveZoom(folder, 1.25)
	if loadZoom(folder) != 1.25 {
		t.Fatal(loadZoom(folder))
	}
}
