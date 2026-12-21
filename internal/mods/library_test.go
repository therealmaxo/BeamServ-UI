package mods

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// fakeGame is a server with one player in the given stage.
type fakeGame struct {
	stage    string
	commands []string
}

func (f *fakeGame) Power() (game.Power, error)     { return game.Power{Status: game.Running}, nil }
func (f *fakeGame) Signal(string) error            { return nil }
func (f *fakeGame) Command(c string) error         { f.commands = append(f.commands, c); return nil }
func (f *fakeGame) WriteFile(string, []byte) error { return nil }
func (f *fakeGame) ReadFile(string) ([]byte, error) {
	return fmt.Appendf(nil, `{"ts":%d,"state":{"players":[{"stage":"%s"}]}}`, time.Now().Unix(), f.stage), nil
}

type fakeLog struct{ events []notify.Event }

func (f *fakeLog) Audit(string, string, string, bool)     {}
func (f *fakeLog) Notify(event notify.Event, text string) { f.events = append(f.events, event) }

type world struct {
	*testing.T
	lib  *Library
	db   *store.Server
	game *fakeGame
	log  *fakeLog
}

func newWorld(t *testing.T) *world {
	server := config.Server{ID: "main", Dir: filepath.Join(t.TempDir(), "server")}
	if err := os.MkdirAll(server.ModDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	db, err := store.OpenServer(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w := &world{T: t, db: db, game: &fakeGame{stage: "connected"}, log: &fakeLog{}}
	limits := config.Limits{Upload: 1 << 30, Unpacked: 1 << 30, TrashDays: 30}
	w.lib = NewLibrary(server, limits, data, db, w.game, w.log)
	if !w.lib.reachable() {
		t.Fatal("the folder must be reachable")
	}
	return w
}

func (w *world) work() {
	w.Helper()
	for range 60 {
		if !w.lib.runNext(context.Background()) {
			w.lib.activate()
			return
		}
	}
	w.Fatal("the jobs do not end")
}

// add queues a job, works and returns the job afterwards.
func (w *world) add(j store.Job) store.Job {
	w.Helper()
	if err := w.db.AddJob(j); err != nil {
		w.Fatal(err)
	}
	w.work()
	return w.jobs()[0]
}

func (w *world) jobs() []store.Job {
	jobs, err := w.db.VisibleJobs()
	if err != nil {
		w.Fatal(err)
	}
	return jobs
}

func (w *world) upload(name, data string) store.Job {
	w.Helper()
	file := filepath.Join(w.lib.server.StagingDir(), fmt.Sprint("up_", rand.Int63()))
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		w.Fatal(err)
	}
	return w.add(store.Job{Kind: store.JobImport, Name: name, Path: file, User: "tester"})
}

func (w *world) expectMods(names ...string) {
	w.Helper()
	files, _ := w.lib.files()
	var got []string
	for _, f := range files {
		got = append(got, f.Name())
	}
	if !slices.Equal(got, names) {
		w.Errorf("got mods %v, want %v", got, names)
	}
}

func modZip(t *testing.T, name, version string) string {
	noise := make([]byte, 60_000)
	rand.New(rand.NewSource(int64(len(name + version)))).Read(noise)
	return read(t, makeZip(t, map[string]string{"vehicles/" + name + "/info.json": `{"Name":"` + name + `"}`, "vehicles/" + name + "/a.bin": name + version + string(noise)}))
}

func TestImport(t *testing.T) {
	w := newWorld(t)
	if j := w.upload("one.zip", modZip(t, "one", "")); j.State != store.StateDone || j.Results[0] != (store.Result{File: "one.zip", How: howNew}) {
		t.Fatal(j)
	}
	w.expectMods("one.zip")
	if !slices.Equal(w.game.commands, []string{"reloadmods"}) {
		t.Error(w.game.commands)
	}
	if j := w.upload("other.zip", modZip(t, "one", "")); j.State != store.StateSame {
		t.Error("the same content twice:", j)
	}
	index, err := w.lib.readIndex()
	info, _ := os.Stat(w.lib.modPath("one.zip"))
	if err != nil || len(index) != 1 || !index["one.zip"].fits(info) {
		t.Error("mods.json:", index, err)
	}
	m, err := w.db.Mod("one.zip")
	if err != nil || m.Title != "one" || m.Kind != "car" || m.Origin != "upload" || !slices.Equal(m.IDs, []string{"vehicles/one"}) {
		t.Error(m, err)
	}
	if j := w.upload("bad.zip", "PK no"); j.State != store.StateFailed || j.Message == "" {
		t.Error(j)
	}
	if !slices.Equal(w.log.events, []notify.Event{notify.ModAdded, notify.ModRejected}) {
		t.Error("notifications:", w.log.events)
	}
}

func TestNewVersionWaitsForAQuietMoment(t *testing.T) {
	w := newWorld(t)
	w.upload("one.zip", modZip(t, "one", ""))
	w.game.stage = "downloading"
	j := w.upload("ONE.zip", modZip(t, "one", "v2"))
	if j.State != store.StateWaiting {
		t.Fatal("should wait:", j)
	}
	w.game.stage = "connected"
	if err := w.db.JobProgress(j.ID, store.StateQueued, 0); err != nil {
		t.Fatal(err)
	}
	w.work()
	w.expectMods("one.zip")
	if j := w.jobs()[0]; j.State != store.StateDone || j.Results[0].How != howUpdated || j.Message != "" {
		t.Error(j)
	}
	if trash, _ := w.db.Trash(); len(trash) != 1 {
		t.Error("the old version belongs into the trash")
	}
}

func TestDeleteAndRestore(t *testing.T) {
	w := newWorld(t)
	w.upload("one.zip", modZip(t, "one", ""))
	w.add(store.Job{Kind: store.JobDelete, Name: "one.zip", User: "tester"})
	w.expectMods()
	if !w.lib.reachable() {
		t.Error("an empty folder is fine")
	}
	trash, _ := w.db.Trash()
	w.add(store.Job{Kind: store.JobRestore, Name: "one.zip", Path: trash[0].ID, User: "tester"})
	w.expectMods("one.zip")
	if left, _ := os.ReadDir(w.lib.server.StagingDir()); len(left) != 1 {
		t.Error("something was left behind:", left)
	}
	if j := w.add(store.Job{Kind: store.JobDelete, Name: "../one.zip"}); j.State != store.StateFailed {
		t.Error("left the folder:", j)
	}
}

func TestMissingMountIsNoticed(t *testing.T) {
	w := newWorld(t)
	w.upload("one.zip", modZip(t, "one", ""))
	dir := w.lib.server.Dir
	if err := os.Rename(dir, dir+".gone"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(w.lib.server.ModDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if w.lib.reachable() {
		t.Error("the empty mount point looks like the folder")
	}
}

func TestUnknownIndexFieldsStay(t *testing.T) {
	w := newWorld(t)
	foreign := `{"foreign.zip":{"filesize":1,"hash":"x","lastwrite":-5012345678901234567,"protected":true,"new":[1]}}`
	if err := os.WriteFile(w.lib.indexPath(), []byte(foreign), 0o644); err != nil {
		t.Fatal(err)
	}
	w.upload("one.zip", modZip(t, "one", ""))
	raw := read(t, w.lib.indexPath())
	for _, want := range []string{"-5012345678901234567", `"new"`, "one.zip"} {
		if !strings.Contains(raw, want) {
			t.Errorf("%s is missing in %s", want, raw)
		}
	}
}

func TestFilesPutIntoTheFolderAreFound(t *testing.T) {
	w := newWorld(t)
	if err := os.WriteFile(w.lib.modPath("by hand.zip"), []byte(modZip(t, "hand", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if w.lib.scan() {
		t.Error("may still be copied")
	}
	if !w.lib.scan() || w.lib.scan() {
		t.Error("should be taken up exactly once")
	}
	if m, _ := w.db.Mod("by hand.zip"); m == nil || m.Origin != "folder" || m.Hash == "" {
		t.Error(m)
	}
	if mods, ok := w.lib.Mods(); !ok || len(mods) != 1 {
		t.Error(mods, ok)
	}
	os.Remove(w.lib.modPath("by hand.zip"))
	w.lib.scan()
	if m, _ := w.db.Mod("by hand.zip"); m != nil {
		t.Error("should be forgotten")
	}
}

// ---------------------------------------------------------------- Sources

type fakeSource struct {
	files map[string]string
	err   error
	opens int
}

func (f *fakeSource) Files(context.Context) (list []source.File, err error) {
	for name, data := range f.files {
		list = append(list, source.File{ID: name, Path: name, Name: path.Base(name), Size: int64(len(data)), Stamp: fmt.Sprint(len(data))})
	}
	return list, f.err
}

func (f *fakeSource) Open(_ context.Context, x source.File, offset int64) (io.ReadCloser, error) {
	f.opens++
	return io.NopCloser(strings.NewReader(f.files[x.ID][offset:])), nil
}

func TestSources(t *testing.T) {
	w := newWorld(t)
	if err := w.db.SaveSource(store.Source{Kind: "folder", Name: "Cloud", Settings: form.Values{}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	cloud := &fakeSource{files: map[string]string{"one.zip": modZip(t, "one", ""), "sub/two.zip": modZip(t, "two", ""), "readme.txt": "x"}}
	w.lib.connect = func(store.Source) (source.Source, error) { return cloud, nil }
	look := func() {
		w.lib.lookForFiles(t.Context())
		w.work()
	}
	w.lib.limits.SourceAge = 900
	look()
	look()
	w.expectMods()
	if waiting, _ := w.db.WaitingFiles(); len(waiting) != 2 {
		t.Error("two files should wait:", waiting)
	}
	w.lib.limits.SourceAge = 0
	look()
	w.expectMods("one.zip", "two.zip")
	opened := cloud.opens
	look()
	if cloud.opens != opened {
		t.Error("fetched again")
	}
	if m, _ := w.db.Mod("two.zip"); m.Origin != "Cloud" {
		t.Error(m)
	}

	delete(cloud.files, "one.zip")
	look()
	w.expectMods("one.zip", "two.zip")

	cloud.files["sub/two.zip"] = modZip(t, "two", "new")
	w.game.stage = "downloading"
	look()
	look()
	opened = cloud.opens
	w.game.stage = "connected"
	if err := w.db.JobProgress(w.jobs()[0].ID, store.StateQueued, 0); err != nil {
		t.Fatal(err)
	}
	w.work()
	if cloud.opens != opened || w.jobs()[0].State != store.StateDone {
		t.Error("a file that had to wait must not be loaded twice:", w.jobs()[0])
	}

	w.log.events = nil
	cloud.err = errors.New("with a secret link")
	for range tellAfter + 2 {
		look()
	}
	s, _ := w.db.Source(1)
	if s.Error != "Not reachable" || !slices.Equal(w.log.events, []notify.Event{notify.SourceFails}) {
		t.Error(s.Error, w.log.events)
	}
}
