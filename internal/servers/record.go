package servers

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// recorder turns the looks at a server into its history, see store.Stats.
type recorder struct {
	stats *store.Stats
	keep  time.Duration // 0: nothing gets recorded

	last       time.Time // of the last look into the game
	minute     store.Minute
	looks, ons int
	visits     map[string]*store.PlayerSession
	lastState  string // of the server, empty before the first look
	lastMap    string
	lastSlots  int
	lastSky    string
	lastMods   int // -1 before the first count
	record     int
	nextCount  time.Time // when to look at the mod folder again
	failed     bool
}

const (
	// A break between two looks that is longer than this says nothing about the time in between.
	longestBreak = 90 * time.Second
	// Whoever is back within this time never really left. It also covers a restart of BeamServ-UI.
	shortAbsence = 3 * time.Minute
)

func newRecorder(stats *store.Stats, days int64) *recorder {
	r := &recorder{stats: stats, keep: time.Duration(days) * 24 * time.Hour, visits: map[string]*store.PlayerSession{}, lastMods: -1}
	r.record, _ = stats.Record()
	return r
}

type seenPlayer struct {
	Name     string  `json:"name"`
	Stage    string  `json:"stage"`
	Guest    bool    `json:"guest"`
	Joined   float64 `json:"joined"` // on the clock of the server
	Vehicles json.RawMessage
}

// joinedAt is when the player joined, also if that was before BeamServ-UI looked for the first time.
func (p seenPlayer) joinedAt(now int64, state *game.State) int64 {
	ago := state.Clock - p.Joined
	if p.Joined <= 0 || ago < 0 || ago > state.Uptime+60 {
		return now
	}
	return now - int64(ago)
}

func (p seenPlayer) cars() (names []string) {
	for _, car := range game.LuaList[struct{ Name string }](p.Vehicles) {
		names = append(names, car.Name)
	}
	return names
}

// see takes in one look. took is how long the server needed to answer.
func (r *recorder) see(now time.Time, power game.Power, state *game.State, took time.Duration) {
	if r.keep <= 0 {
		return
	}
	if err := r.take(now, power, state, took); err != nil {
		if !r.failed { // once is enough, it would come back every few seconds
			slog.Error("recording the statistics", "error", err)
		}
		r.failed = true
		return
	}
	r.failed = false
}

func (r *recorder) take(now time.Time, power game.Power, state *game.State, took time.Duration) error {
	at := now.Unix()
	if start := at - at%60; start != r.minute.At {
		if err := r.finishMinute(); err != nil {
			return err
		}
		r.minute = store.Minute{At: start}
	}

	players := game.LuaList[seenPlayer](nil)
	if state != nil {
		players = game.LuaList[seenPlayer](state.Content["players"])
	}
	r.count(power, state, players, took)
	if err := r.noticeEvents(at, power, state); err != nil {
		return err
	}
	if state == nil {
		return nil
	}
	passed := now.Sub(r.last)
	if passed > longestBreak || passed < 0 {
		passed = 0
	}
	r.last = now
	return r.follow(at, int64(passed.Seconds()+0.5), players, state)
}

// count adds a look to the minute that runs.
func (r *recorder) count(power game.Power, state *game.State, players []seenPlayer, took time.Duration) {
	m := &r.minute
	r.looks++
	switch power.Status {
	case game.Unknown:
		return
	case game.Running:
		m.State = store.MinuteOn
	default:
		m.State = max(m.State, store.MinuteOff)
		return
	}
	r.ons++
	average := func(mean *float64, value float64) { *mean += (value - *mean) / float64(r.ons) }
	loading, cars := 0, 0
	for _, p := range players {
		if p.Stage != "connected" {
			loading++
		}
		cars += len(p.cars())
	}
	average(&m.Players, float64(len(players)))
	average(&m.Loading, float64(loading))
	average(&m.Cars, float64(cars))
	average(&m.CPU, power.CPU)
	m.PlayersMax = max(m.PlayersMax, len(players))
	m.CPUMax = max(m.CPUMax, power.CPU)
	m.Memory += (power.Memory - m.Memory) / int64(r.ons)
	m.Answer += (took.Milliseconds() - m.Answer) / int64(r.ons)
	m.Uptime = power.Uptime
	if state != nil {
		m.Slots = state.Info().MaxPlayers
	}
}

func (r *recorder) finishMinute() error {
	if r.looks == 0 {
		return nil
	}
	r.looks, r.ons = 0, 0
	if err := r.stats.SaveMinute(r.minute); err != nil {
		return err
	}
	for _, visit := range r.visits {
		if err := r.stats.SavePlayerSession(*visit); err != nil {
			return err
		}
	}
	if r.minute.PlayersMax > r.record {
		if r.record > 0 {
			if err := r.stats.AddEvent(r.minute.At, store.EventRecord, strconv.Itoa(r.minute.PlayersMax)); err != nil {
				return err
			}
		}
		r.record = r.minute.PlayersMax
	}
	return nil
}

