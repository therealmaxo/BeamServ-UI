package web

import (
	"encoding/json"
	"testing"

	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

func TestRank(t *testing.T) {
	state := &game.State{Content: map[string]json.RawMessage{
		"groups":  json.RawMessage(`[{"name":"owner","level":11},{"name":"admin","level":10}]`),
		"known":   json.RawMessage(`[{"name":"Boss","group":"owner"},{"name":"Old","level":50},{"name":"New"}]`),
		"players": json.RawMessage(`{}`),
	}}
	for player, want := range map[string]float64{"Boss": 11, "boss": 11, "Old": 50, "New": 0, "Stranger": 0} {
		if got := rankOf(state, player); got != want {
			t.Errorf("%s: got %v, want %v", player, got, want)
		}
	}
}

func TestTarget(t *testing.T) {
	for _, c := range []struct {
		function string
		args     []any
		want     string
	}{
		{"CEIBan", []any{"Boss", "x"}, "Boss"},
		{"CEIWhitelist", []any{"remove", "Boss"}, "Boss"},
		{"CEIWhitelist", []any{"add", "Boss"}, ""},
		{"CEIWhitelist", []any{"enable"}, ""},
		{"say", []any{"x"}, ""},
	} {
		if got := target(c.function, c.args); got != c.want {
			t.Errorf("%s %v: got %q, want %q", c.function, c.args, got, c.want)
		}
	}
}

func TestCommandChecks(t *testing.T) {
	for _, c := range []struct {
		function string
		args     []any
		ok       bool
	}{
		{"CEIKick", []any{"Max", "bye"}, true}, {"CEIKick", []any{"a;b", "x"}, false}, {"CEIKick", []any{"../x", "x"}, false}, {"CEIKick", nil, false},
		{"CEISetEnv", []any{"ToD", .5}, true}, {"CEISetEnv", []any{"ToD", 7.}, false}, {"CEISetEnv", []any{"evil", 1.}, false}, {"CEISetEnv", nil, false},
		{"CEISetEnv", []any{"allSun", "default"}, true}, {"CEISetEnv", []any{"ToD", "default"}, true}, {"CEISetEnv", []any{"evil", "default"}, false},
		{"setcfg", []any{"AuthKey", "x"}, false}, {"setcfg", []any{"Map", "/levels/../../x/info.json"}, false}, {"setcfg", []any{"Map", "/levels/utah/info.json"}, true},
		{"CEISetPerm", []any{"Max", 5000.}, false}, {"CEISetGroup", []any{"Max", `owner"]`}, false}, {"CEISetGroup", []any{"Max", "group:mod"}, true}, {"say", []any{""}, false},
		{"CEISetGroupPerms", []any{"mod", "level", 5.}, true}, {"CEISetGroupPerms", []any{"mod", "evil", 5.}, false}, {"CEISetGroupPerms", nil, false},
		{"CEISetRestrictions", []any{"timeout", 5., "reset"}, true}, {"CEISetRestrictions", []any{"all", "default", "reset"}, true}, {"CEISetRestrictions", []any{"x", true, "evil"}, false},
		{"CEIWhitelist", []any{"enable"}, true}, {"CEIWhitelist", []any{"remove"}, false}, {"CEINametagSetting", []any{true}, true}, {"CEINametagSetting", []any{5.}, true},
	} {
		if _, err := commands[c.function].check(c.args); (err == nil) != c.ok {
			t.Errorf("%s %v: %v", c.function, c.args, err)
		}
	}
}
