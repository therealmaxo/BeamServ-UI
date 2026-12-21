package web

import (
	"context"
	"errors"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
)

func (s *Site) command(r *request) (any, error) {
	var input struct {
		Name string
		Args []any
	}
	if err := r.read(&input); err != nil {
		return nil, err
	}
	c, known := commands[input.Name]
	if !known {
		return nil, invalid("Unknown command")
	}
	if !r.user.Can(r.server.ID, c.right) {
		return nil, errForbidden
	}
	args, err := c.check(input.Args)
	if err != nil {
		return nil, err
	}
	player := target(input.Name, args)
	if player != "" && !r.user.Owner {
		if err := r.outranks(player); err != nil {
			r.server.Audit(r.user.Name, c.label, player, false)
			return nil, err
		}
	}
	err = r.server.Call(input.Name, args, r.user.Name, r.user.Level())
	if input.Name != "CEISetEnv" || err != nil { // sliders send many of these
		r.server.Audit(r.user.Name, c.label, describe(args), err == nil)
	}
	var refused game.Refused
	switch {
	case errors.As(err, &refused):
		return nil, refusal{409, readable(refused.Error())}
	case err != nil:
		return nil, refusal{502, err.Error()}
	}
	if player != "" {
		r.server.Notify(notify.Moderation, c.label+": "+player+" · "+r.user.Name)
	}
	return nil, nil
}

// outranks returns an error if the player has a higher rank than the user.
func (r *request) outranks(player string) error {
	state := game.ReadState(r.server.Game)
	if state == nil {
		return refusal{502, game.ErrNoAnswer.Error()}
	}
	if rankOf(state, player) > float64(r.user.Level()) {
		return refusal{409, tooHigh}
	}
	return nil
}

var powerSignals = map[string]struct{ right, label string }{
	game.Start:   {auth.Start, "Server started"},
	game.Stop:    {auth.Stop, "Server stopped"},
	game.Restart: {auth.Restart, "Server restarted"},
}

func (s *Site) power(r *request) (any, error) {
	var input struct{ Signal string }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	signal, known := powerSignals[input.Signal]
	if !known {
		return nil, invalid("Unknown command")
	}
	if !r.user.Can(r.server.ID, signal.right) {
		return nil, errForbidden
	}
	if err := r.server.Game.Signal(input.Signal); err != nil {
		return nil, refusal{502, err.Error()}
	}
	r.server.Audit(r.user.Name, signal.label, "", true)
	r.server.Poke()
	return nil, nil
}

// ---------------------------------------------------------------- Console

func (s *Site) readConsole(r *request) (any, error) {
	console, ok := r.server.Game.(game.Console)
	if !ok {
		return nil, errNotFound
	}
	lines, last := console.Lines(r.number("after", 0))
	return map[string]any{"lines": lines, "last": last}, nil
}

func (s *Site) writeConsole(r *request) (any, error) {
	if _, ok := r.server.Game.(game.Console); !ok {
		return nil, errNotFound
	}
	var input struct{ Line string }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	line, err := someText(input.Line)
	if err != nil {
		return nil, err
	}
	if err := r.server.Game.Command(line.(string)); err != nil {
		return nil, refusal{502, err.Error()}
	}
	r.server.Audit(r.user.Name, "Console", line.(string), true)
	return nil, nil
}

// ---------------------------------------------------------------- The BeamMP server itself

// showProgram compares the installed BeamMP server with the newest one.
func (s *Site) showProgram(r *request) (any, error) {
	if r.server.Kind != config.Local {
		return nil, errNotFound
	}
	installed, err := game.InstalledVersion(r.Context(), r.server.Dir)
	if err != nil {
		return nil, refusal{502, err.Error()}
	}
	latest, err := game.LatestVersion(r.Context())
	if err != nil {
		return nil, refusal{502, err.Error()}
	}
	return map[string]string{"installed": installed, "latest": latest}, nil
}

func (s *Site) updateProgram(r *request) (any, error) {
	if r.server.Kind != config.Local {
		return nil, errNotFound
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	if err := s.updates.UpdateGameServer(ctx, r.server); err != nil {
		return nil, refusal{502, err.Error()}
	}
	return nil, nil
}
