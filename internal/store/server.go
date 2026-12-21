package store

import (
	"database/sql"
	"path/filepath"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var serverMigrations = []string{`
CREATE TABLE jobs(id INTEGER PRIMARY KEY, kind TEXT NOT NULL, source INT NOT NULL, name TEXT NOT NULL, path TEXT NOT NULL, size INT NOT NULL, user TEXT NOT NULL, remote TEXT NOT NULL, state TEXT NOT NULL, progress REAL NOT NULL DEFAULT 0, message TEXT NOT NULL DEFAULT '', results TEXT NOT NULL DEFAULT '[]', created INT NOT NULL, updated INT NOT NULL, hidden INT NOT NULL DEFAULT 0);
CREATE TABLE mods(file TEXT PRIMARY KEY, sig TEXT NOT NULL, size INT NOT NULL, hash TEXT NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, ids TEXT NOT NULL, thumb TEXT NOT NULL, added INT NOT NULL, origin TEXT NOT NULL);
CREATE TABLE trash(id TEXT PRIMARY KEY, file TEXT NOT NULL, size INT NOT NULL, deleted INT NOT NULL, user TEXT NOT NULL, reason TEXT NOT NULL);
CREATE TABLE sources(id INTEGER PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, settings TEXT NOT NULL, enabled INT NOT NULL, checked INT NOT NULL DEFAULT 0, files INT NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '');
CREATE TABLE remote(source INT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL, size INT NOT NULL, stamp TEXT NOT NULL, first_seen INT NOT NULL, state TEXT NOT NULL, PRIMARY KEY(source, id));
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);`}

// Server is the database of one game server.
type Server struct {
	settings
	db *sql.DB
}

// ServerFile is the name of the database file within the folder of a server.
const ServerFile = "server.db"

func OpenServer(dir string) (*Server, error) {
	db, err := open(filepath.Join(dir, ServerFile), serverMigrations)
	if err != nil {
		return nil, err
	}
	return &Server{settings{db}, db}, nil
}

func (s *Server) Close() error { return s.db.Close() }

// ---------------------------------------------------------------- Jobs

// Kinds of a Job.
const (
	JobImport  = "import"  // an uploaded file
	JobFetch   = "fetch"   // a file from a source
	JobDelete  = "delete"  // move a mod to the trash
	JobRestore = "restore" // bring it back
)

// States of a Job. In between it has the name of the current phase, such as "unpacking".
const (
	StateQueued  = "queued"
	StateWaiting = "waiting" // tries again soon
	StateLoading = "loading" // the game server still has to notice
	StateDone    = "done"
	StateSame    = "same" // the mod was already there
	StateFailed  = "failed"
)

// Result is one mod that came out of a job.
type Result struct {
	File string `json:"file"`
	How  string `json:"how"` // new | updated | same
}

type Job struct {
	ID       int64    `json:"id"`
	Kind     string   `json:"kind"`
	Source   int64    `json:"source"` // 0: not from a source
	Name     string   `json:"name"`
	Path     string   `json:"-"`
	Size     int64    `json:"size"`
	User     string   `json:"user"`
	Remote   string   `json:"-"` // source.File as JSON
	State    string   `json:"state"`
	Progress float64  `json:"progress"`
	Message  string   `json:"message"`
	Results  []Result `json:"results"`
	Created  int64    `json:"created"`
	Updated  int64    `json:"updated"`
}

// Ended tells whether nothing more happens to the job by itself.
func (j Job) Ended() bool {
	return j.State == StateDone || j.State == StateSame || j.State == StateFailed
}

const jobColumns = "id,kind,source,name,path,size,user,remote,state,progress,message,results,created,updated"

func scanJob(r scanner) (j Job, err error) {
	err = r.Scan(&j.ID, &j.Kind, &j.Source, &j.Name, &j.Path, &j.Size, &j.User, &j.Remote, &j.State, &j.Progress, &j.Message, asJSON{&j.Results}, &j.Created, &j.Updated)
	return j, err
}

func (s *Server) AddJob(j Job) error {
	now := time.Now().Unix()
	_, err := s.db.Exec("INSERT INTO jobs(kind,source,name,path,size,user,remote,state,created,updated) VALUES(?,?,?,?,?,?,?,?,?,?)",
		j.Kind, j.Source, j.Name, j.Path, j.Size, j.User, j.Remote, StateQueued, now, now)
	return err
}

// SaveJob writes what changes while a job runs.
func (s *Server) SaveJob(j *Job) error {
	if j.Results == nil {
		j.Results = []Result{}
	}
	j.Updated = time.Now().Unix()
	_, err := s.db.Exec("UPDATE jobs SET path=?, state=?, progress=?, message=?, results=?, updated=? WHERE id=?",
		j.Path, j.State, j.Progress, j.Message, toJSON(j.Results), j.Updated, j.ID)
	return err
}

func (s *Server) JobProgress(id int64, state string, progress float64) error {
	_, err := s.db.Exec("UPDATE jobs SET state=?, progress=?, updated=? WHERE id=?", state, progress, time.Now().Unix(), id)
	return err
}

// NextJob returns the oldest job that can run now, or nil.
func (s *Server) NextJob() (*Job, error) {
	return first(s.db, scanJob, "SELECT "+jobColumns+" FROM jobs WHERE state=? OR (state=? AND updated<?) ORDER BY id LIMIT 1",
		StateQueued, StateWaiting, time.Now().Unix()-20)
}

func (s *Server) JobsInState(state string) ([]Job, error) {
	return list(s.db, scanJob, "SELECT "+jobColumns+" FROM jobs WHERE state=? ORDER BY id", state)
}

// VisibleJobs are those the website shows: open ones, recent ones and failures nobody has dismissed.
func (s *Server) VisibleJobs() ([]Job, error) {
	return list(s.db, scanJob, "SELECT "+jobColumns+" FROM jobs WHERE hidden=0 AND (state NOT IN ('done','same') OR updated>?) ORDER BY id DESC LIMIT 60",
		time.Now().Unix()-1800)
}

func (s *Server) HasOpenJob(kind, name string) (found bool, err error) {
	err = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM jobs WHERE kind=? AND name=? AND state IN ('queued','waiting'))", kind, name).Scan(&found)
	return found, err
}

