package servers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

const (
	whileWatched = 2500 * time.Millisecond
	whileBusy    = 600 * time.Millisecond // jobs show their progress
	whileAlone   = 30 * time.Second       // nobody has the website open
	downAfter    = time.Minute            // a restart is not worth a notification
)

// Poke makes the next look happen right away.
func (s *Server) Poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// watch looks at the server, shows the website what is new and notices what is worth a notification.
func (s *Server) watch(ctx context.Context) {
	var observer observer
	recorder := newRecorder(s.Past, s.limits.StatsDays)
	defer recorder.close()
	var lastLook, nextCrowning time.Time
	for ctx.Err() == nil {
		watched, busy := s.Feed.watched(), false
		if watched {
			busy = s.showLibrary()
		}
		if !busy || time.Since(lastLook) >= whileWatched {
			lastLook = time.Now()
			power, state := s.look()
			recorder.see(lastLook, power, state, s.answered)
			recorder.countStorage(lastLook, s.Mods.Count)
			s.Feed.publish(map[string]any{"power": power})
			s.Feed.publish(gameParts(state))
			observer.notice(s, power.Status, state)
			if state != nil && time.Now().After(nextCrowning) {
				nextCrowning = time.Now().Add(time.Minute)
				s.crownOwner()
			}
		}
		wait := whileAlone
		if busy {
			wait = whileBusy
		} else if watched {
			wait = whileWatched
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		case <-s.wake:
			lastLook = time.Time{}
		}
	}
}

func (s *Server) look() (game.Power, *game.State) {
	asked := time.Now()
	power, err := s.Game.Power()
	s.answered = time.Since(asked)
	if err != nil {
		power = game.Power{Status: game.Unknown, Error: err.Error()}
	}
	var state *game.State
	if power.Status == game.Running {
		state = game.ReadState(s.Game)
	}
	s.power.Store(&power)
	s.state.Store(state)
	if state != nil {
		s.setName(state.Info().Name)
	}
	return power, state
}

func gameParts(state *game.State) map[string]any {
	if state == nil {
		return map[string]any{"game": nil, "clock": nil}
	}
	content := maps.Clone(state.Content)
	delete(content, "acks")
	return map[string]any{"game": content, "clock": map[string]float64{"uptime": state.Uptime, "game": state.Clock, "at": state.Time}}
}

// showLibrary publishes everything about mods. It returns whether a job is running.
func (s *Server) showLibrary() (busy bool) {
	jobs, err1 := s.DB.VisibleJobs()
	waiting, err2 := s.DB.WaitingFiles()
	sources, err3 := s.sources()
	if err := errors.Join(err1, err2, err3); err != nil {
		slog.Error("reading the library", "error", err)
		return false
	}
	for _, j := range jobs {
		busy = busy || !j.Ended() && j.State != store.StateWaiting
	}
	parts := map[string]any{"jobs": jobs, "sources": sources, "waiting": waitingView{s.limits.SourceAge, waiting}, "library": s.Mods.Health()}
	if mods, ok := s.Mods.Mods(); ok { // otherwise the folder is gone for a moment, so the last state stays
		parts["mods"] = mods
	}
	s.Feed.publish(parts)
	return busy
}

// crownOwner makes the player who was named during setup an owner in the game, once.
func (s *Server) crownOwner() {
	player := ""
	s.DB.Get(settingGameOwner, &player)
	if player == "" {
		return
	}
	if err := s.Call("CEISetGroup", []any{player, "group:owner"}, "BeamServ-UI", 1000); err != nil {
		return
	}
	if err := s.DB.Set(settingGameOwner, ""); err != nil {
		slog.Error("remembering the owner in the game", "error", err)
	}
	s.Audit("BeamServ-UI", "Group", player+" · group:owner", true)
}

// observer compares each look with the one before.
type observer struct {
	offSince time.Time
	downTold bool
	wasOn    bool
	players  map[string]bool // nil before the first look
}

func (o *observer) notice(s *Server, status string, state *game.State) {
	switch status {
	case game.Running:
		if o.downTold {
			s.Notify(notify.ServerUp, "The server is running again")
		}
		o.wasOn, o.downTold, o.offSince = true, false, time.Time{}
	case game.Offline:
		if o.offSince.IsZero() {
			o.offSince = time.Now()
		}
		if o.wasOn && !o.downTold && time.Since(o.offSince) >= downAfter {
			o.downTold = true
			s.Notify(notify.ServerDown, "The server is off")
		}
	}
	if status != game.Running || state == nil {
		if o.players != nil {
			o.players = map[string]bool{}
		}
		return
	}
	now := map[string]bool{}
	for _, p := range state.Players() {
		now[p.Name] = true
		if o.players != nil && !o.players[p.Name] {
			s.Notify(notify.PlayerJoined, fmt.Sprintf("%s joins", p.Name))
		}
	}
	o.players = now
}
