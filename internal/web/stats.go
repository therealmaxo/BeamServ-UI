package web

import (
	"errors"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// period is a choice above the charts of the statistics.
type period struct {
	seconds int64
	step    int64 // seconds between two points
}

const dayLong = int64(24 * 60 * 60)

var periods = map[string]period{
	"day":   {dayLong, 5 * 60},
	"week":  {7 * dayLong, 60 * 60},
	"month": {30 * dayLong, 6 * 60 * 60},
	"year":  {365 * dayLong, dayLong},
}

const (
	mostNames  = 200 // players
	mostShares = 12  // cars and maps
	mostEvents = 60
)

type statsView struct {
	From     int64               `json:"from"`
	To       int64               `json:"to"`
	Step     int64               `json:"step"`
	Off      bool                `json:"off"` // nothing gets recorded
	Totals   store.Totals        `json:"totals"`
	Before   store.Totals        `json:"before"` // the same for the period before
	Points   []store.Point       `json:"points"`
	Storage  []store.Storage     `json:"storage"`
	Week     [7][24]float64      `json:"week"` // average players by weekday and hour, -1 without data
	Visitors []store.Visitor     `json:"visitors"`
	Cars     []store.Share       `json:"cars"`
	Maps     []store.Share       `json:"maps"`
	Events   []store.ServerEvent `json:"events"`
}

// stats answers with everything that the page shows for a period. shift is how many minutes the
// clock of the visitor is ahead of UTC.
func (s *Site) stats(r *request) (any, error) {
	p, ok := periods[r.URL.Query().Get("period")]
	if !ok {
		return nil, invalid("Invalid request")
	}
	shift := min(max(r.number("shift", 0), -14*60), 14*60) * 60
	to := time.Now().Unix()
	from := to - p.seconds
	v := statsView{Step: p.step, Off: s.config.Limits.StatsDays <= 0, From: from, To: to}
	past := r.server.Past
	// The first step is a whole one
	first := (from+shift)/p.step*p.step - shift
	var errs [9]error
	v.Totals, errs[0] = past.Totals(from, to)
	v.Before, errs[1] = past.Totals(from-p.seconds, from)
	v.Points, errs[2] = past.Points(first, to, p.step, shift)
	v.Storage, errs[3] = past.Storage(from, to, p.step)
	v.Week, errs[4] = past.Week(from, to, shift)
	v.Visitors, errs[5] = past.Visitors(from, to, mostNames)
	v.Cars, errs[6] = past.Cars(from, to, mostShares)
	v.Maps, errs[7] = past.Maps(from, to, mostShares)
	v.Events, errs[8] = past.Events(from, to, mostEvents)
	return v, errors.Join(errs[:]...)
}