// HideJobs dismisses one ended job, or all if id is 0.
func (s *Server) HideJobs(id int64) error {
	_, err := s.db.Exec("UPDATE jobs SET hidden=1 WHERE state IN ('done','same','failed') AND (?1=0 OR id=?1)", id)
	return err
}

// RequeueJobs picks up what a restart interrupted.
func (s *Server) RequeueJobs() error {
	_, err := s.db.Exec("UPDATE jobs SET state='queued' WHERE state NOT IN ('queued','waiting','loading','done','same','failed')")
	return err
}

// ForgetJobs drops ended jobs that are older than the given time.
func (s *Server) ForgetJobs(before int64) error {
	_, err := s.db.Exec("DELETE FROM jobs WHERE state IN ('done','same','failed') AND updated<?", before)
	return err
}

// ---------------------------------------------------------------- Mods

type Mod struct {
	File   string   `json:"file"`
	Sig    string   `json:"sig"` // changes with the file
	Size   int64    `json:"size"`
	Hash   string   `json:"-"`
	Kind   string   `json:"kind"` // car | map | part | ui | script | broken
	Title  string   `json:"title"`
	IDs    []string `json:"ids"` // such as vehicles/bolide
	Thumb  string   `json:"thumb"`
	Added  int64    `json:"added"`
	Origin string   `json:"origin"` // upload | folder | restore | name of a source
}

const modColumns = "file,sig,size,hash,kind,title,ids,thumb,added,origin"

func scanMod(r scanner) (m Mod, err error) {
	err = r.Scan(&m.File, &m.Sig, &m.Size, &m.Hash, &m.Kind, &m.Title, asJSON{&m.IDs}, &m.Thumb, &m.Added, &m.Origin)
	return m, err
}

// Mods returns all mods, newest first.
func (s *Server) Mods() ([]Mod, error) {
	return list(s.db, scanMod, "SELECT "+modColumns+" FROM mods ORDER BY added DESC, file")
}

func (s *Server) Mod(file string) (*Mod, error) {
	return first(s.db, scanMod, "SELECT "+modColumns+" FROM mods WHERE file=?", file)
}

func (s *Server) HasMods() (found bool, err error) {
	err = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM mods)").Scan(&found)
	return found, err
}

func (s *Server) SaveMod(m Mod) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO mods("+modColumns+") VALUES(?,?,?,?,?,?,?,?,?,?)",
		m.File, m.Sig, m.Size, m.Hash, m.Kind, m.Title, toJSON(m.IDs), m.Thumb, m.Added, m.Origin)
	return err
}

func (s *Server) ForgetMod(file string) error {
	_, err := s.db.Exec("DELETE FROM mods WHERE file=?", file)
	return err
}

// ---------------------------------------------------------------- Trash

type TrashItem struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Size    int64  `json:"size"`
	Deleted int64  `json:"deleted"`
	User    string `json:"user"`
	Reason  string `json:"reason"`
}