// noticeEvents writes down what is different from the look before.
func (r *recorder) noticeEvents(at int64, power game.Power, state *game.State) error {
	var events [][2]string
	if s := power.Status; s == game.Running || s == game.Offline {
		if r.lastState != "" && s != r.lastState {
			kind := map[string]string{game.Running: store.EventStart, game.Offline: store.EventStop}[s]
			events = append(events, [2]string{kind, ""})
		}
		r.lastState = s
	}
	if state != nil {
		info := state.Info()
		if r.lastMap != "" && info.Map != "" && info.Map != r.lastMap {
			events = append(events, [2]string{store.EventMap, mapID(info.Map)})
		}
		if r.lastSlots != 0 && info.MaxPlayers != r.lastSlots {
			events = append(events, [2]string{store.EventSlots, strconv.Itoa(info.MaxPlayers)})
		}
		r.lastMap, r.lastSlots = info.Map, info.MaxPlayers
		sky := skyOf(state)
		if r.lastSky != "" && sky != r.lastSky {
			events = append(events, [2]string{store.EventSky, sky})
		}
		r.lastSky = sky
	}
	for _, e := range events {
		if err := r.stats.AddEvent(at, e[0], e[1]); err != nil {
			return err
		}
	}
	return nil
}

// skyOf describes weather and physics in short. The time of day is left out, as it changes all the time.
func skyOf(state *game.State) string {
	var env map[string]any
	json.Unmarshal(state.Content["env"], &env)
	var parts []string
	for _, key := range []string{"precipType", "rainDrops", "fogDensity", "cloudCover", "windMag", "gravityRate", "simSpeed"} {
		if value, ok := env[key]; ok {
			parts = append(parts, fmt.Sprintf("%s=%v", key, value))
		}
	}
	return strings.Join(parts, " ")
}

// mapID turns /levels/utah/info.json into utah.
func mapID(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) < 3 {
		return file
	}
	return parts[2]
}

// follow keeps the visits of the players up to date and adds the seconds since the last look.
func (r *recorder) follow(at, passed int64, players []seenPlayer, state *game.State) error {
	name := mapID(state.Info().Map)
	here := map[string]bool{}
	for _, p := range players {
		if p.Name == "" {
			continue
		}
		here[p.Name] = true
		visit := r.visits[p.Name]
		if visit == nil {
			joined := p.joinedAt(at, state)
			begun, err := r.stats.OpenPlayerSession(store.PlayerSession{Player: p.Name, Joined: joined, Seen: at, Map: name, Guest: p.Guest},
				min(joined, at-int64(shortAbsence.Seconds())))
			if err != nil {
				return err
			}
			visit = &begun
			r.visits[p.Name] = visit
		}
		cars := p.cars()
		visit.Seen, visit.Cars = at, max(visit.Cars, len(cars))
		if visit.Ready == 0 && p.Stage == "connected" {
			visit.Ready = max(1, at-visit.Joined)
		}
		slices.Sort(cars)
		for _, car := range slices.Compact(cars) { // two of the same kind count once
			if passed == 0 {
				break
			}
			if err := r.stats.AddDriven(at, p.Name, car, passed); err != nil {
				return err
			}
		}
	}
	for player, visit := range r.visits {
		if here[player] {
			continue
		}
		if err := r.stats.SavePlayerSession(*visit); err != nil {
			return err
		}
		delete(r.visits, player)
	}
	if passed == 0 || name == "" {
		return nil
	}
	return r.stats.AddMap(at, name, passed, passed*int64(len(here)))
}

// countStorage writes down once an hour how many mods there are and how much room is left.
func (r *recorder) countStorage(now time.Time, count func() (mods int, size, free int64, ok bool)) {
	if r.keep <= 0 || now.Before(r.nextCount) {
		return
	}
	mods, size, free, ok := count()
	if !ok {
		return // the folder is gone for a moment
	}
	r.nextCount = now.Add(10 * time.Minute)
	err := r.stats.SaveStorage(now.Unix(), mods, size, free)
	if r.lastMods >= 0 && mods != r.lastMods && err == nil {
		err = r.stats.AddEvent(now.Unix(), store.EventMods, fmt.Sprintf("%+d", mods-r.lastMods))
	}
	r.lastMods = mods
	if err == nil {
		err = r.stats.Forget(now.Unix(), now.Add(-r.keep).Unix())
	}
	if err != nil {
		slog.Error("recording the statistics", "error", err)
	}
}

// close saves what is still open.
func (r *recorder) close() {
	if r.keep <= 0 {
		return
	}
	if err := r.finishMinute(); err != nil {
		slog.Error("recording the statistics", "error", err)
	}
}
