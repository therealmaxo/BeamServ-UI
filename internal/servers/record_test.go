package servers

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func stateWith(level, players string) *game.State {
	return &game.State{Uptime: 5000, Clock: 1000, Content: map[string]json.RawMessage{
		"server":  json.RawMessage(`{"name":"x","map":"/levels/` + level + `/info.json","maxPlayers":8}`),
		"players": json.RawMessage(players),
		"env":     json.RawMessage(`{"rainDrops":0}`),
	}}
}

func TestRecorder(t *testing.T) {
	stats, err := store.OpenStats(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer stats.Close()
	r := newRecorder(stats, 400)
	begin := time.Unix(1_767_571_200, 0)
	on := game.Power{Status: game.Running, CPU: 30, Memory: 500}
	const anna = `[{"name":"Anna","stage":"connected","joined":400,"vehicles":[{"id":0,"name":"etk800"},{"id":1,"name":"etk800"}]}]`
	look := func(second int, power game.Power, state *game.State) {
		t.Helper()
		r.see(begin.Add(time.Duration(second)*time.Second), power, state, 20*time.Millisecond)
		if r.failed {
			t.Fatal("recording failed")
		}
	}
	for s := 0; s <= 600; s += 30 {
		look(s, on, stateWith("utah", anna))
	}
	look(630, on, nil) // the state was out of date for a moment, nobody left
	look(660, on, stateWith("italy", anna))
	look(690, on, stateWith("italy", `{}`))
	look(720, game.Power{Status: game.Offline}, nil)
	look(5000, on, stateWith("italy", `{}`)) // long after: the time in between is unknown
	r.close()

	from, to := begin.Unix()-2000, begin.Unix()+9000
	visitors, err := stats.Visitors(from, to, 5)
	// Joined 600 s before the first look and left after 660 s
	if err != nil || len(visitors) != 1 || visitors[0].Seconds != 1260 || visitors[0].Visits != 1 || visitors[0].Car != "etk800" {
		t.Fatalf("%+v %v", visitors, err)
	}
	cars, _ := stats.Cars(from, to, 5)
	if len(cars) != 1 || cars[0].Seconds != 660 {
		t.Errorf("%+v", cars)
	}
	maps, _ := stats.Maps(from, to, 5)
	if len(maps) != 2 || maps[0].Name != "utah" || maps[0].Seconds != 600 || maps[1].Seconds != 60 {
		t.Errorf("%+v", maps)
	}
	events, _ := stats.Events(from, to, 9)
	kinds := ""
	for _, e := range events {
		kinds += e.Kind + e.Detail + " "
	}
	if kinds != "start stop mapitaly " {
		t.Error(kinds)
	}
	points, _ := stats.Points(from, to, 300, 0)
	if len(points) != 4 || points[0].Players != 1 || points[0].Cars != 2 || points[0].Answer != 20 {
		t.Errorf("%+v", points)
	}
}

func TestRecorderOff(t *testing.T) {
	stats, err := store.OpenStats(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer stats.Close()
	r := newRecorder(stats, 0)
	r.see(time.Now(), game.Power{Status: game.Running}, nil, 0)
	r.close()
	if totals, _ := stats.Totals(0, time.Now().Unix()+99); totals.Since != 0 {
		t.Fatal("must not record anything")
	}
}