func scanTrash(r scanner) (t TrashItem, err error) {
	err = r.Scan(&t.ID, &t.File, &t.Size, &t.Deleted, &t.User, &t.Reason)
	return t, err
}

func (s *Server) Trash() ([]TrashItem, error) {
	return list(s.db, scanTrash, "SELECT id,file,size,deleted,user,reason FROM trash ORDER BY deleted DESC")
}

func (s *Server) TrashItem(id string) (*TrashItem, error) {
	return first(s.db, scanTrash, "SELECT id,file,size,deleted,user,reason FROM trash WHERE id=?", id)
}

func (s *Server) AddTrash(t TrashItem) error {
	_, err := s.db.Exec("INSERT INTO trash VALUES(?,?,?,?,?,?)", t.ID, t.File, t.Size, t.Deleted, t.User, t.Reason)
	return err
}

func (s *Server) ForgetTrash(id string) error {
	_, err := s.db.Exec("DELETE FROM trash WHERE id=?", id)
	return err
}

// ---------------------------------------------------------------- Sources that mods are fetched from

type Source struct {
	ID       int64
	Kind     string
	Name     string
	Settings form.Values
	Enabled  bool
	Checked  int64 // time of the last look
	Files    int   // seen at that time
	Error    string
}

const sourceColumns = "id,kind,name,settings,enabled,checked,files,error"

func scanSource(r scanner) (x Source, err error) {
	err = r.Scan(&x.ID, &x.Kind, &x.Name, asJSON{&x.Settings}, &x.Enabled, &x.Checked, &x.Files, &x.Error)
	return x, err
}

func (s *Server) Sources() ([]Source, error) {
	return list(s.db, scanSource, "SELECT "+sourceColumns+" FROM sources ORDER BY id")
}

func (s *Server) Source(id int64) (*Source, error) {
	return first(s.db, scanSource, "SELECT "+sourceColumns+" FROM sources WHERE id=?", id)
}

// SaveSource creates the source if it has no ID yet.
func (s *Server) SaveSource(x Source) error {
	if x.ID == 0 {
		_, err := s.db.Exec("INSERT INTO sources(kind,name,settings,enabled) VALUES(?,?,?,?)", x.Kind, x.Name, toJSON(x.Settings), x.Enabled)
		return err
	}
	_, err := s.db.Exec("UPDATE sources SET name=?, settings=?, enabled=?, checked=0, files=0, error='' WHERE id=?", x.Name, toJSON(x.Settings), x.Enabled, x.ID)
	return err
}

func (s *Server) SourceResult(id int64, files int, problem string) error {
	_, err := s.db.Exec("UPDATE sources SET checked=?, files=?, error=? WHERE id=?", time.Now().Unix(), files, problem, id)
	return err
}

func (s *Server) DeleteSource(id int64) error {
	if _, err := s.db.Exec("DELETE FROM remote WHERE source=?", id); err != nil {
		return err
	}
	_, err := s.db.Exec("DELETE FROM sources WHERE id=?", id)
	return err
}

// States of a RemoteFile.
const (
	RemoteWaiting = "waiting" // not old enough yet, may still be uploading
	RemoteTaken   = "taken"
	RemoteIgnored = "ignored" // not an archive
)

// RemoteFile remembers a file of a source, so that it is fetched once.
type RemoteFile struct {
	Source    int64  `json:"source"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Stamp     string `json:"-"`
	FirstSeen int64  `json:"firstSeen"`
	State     string `json:"-"`
}

func scanRemote(r scanner) (f RemoteFile, err error) {
	err = r.Scan(&f.Source, &f.ID, &f.Name, &f.Size, &f.Stamp, &f.FirstSeen, &f.State)
	return f, err
}

func (s *Server) RemoteFiles(source int64) ([]RemoteFile, error) {
	return list(s.db, scanRemote, "SELECT source,id,name,size,stamp,first_seen,state FROM remote WHERE source=?", source)
}

// WaitingFiles are those that will be fetched soon.
func (s *Server) WaitingFiles() ([]RemoteFile, error) {
	return list(s.db, scanRemote, "SELECT source,id,name,size,stamp,first_seen,state FROM remote WHERE state=? ORDER BY first_seen LIMIT 60", RemoteWaiting)
}

func (s *Server) SaveRemoteFile(f RemoteFile) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO remote(source,id,name,size,stamp,first_seen,state) VALUES(?,?,?,?,?,?,?)", f.Source, f.ID, f.Name, f.Size, f.Stamp, f.FirstSeen, f.State)
	return err
}

func (s *Server) ForgetRemoteFile(source int64, id string) error {
	_, err := s.db.Exec("DELETE FROM remote WHERE source=? AND id=?", source, id)
	return err
}
