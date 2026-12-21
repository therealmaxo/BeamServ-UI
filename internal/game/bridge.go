package game

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/therealmaxo/BeamServ-UI/bridge"
)

// The extension WebBridge.lua runs inside the game server. It writes the state to a file
// and takes commands from the console.

const (
	stateFile = "WebBridge/state.json"
	stateAge  = 45   // seconds after which the state is out of date
	maxLine   = 3800 // the server console cuts off longer lines
)

// State is what is going on in the game.
type State struct {
	Time    float64                    `json:"ts"`
	Uptime  float64                    `json:"up"`
	Clock   float64                    `json:"age"` // server clock that join times refer to
	Content map[string]json.RawMessage `json:"state"`
}

type Player struct {
	Name  string `json:"name"`
	Stage string `json:"stage"`
}

// Loading tells whether the player is fetching mods right now.
func (p Player) Loading() bool {
	return p.Stage == "downloading" || p.Stage == "loading" || p.Stage == "0"
}

// Info is what the server tells about itself.
type Info struct {
	Name       string `json:"name"`
	Map        string `json:"map"`
	MaxPlayers int    `json:"maxPlayers"`
}

// LuaList reads a Lua list. Lua writes an empty one as {}.
func LuaList[T any](raw json.RawMessage) []T {
	var out []T
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		json.Unmarshal(raw, &out)
	}
	return out
}

func (s *State) Players() []Player {
	if s == nil {
		return nil
	}
	return LuaList[Player](s.Content["players"])
}

func (s *State) Info() (i Info) {
	if s != nil {
		json.Unmarshal(s.Content["server"], &i)
	}
	return i
}

// ReadState returns nil if the server is off or the state is out of date.
func ReadState(s Server) *State {
	raw, err := s.ReadFile(stateFile)
	if err != nil {
		return nil
	}
	var st State
	if json.Unmarshal(raw, &st) != nil || math.Abs(float64(time.Now().Unix())-st.Time) >= stateAge {
		return nil
	}
	return &st
}

// Refused is the answer of the game server if it did not carry out a command.
type Refused string

func (r Refused) Error() string { return string(r) }

var ErrNoAnswer = errors.New("The server does not answer")

type command struct {
	ID       string `json:"i"`
	Function string `json:"f"`
	Args     []any  `json:"d"`
	User     string `json:"u"`
	Level    int    `json:"l"`
}

type answer struct {
	ID      string `json:"i"`
	OK      bool   `json:"ok"`
	Message string `json:"msg"`
}

// Call runs a function of the bridge and waits for its answer. It returns the state afterwards.
func Call(s Server, function string, args []any, user string, level int) (*State, error) {
	id := make([]byte, 5)
	rand.Read(id)
	c := command{hex.EncodeToString(id), function, args, user, level}
	var line bytes.Buffer
	encoder := json.NewEncoder(&line)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(c); err != nil {
		return nil, err
	}
	// as hex, nothing in it can be mistaken for another console command
	raw := hex.EncodeToString(bytes.TrimSpace(line.Bytes()))
	if len(raw) > maxLine {
		return nil, Refused("The text is too long")
	}
	if err := s.Command("webbridge " + raw); err != nil {
		return nil, err
	}
	for _, ms := range []int{150, 250, 400, 600, 800, 1000, 1000, 1500, 2000} {
		time.Sleep(time.Duration(ms) * time.Millisecond)
		st := ReadState(s)
		if st == nil {
			continue
		}
		for _, a := range LuaList[answer](st.Content["acks"]) {
			if a.ID != c.ID {
				continue
			}
			if !a.OK {
				return st, Refused(a.Message)
			}
			return st, nil
		}
	}
	return nil, ErrNoAnswer
}

// ---------------------------------------------------------------- The extension itself

const bridgeFile = cobaltDir + "extensions/WebBridge.lua"

var bridgeVersion = regexp.MustCompile(`BRIDGE_VERSION = (\d+)`)

func versionOf(lua []byte) int {
	m := bridgeVersion.FindSubmatch(lua)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

// UpdateBridge replaces an older extension. The game server uses it from its next start.
func UpdateBridge(s Server) error {
	lua, err := s.ReadFile(bridgeFile)
	if err != nil || versionOf(lua) >= versionOf(bridge.Lua) {
		return err
	}
	return s.WriteFile(bridgeFile, bridge.Lua)
}
