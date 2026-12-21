package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// later means: not possible right now, try again soon.
type later string

func (l later) Error() string { return string(l) }

const (
	whenQuiet     = later("Waiting until nobody is loading mods")
	patience      = 15 * time.Minute // how long a finished mod waits for a quiet moment
	errUnexpected = Rejected("Unexpected error")
)

// runNext does the next job. It returns false if there is none.
func (l *Library) runNext(ctx context.Context) bool {
	job, err := l.db.NextJob()
	if err != nil {
		slog.Error("reading the jobs", "error", err)
		return false
	}
	if job == nil {
		return false
	}
	err = l.run(ctx, job)
	var wait later
	switch {
	case err == nil:
	case ctx.Err() != nil: // shutting down, continues after the next start
		job.State = store.StateQueued
	case errors.As(err, &wait):
		job.State, job.Message = store.StateWaiting, wait.Error()
	default:
		l.fail(job, l.reason(job, err))
	}
	if err := l.db.SaveJob(job); err != nil {
		slog.Error("saving a job", "error", err)
	}
	return true
}

func (l *Library) run(ctx context.Context, job *store.Job) (err error) {
	defer func() {
		if r := recover(); r != nil { // archives come from strangers and may hit a bug in a library
			err = fmt.Errorf("crashed: %v", r)
		}
	}()
	switch job.Kind {
	case store.JobImport:
		return l.importFile(job)
	case store.JobFetch:
		return l.fetch(ctx, job)
	case store.JobDelete:
		return l.delete(job)
	case store.JobRestore:
		return l.restore(job)
	}
	return errUnexpected
}

// reason turns an error into something the user can read.
func (l *Library) reason(job *store.Job, err error) string {
	var rejected Rejected
	var fromSource source.Error
	var disk *fs.PathError
	switch {
	case errors.As(err, &rejected):
		return rejected.Error()
	case errors.As(err, &fromSource):
		return fromSource.Error()
	}
	slog.Error("job", "id", job.ID, "kind", job.Kind, "error", err)
	switch {
	case !l.reachable():
		return "The mod folder is not reachable"
	case errors.As(err, &disk):
		return fmt.Sprintf("File error (%s)", disk.Err)
	}
	return errUnexpected.Error()
}

func (l *Library) fail(job *store.Job, reason string) {
	slog.Info("job rejected", "id", job.ID, "kind", job.Kind, "reason", reason)
	job.State, job.Message = store.StateFailed, reason
	action := "Mod rejected"
	switch job.Kind {
	case store.JobDelete:
		action = "Deleting failed"
	case store.JobRestore:
		action = "Restoring failed"
	default:
		l.removeStaged(job.Path)
		l.removeStaged(l.fetchPath(job))
		l.log.Notify(notify.ModRejected, fmt.Sprintf("Mod rejected: %s: %s", job.Name, reason))
	}
	l.log.Audit(job.User, action, job.Name+": "+reason, false)
}

// removeStaged deletes a file, but only within the staging folder.
func (l *Library) removeStaged(path string) {
	if rel, err := filepath.Rel(l.server.StagingDir(), path); path != "" && err == nil && rel != "." && filepath.IsLocal(rel) {
		os.Remove(path)
	}
}

// progress saves how far a job is, but not too often.
func (l *Library) progress(job *store.Job) Tick {
	var last time.Time
	var phase string
	return func(now string, done float64) {
		if now == phase && time.Since(last) < 400*time.Millisecond {
			return
		}
		last, phase = time.Now(), now
		if err := l.db.JobProgress(job.ID, now, math.Round(min(done, 1)*1000)/1000); err != nil {
			slog.Error("saving the progress", "error", err)
		}
	}
}

// ---------------------------------------------------------------- Import

const errNoRoom = Rejected("Not enough space in the mod folder")

func (l *Library) importFile(job *store.Job) error {
	if _, err := os.Stat(job.Path); err != nil {
		return Rejected("The file is missing")
	}
	if !l.HasRoom(0) {
		return errNoRoom
	}
	work := filepath.Join(l.server.StagingDir(), fmt.Sprintf("job%d", job.ID))
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(work)
	tick := l.progress(job)
	found, notes, err := Collect(job.Path, job.Name, work, l.limits.Unpacked, tick)
	if err != nil {
		return err
	}
	job.Results = nil
	var names []string
	for _, mod := range found {
		result, err := l.publish(job, mod, tick)
		if err != nil {
			return err
		}
		job.Results, names = append(job.Results, result), append(names, result.File)
	}
	os.Remove(job.Path)
	job.Progress, job.Message = 1, shorten(strings.Join(notes, " · "), 400)
	if !slices.ContainsFunc(job.Results, func(r store.Result) bool { return r.How != howSame }) {
		job.State = store.StateSame
		l.log.Audit(job.User, "Mod was already there", strings.Join(names, ", "), true)
		return nil
	}
	job.State = store.StateLoading
	l.log.Audit(job.User, "Mod added", strings.Join(names, ", "), true)
	l.log.Notify(notify.ModAdded, "New mod: "+shorten(strings.Join(names, ", "), 600))
	return nil
}

func shorten(s string, length int) string {
	if r := []rune(s); len(r) > length {
		return string(r[:length])
	}
	return s
}

// How a mod ended up in the folder.
const (
	howNew     = "new"
	howUpdated = "updated"
	howSame    = "same"
)

