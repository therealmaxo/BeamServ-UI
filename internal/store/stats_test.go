package store

import (
	"math"
	"testing"
)

const monday = 1_767_571_200 // 2026-01-05 00:00 UTC

func openStats(t *testing.T) *Stats {
	t.Helper()
	s, err := OpenStats(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.001 }

func TestPoints(t *testing.T) {
	s := openStats(t)
	// Two hours: in the first one 4 players and half of it off, in the second one 2 players
	for i := range int64(120) {
		m := Minute{At: monday + i*60, State: MinuteOn, Players: 4, PlayersMax: 5, CPU: 10, CPUMax: 20, Memory: 1000}
		if i >= 60 {
			m.Players, m.PlayersMax = 2, 2
		} else if i >= 30 {
			m = Minute{At: m.At, State: MinuteOff}
		}
		if err := s.SaveMinute(m); err != nil {
			t.Fatal(err)
		}
	}
	s.SaveMinute(Minute{At: monday + 120*60, State: MinuteUnknown})

	for _, step := range []int64{300, 3600} {
		points, err := s.Points(monday, monday+4*hour, step, 0)
		if err != nil || len(points) != int(2*hour/step) {
			t.Fatalf("step %d: %d points %v", step, len(points), err)
		}
		if p := points[0]; p.At != monday || !near(p.Players, 4) || p.PlayersMax != 5 || !near(p.CPU, 10) {
			t.Errorf("step %d: %+v", step, p)
		}
		if p := points[len(points)-1]; !near(p.Players, 2) || !near(p.Up, 1) {
			t.Errorf("step %d: %+v", step, p)
		}
	}
	// One step over all, begun at another midnight
	points, err := s.Points(monday-day, monday+day, day, 3600)
	if err != nil || len(points) != 1 || points[0].At != monday-3600 || !near(points[0].Up, 0.75) || !near(points[0].Players, (4*30+2*60)/90.0) {
		t.Fatalf("%+v %v", points, err)
	}
	totals, err := s.Totals(monday, monday+day)
	if err != nil || totals.PlayersMax != 5 || !near(totals.Up, 0.75) || totals.Since != monday {
		t.Fatalf("%+v %v", totals, err)
	}
	week, err := s.Week(monday, monday+day, 3600)
	if err != nil || !near(week[1][1], 2) || !near(week[1][2], 2) || week[1][0] != -1 || week[0][5] != -1 {
		t.Fatalf("%v %v", week[1], err)
	}
}

func TestVisitors(t *testing.T) {
	s := openStats(t)
	visit := func(name string, joined, seen int64) {
		t.Helper()
		if _, err := s.OpenPlayerSession(PlayerSession{Player: name, Joined: joined, Seen: seen}, seen); err != nil {
			t.Fatal(err)
		}
	}
	visit("Anna", monday-2*hour, monday+hour) // the first two hours lie before the period
	visit("Anna", monday+5*hour, monday+6*hour)
	visit("Ben", monday+hour, monday+2*hour)
	s.AddDriven(monday, "Anna", "etk800", 500)
	s.AddDriven(monday, "Anna", "etk800", 100)
	s.AddDriven(monday, "Anna", "pickup", 550)
	s.AddDriven(monday, "Ben", "pickup", 60)

	all, err := s.Visitors(monday, monday+day, 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("%+v %v", all, err)
	}
	if a := all[0]; a.Name != "Anna" || a.Seconds != 2*hour || a.Visits != 2 || a.Longest != hour || a.Last != monday+6*hour || a.Car != "etk800" {
		t.Errorf("%+v", a)
	}
	totals, err := s.Totals(monday, monday+day)
	if err != nil || totals.Seconds != 3*hour || totals.Visits != 3 || totals.Visitors != 2 || totals.New != 1 {
		t.Errorf("%+v %v", totals, err)
	}
	cars, err := s.Cars(monday, monday+day, 5)
	if err != nil || len(cars) != 2 || cars[0] != (Share{"pickup", 610, 2}) {
		t.Errorf("%+v %v", cars, err)
	}

	// Whoever is back at once goes on with the same visit
	again, err := s.OpenPlayerSession(PlayerSession{Player: "ben", Joined: monday + 2*hour + 60, Seen: monday + 2*hour + 60}, monday+2*hour-120)
	if err != nil || again.Joined != monday+hour {
		t.Errorf("%+v %v", again, err)
	}
	if err := s.Forget(monday+9*day, monday+day); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.Visitors(0, monday+10*day, 10); len(all) != 0 {
		t.Errorf("%+v", all)
	}
}
