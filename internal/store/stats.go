package store

import (
	"database/sql"
	"path/filepath"
)

// The statistics have a file of their own, so that they never stand in the way of the rest.
// They hold neither addresses nor anything that somebody wrote in the chat.
var statsMigrations = []string{`
CREATE TABLE minutes(at INTEGER PRIMARY KEY, state INT NOT NULL, players REAL NOT NULL, players_max INT NOT NULL, loading REAL NOT NULL, cars REAL NOT NULL, cpu REAL NOT NULL, cpu_max REAL NOT NULL, memory INT NOT NULL, uptime INT NOT NULL, answer INT NOT NULL, slots INT NOT NULL);
CREATE TABLE hours(at INTEGER PRIMARY KEY, looks INT NOT NULL, up INT NOT NULL, players REAL NOT NULL, players_max INT NOT NULL, loading REAL NOT NULL, cars REAL NOT NULL, cpu REAL NOT NULL, cpu_max REAL NOT NULL, memory INT NOT NULL, answer INT NOT NULL, slots INT NOT NULL);
CREATE TABLE storage(at INTEGER PRIMARY KEY, mods INT NOT NULL, size INT NOT NULL, free INT NOT NULL);
CREATE TABLE sessions(id INTEGER PRIMARY KEY, player TEXT NOT NULL COLLATE NOCASE, joined INT NOT NULL, seen INT NOT NULL, ready INT NOT NULL DEFAULT 0, cars INT NOT NULL DEFAULT 0, map TEXT NOT NULL, guest INT NOT NULL);
CREATE INDEX sessions_seen ON sessions(seen);
CREATE TABLE driven(day INT NOT NULL, player TEXT NOT NULL COLLATE NOCASE, car TEXT NOT NULL, seconds INT NOT NULL, PRIMARY KEY(day, player, car)) WITHOUT ROWID;
CREATE TABLE maps(day INT NOT NULL, map TEXT NOT NULL, seconds INT NOT NULL, played INT NOT NULL, PRIMARY KEY(day, map)) WITHOUT ROWID;
CREATE TABLE events(id INTEGER PRIMARY KEY, at INT NOT NULL, kind TEXT NOT NULL, detail TEXT NOT NULL);
CREATE INDEX events_at ON events(at);`}

// Stats is the history of one game server.
type Stats struct{ db *sql.DB }

const StatsFile = "stats.db"

const (
	minute = 60
	hour   = 60 * minute
	day    = 24 * hour
)

// minutesKept is for how long every single minute stays. Older ones only count within their hour.
const minutesKept = 60 * day

func OpenStats(dir string) (*Stats, error) {
	db, err := open(filepath.Join(dir, StatsFile), statsMigrations)
	if err != nil {
		return nil, err
	}
	return &Stats{db}, nil
}

func (s *Stats) Close() error { return s.db.Close() }

// ---------------------------------------------------------------- Writing

// States of a Minute.
const (
	MinuteUnknown = iota // the server could not be asked
	MinuteOff
	MinuteOn
)

// Minute sums up what was going on for one minute. The values are averages unless they say something else.
type Minute struct {
	At         int64 // when it began
	State      int
	Players    float64
	PlayersMax int
	Loading    float64 // players who were still fetching mods
	Cars       float64
	CPU        float64
	CPUMax     float64
	Memory     int64
	Uptime     int64
	Answer     int64 // milliseconds the server took to answer
	Slots      int
}