// publish moves a checked mod into the folder. The file is complete already, so the server never sees half of it.
func (l *Library) publish(job *store.Job, mod Found, tick Tick) (store.Result, error) {
	hash, err := hashFile(mod.Path, func(done float64) { tick("checking", done) })
	if err != nil {
		return store.Result{}, err
	}
	if twin := l.withHash(hash); twin != "" {
		return store.Result{File: twin, How: howSame}, nil
	}
	files, err := l.files()
	if err != nil {
		return store.Result{}, err
	}
	result := store.Result{File: mod.Name, How: howNew}
	for _, f := range files {
		if strings.EqualFold(f.Name(), mod.Name) {
			result = store.Result{File: f.Name(), How: howUpdated}
		}
	}
	if err := os.Chmod(mod.Path, 0o664); err != nil {
		return result, err
	}
	if result.How == howUpdated {
		if !l.quiet() {
			return result, whenQuiet
		}
		if err := l.moveToTrash(result.File, job.User, "New version"); err != nil {
			return result, err
		}
	}
	target := l.modPath(result.File)
	if err := os.Rename(mod.Path, target); err != nil {
		return result, err
	}
	now := time.Now()
	os.Chtimes(target, now, now)
	origin := "upload"
	if job.Source != 0 {
		origin = job.User
	}
	return result, l.admit(result.File, hash, origin)
}

// withHash returns the name of a mod with the same content, if there is one.
func (l *Library) withHash(hash string) string {
	index, err := l.readIndex()
	if err != nil {
		return ""
	}
	for name, e := range index {
		if e.Hash == hash {
			if _, err := os.Stat(l.modPath(name)); err == nil {
				return name
			}
		}
	}
	return ""
}

// admit enters a file that is already in the folder everywhere.
func (l *Library) admit(name, hash, origin string) error {
	info, err := os.Stat(l.modPath(name))
	if err != nil {
		return err
	}
	l.changeIndex(func(index map[string]any) { index[name] = newIndexEntry(info, hash, false) })
	return l.remember(info, hash, origin)
}

// ---------------------------------------------------------------- Fetching from a source

func (l *Library) fetchPath(job *store.Job) string {
	return filepath.Join(l.server.StagingDir(), fmt.Sprintf("fetch%d", job.ID))
}

func (l *Library) fetch(ctx context.Context, job *store.Job) error {
	var file source.File
	if err := json.Unmarshal([]byte(job.Remote), &file); err != nil {
		return err
	}
	if file.Size > l.limits.Upload {
		return Rejected("The file is too large")
	}
	from, err := l.sourceOf(job.Source)
	if err != nil {
		return err
	}
	target, tick := l.fetchPath(job), l.progress(job)
	if info, err := os.Stat(job.Path); err == nil && info.Size() == file.Size {
		return l.importFile(job) // is here already and had to wait
	}
	if !l.HasRoom(file.Size) {
		return errNoRoom
	}
	if err := source.Download(ctx, from, file, target, func(done float64) { tick("downloading", done) }); err != nil {
		return err
	}
	job.Path = target
	return l.importFile(job)
}

// ---------------------------------------------------------------- Deleting and restoring

func (l *Library) delete(job *store.Job) error {
	info, err := os.Stat(l.modPath(job.Name))
	if err != nil || filepath.Base(job.Name) != job.Name || !info.Mode().IsRegular() {
		return Rejected("Mod not found")
	}
	if !l.quiet() {
		return whenQuiet
	}
	if err := l.moveToTrash(job.Name, job.User, "Deleted"); err != nil {
		return err
	}
	l.changeIndex(func(index map[string]any) { delete(index, job.Name) })
	job.State, job.Progress, job.Message = store.StateLoading, 1, ""
	l.log.Audit(job.User, "Mod deleted", job.Name, true)
	return nil
}

func (l *Library) restore(job *store.Job) error {
	item, err := l.db.TrashItem(job.Path)
	if err != nil {
		return err
	}
	if item == nil {
		return Rejected("No longer in the trash")
	}
	from, target := l.trashPath(item.ID), l.modPath(item.File)
	tick := l.progress(job)
	hash, err := hashFile(from, func(done float64) { tick("checking", done) })
	if missing(err) {
		return Rejected("No longer in the trash")
	}
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		if !l.quiet() {
			return whenQuiet
		}
		if err := l.moveToTrash(item.File, job.User, "Replaced"); err != nil {
			return err
		}
	}
	if err := os.Rename(from, target); err != nil {
		return err
	}
	if err := l.db.ForgetTrash(item.ID); err != nil {
		return err
	}
	if err := l.admit(item.File, hash, "restore"); err != nil {
		return err
	}
	job.State, job.Progress, job.Message = store.StateLoading, 1, ""
	l.log.Audit(job.User, "Mod restored", item.File, true)
	return nil
}

// ---------------------------------------------------------------- Telling the game server

// activate lets the server read the folder once for all finished jobs.
func (l *Library) activate() {
	jobs, err := l.db.JobsInState(store.StateLoading)
	if err != nil {
		slog.Error("reading the jobs", "error", err)
		return
	}
	if len(jobs) == 0 || !l.quiet() && time.Since(time.Unix(jobs[0].Updated, 0)) < patience {
		return
	}
	off := l.game.Command("reloadmods") != nil
	for _, job := range jobs {
		job.State = store.StateDone
		if off {
			job.Message = strings.TrimPrefix(job.Message+" · Loads when the server starts", " · ")
		}
		if err := l.db.SaveJob(&job); err != nil {
			slog.Error("saving a job", "error", err)
		}
	}
}
