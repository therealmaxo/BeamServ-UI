package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// connection is a source in use.
type connection struct {
	source.Source
	settings string // to notice when they change
	next     time.Time
	failures int
}

// tellAfter is how many failed looks in a row are worth a notification.
const tellAfter = 5

func (l *Library) open(s store.Source) (*connection, error) {
	settings := s.Kind + fmt.Sprint(s.Settings)
	if c := l.sources[s.ID]; c != nil && c.settings == settings {
		return c, nil
	}
	opened, err := l.connect(s)
	if err != nil {
		return nil, err
	}
	c := &connection{Source: opened, settings: settings}
	l.sources[s.ID] = c
	return c, nil
}

func (l *Library) sourceOf(id int64) (source.Source, error) {
	s, err := l.db.Source(id)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, Rejected("The source was removed")
	}
	return l.open(*s)
}

// lookForFiles checks every source that is due.
func (l *Library) lookForFiles(ctx context.Context) {
	sources, err := l.db.Sources()
	if err != nil {
		slog.Error("reading the sources", "error", err)
		return
	}
	maps.DeleteFunc(l.sources, func(id int64, _ *connection) bool {
		for _, s := range sources {
			if s.ID == id {
				return false
			}
		}
		return true
	})
	for _, s := range sources {
		if !s.Enabled {
			continue
		}
		c, err := l.open(s)
		if err != nil {
			l.saveResult(s, 0, err)
			continue
		}
		if time.Now().Before(c.next) {
			continue
		}
		c.next = time.Now().Add(time.Duration(l.limits.SourceEvery) * time.Second)
		files, err := c.Files(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			c.failures = 0
			err = l.takeNew(s, files)
		} else if c.failures++; c.failures == tellAfter {
			l.log.Notify(notify.SourceFails, fmt.Sprintf("%s: %s", s.Name, problem(err)))
		}
		l.saveResult(s, len(files), err)
	}
}

func problem(err error) string {
	var known source.Error
	if errors.As(err, &known) {
		return known.Error()
	}
	return "Not reachable"
}

func (l *Library) saveResult(s store.Source, files int, err error) {
	message := ""
	if err != nil {
		message = problem(err)
	}
	if err := l.db.SourceResult(s.ID, files, message); err != nil {
		slog.Error("saving the state of a source", "error", err)
	}
}

// takeNew queues files that have not changed for a while, as fresh ones may still be uploading.
// Files that disappear from the source are only forgotten. Their mods stay.
func (l *Library) takeNew(s store.Source, files []source.File) error {
	remembered, err := l.db.RemoteFiles(s.ID)
	if err != nil {
		return err
	}
	known := map[string]store.RemoteFile{}
	for _, f := range remembered {
		known[f.ID] = f
	}
	now := time.Now().Unix()
	for _, f := range files {
		old, seen := known[f.ID]
		delete(known, f.ID)
		switch {
		case !seen || old.Stamp != f.Stamp:
			state := store.RemoteWaiting
			if !IsArchive(f.Name) {
				state = store.RemoteIgnored
			}
			err = l.db.SaveRemoteFile(store.RemoteFile{Source: s.ID, ID: f.ID, Name: f.Path, Size: f.Size, Stamp: f.Stamp, FirstSeen: now, State: state})
		case old.State == store.RemoteWaiting && now-old.FirstSeen >= l.limits.SourceAge:
			err = l.queue(s, f, old)
		}
		if err != nil {
			return err
		}
	}
	for id := range known {
		if err := l.db.ForgetRemoteFile(s.ID, id); err != nil {
			return err
		}
	}
	return nil
}

func (l *Library) queue(s store.Source, f source.File, remembered store.RemoteFile) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	remembered.State = store.RemoteTaken
	if err := l.db.SaveRemoteFile(remembered); err != nil {
		return err
	}
	return l.db.AddJob(store.Job{Kind: store.JobFetch, Source: s.ID, Name: f.Name, Size: f.Size, User: s.Name, Remote: string(raw)})
}