// SaveMinute also brings the hour up to date that the minute belongs to.
func (s *Stats) SaveMinute(m Minute) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT OR REPLACE INTO minutes VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
		m.At, m.State, m.Players, m.PlayersMax, m.Loading, m.Cars, m.CPU, m.CPUMax, m.Memory, m.Uptime, m.Answer, m.Slots); err != nil {
		return err
	}
	from := m.At - m.At%hour
	if _, err := tx.Exec(`INSERT OR REPLACE INTO hours SELECT ?1, sum(state>0), sum(state=2),
		coalesce(avg(CASE WHEN state=2 THEN players END),0), max(players_max), coalesce(avg(CASE WHEN state=2 THEN loading END),0),
		coalesce(avg(CASE WHEN state=2 THEN cars END),0), coalesce(avg(CASE WHEN state=2 THEN cpu END),0), max(cpu_max),
		coalesce(avg(CASE WHEN state=2 THEN memory END),0), coalesce(avg(CASE WHEN state=2 THEN answer END),0), max(slots)
		FROM minutes WHERE at>=?1 AND at<?1+3600`, from); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Stats) SaveStorage(at int64, mods int, size, free int64) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO storage VALUES(?,?,?,?)", at-at%hour, mods, size, free)
	return err
}

// PlayerSession is one visit of a player.
type PlayerSession struct {
	ID     int64
	Player string
	Joined int64
	Seen   int64 // last time the player was there
	Ready  int64 // seconds until the player was in the game
	Cars   int   // the most at the same time
	Map    string
	Guest  bool
}

// OpenPlayerSession goes on with a visit that was seen after the given time, or begins one.
func (s *Stats) OpenPlayerSession(p PlayerSession, after int64) (PlayerSession, error) {
	last, err := first(s.db, func(r scanner) (x PlayerSession, err error) {
		err = r.Scan(&x.ID, &x.Player, &x.Joined, &x.Seen, &x.Ready, &x.Cars, &x.Map, &x.Guest)
		return x, err
	}, "SELECT id,player,joined,seen,ready,cars,map,guest FROM sessions WHERE player=? AND seen>=? ORDER BY id DESC LIMIT 1", p.Player, after)
	if err != nil {
		return p, err
	}
	if last != nil {
		return *last, nil
	}
	result, err := s.db.Exec("INSERT INTO sessions(player,joined,seen,ready,cars,map,guest) VALUES(?,?,?,?,?,?,?)", p.Player, p.Joined, p.Seen, p.Ready, p.Cars, p.Map, p.Guest)
	if err != nil {
		return p, err
	}
	p.ID, err = result.LastInsertId()
	return p, err
}

func (s *Stats) SavePlayerSession(p PlayerSession) error {
	_, err := s.db.Exec("UPDATE sessions SET seen=?, ready=?, cars=? WHERE id=?", p.Seen, p.Ready, p.Cars, p.ID)
	return err
}

// AddDriven counts for how long a player had a car on the map.
func (s *Stats) AddDriven(at int64, player, car string, seconds int64) error {
	_, err := s.db.Exec("INSERT INTO driven VALUES(?,?,?,?) ON CONFLICT(day,player,car) DO UPDATE SET seconds=seconds+excluded.seconds", at/day, player, car, seconds)
	return err
}

// AddMap counts for how long a map ran, and for how long people played on it, all of them together.
func (s *Stats) AddMap(at int64, name string, seconds, played int64) error {
	_, err := s.db.Exec("INSERT INTO maps VALUES(?,?,?,?) ON CONFLICT(day,map) DO UPDATE SET seconds=seconds+excluded.seconds, played=played+excluded.played", at/day, name, seconds, played)
	return err
}

// Kinds of an event. The detail says which map, how many mods and so on.
const (
	EventStart  = "start"
	EventStop   = "stop"
	EventMap    = "map"
	EventMods   = "mods"
	EventSlots  = "slots"
	EventSky    = "sky"
	EventRecord = "record" // more players than ever before
)

func (s *Stats) AddEvent(at int64, kind, detail string) error {
	_, err := s.db.Exec("INSERT INTO events(at,kind,detail) VALUES(?,?,?)", at, kind, detail)
	return err
}

// Forget drops what is older than the given time.
func (s *Stats) Forget(now, before int64) error {
	for _, q := range []struct {
		query string
		limit int64
	}{
		{"DELETE FROM minutes WHERE at<?", max(before, now-minutesKept)},
		{"DELETE FROM hours WHERE at<?", before},
		{"DELETE FROM storage WHERE at<?", before},
		{"DELETE FROM sessions WHERE seen<?", before},
		{"DELETE FROM driven WHERE day<?", before / day},
		{"DELETE FROM maps WHERE day<?", before / day},
		{"DELETE FROM events WHERE at<?", before},
	} {
		if _, err := s.db.Exec(q.query, q.limit); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- Reading

// Point is one place in a chart.
type Point struct {
	At         int64   `json:"at"`
	Up         float64 `json:"up"` // share of the time that the server was on
	Players    float64 `json:"players"`
	PlayersMax int     `json:"playersMax"`
	Cars       float64 `json:"cars"`
	CPU        float64 `json:"cpu"`
	CPUMax     float64 `json:"cpuMax"`
	Memory     float64 `json:"memory"`
	Answer     float64 `json:"answer"`
}

// Points sums up the time from..to in steps of seconds. Steps without any data are missing.
// shift moves the borders of the steps, so that days begin at midnight where the visitor is.
func (s *Stats) Points(from, to, step, shift int64) ([]Point, error) {
	source := "SELECT at, state>0 looks, state=2 up, players, players_max, cars, cpu, cpu_max, memory, answer FROM minutes"
	if step >= hour {
		source = "SELECT at, looks, up, players, players_max, cars, cpu, cpu_max, memory, answer FROM hours"
	}
	return list(s.db, func(r scanner) (p Point, err error) {
		err = r.Scan(&p.At, &p.Up, &p.Players, &p.PlayersMax, &p.Cars, &p.CPU, &p.CPUMax, &p.Memory, &p.Answer)
		return p, err
	}, `SELECT (at+?4)/?3*?3-?4 slot, 1.0*sum(up)/sum(looks),
		coalesce(sum(players*up)/sum(up),0), max(players_max), coalesce(sum(cars*up)/sum(up),0),
		coalesce(sum(cpu*up)/sum(up),0), max(cpu_max), coalesce(sum(memory*up)/sum(up),0), coalesce(sum(answer*up)/sum(up),0)
		FROM (`+source+` WHERE at>=?1 AND at<?2) WHERE looks>0 GROUP BY slot ORDER BY slot`, from, to, step, shift)
}

// Storage is how much room the mods took.
type Storage struct {
	At   int64 `json:"at"`
	Mods int   `json:"mods"`
	Size int64 `json:"size"`
	Free int64 `json:"free"`
}

func (s *Stats) Storage(from, to, step int64) ([]Storage, error) {
	return list(s.db, func(r scanner) (x Storage, err error) {
		err = r.Scan(&x.At, &x.Mods, &x.Size, &x.Free)
		return x, err
	}, "SELECT max(at), mods, size, free FROM storage WHERE at>=? AND at<? GROUP BY at/? ORDER BY at", from, to, max(step, hour))
}

// Visitor is what one player did in a period.
type Visitor struct {
	Name    string `json:"name"`
	Seconds int64  `json:"seconds"`
	Visits  int    `json:"visits"`
	Longest int64  `json:"longest"`
	Last    int64  `json:"last"`
	Car     string `json:"car"` // driven the longest
}

// within is the part of a visit that lies in the period.
const within = "(min(seen,?2)-max(joined,?1))"

func (s *Stats) Visitors(from, to int64, limit int) ([]Visitor, error) {
	return list(s.db, func(r scanner) (v Visitor, err error) {
		err = r.Scan(&v.Name, &v.Seconds, &v.Visits, &v.Longest, &v.Last, &v.Car)
		return v, err
	}, `SELECT player, sum(`+within+`) t, count(*), max(`+within+`), max(seen),
		coalesce((SELECT car FROM driven d WHERE d.player=s.player AND d.day>=?1/86400 AND d.day<=?2/86400 GROUP BY car ORDER BY sum(seconds) DESC LIMIT 1),'')
		FROM sessions s WHERE seen>=?1 AND joined<?2 GROUP BY player ORDER BY t DESC, max(seen) DESC LIMIT ?3`, from, to, limit)
}

// Share is a name with the seconds that belong to it.
type Share struct {
	Name    string `json:"name"`
	Seconds int64  `json:"seconds"`
	Players int    `json:"players,omitempty"`
}

func scanShare(r scanner) (x Share, err error) {
	err = r.Scan(&x.Name, &x.Seconds, &x.Players)
	return x, err
}

func (s *Stats) Cars(from, to int64, limit int) ([]Share, error) {
	return list(s.db, scanShare, "SELECT car, sum(seconds) t, count(DISTINCT player) FROM driven WHERE day>=? AND day<=? GROUP BY car ORDER BY t DESC, car LIMIT ?", from/day, to/day, limit)
}

// Maps sorts by how long people played on them.
func (s *Stats) Maps(from, to int64, limit int) ([]Share, error) {
	return list(s.db, scanShare, "SELECT map, sum(played) t, 0 FROM maps WHERE day>=? AND day<=? GROUP BY map ORDER BY t DESC, sum(seconds) DESC LIMIT ?", from/day, to/day, limit)
}

// Totals are the numbers above the charts.
type Totals struct {
	Seconds    int64   `json:"seconds"` // all players together
	Visits     int     `json:"visits"`
	Visitors   int     `json:"visitors"`
	New        int     `json:"new"` // players who had not been here before
	PlayersMax int     `json:"playersMax"`
	Up         float64 `json:"up"`
	Since      int64   `json:"since"` // when the recording began
}

func (s *Stats) Totals(from, to int64) (t Totals, err error) {
	err = s.db.QueryRow("SELECT coalesce(sum("+within+"),0), count(*), count(DISTINCT player) FROM sessions WHERE seen>=?1 AND joined<?2", from, to).
		Scan(&t.Seconds, &t.Visits, &t.Visitors)
	if err != nil {
		return t, err
	}
	err = s.db.QueryRow("SELECT count(*) FROM (SELECT min(joined) f FROM sessions GROUP BY player) WHERE f>=? AND f<?", from, to).Scan(&t.New)
	if err != nil {
		return t, err
	}
	// An hour at the edge counts as a whole. For periods of a day and more that makes no difference.
	err = s.db.QueryRow("SELECT coalesce(max(players_max),0), coalesce(1.0*sum(up)/sum(looks),0) FROM hours WHERE at>?-3600 AND at<?", from, to).Scan(&t.PlayersMax, &t.Up)
	if err != nil {
		return t, err
	}
	err = s.db.QueryRow("SELECT coalesce(min(at),0) FROM hours").Scan(&t.Since)
	return t, err
}

// Week is the average number of players by weekday (0 is Sunday) and hour, where the visitor is.
// Hours without any data are -1.
func (s *Stats) Week(from, to, shift int64) (week [7][24]float64, err error) {
	for d := range week {
		for h := range week[d] {
			week[d][h] = -1
		}
	}
	rows, err := s.db.Query("SELECT ((at+?3)/86400+4)%7, (at+?3)/3600%24, sum(players*up)/sum(looks) FROM hours WHERE at>=?1 AND at<?2 AND looks>0 GROUP BY 1,2", from, to, shift)
	if err != nil {
		return week, err
	}
	defer rows.Close()
	for rows.Next() {
		var d, h int
		var players float64
		if err := rows.Scan(&d, &h, &players); err != nil {
			return week, err
		}
		week[d][h] = players
	}
	return week, rows.Err()
}

type ServerEvent struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func (s *Stats) Events(from, to int64, limit int) ([]ServerEvent, error) {
	return list(s.db, func(r scanner) (e ServerEvent, err error) {
		err = r.Scan(&e.At, &e.Kind, &e.Detail)
		return e, err
	}, "SELECT at,kind,detail FROM events WHERE at>=? AND at<? AND kind<>'sky' ORDER BY id DESC LIMIT ?", from, to, limit)
}

// Record is the highest number of players of all times.
func (s *Stats) Record() (players int, err error) {
	err = s.db.QueryRow("SELECT coalesce(max(players_max),0) FROM hours").Scan(&players)
	return players, err
}
