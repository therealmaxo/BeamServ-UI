package store

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var siteMigrations = []string{`
CREATE TABLE accounts(id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, password TEXT NOT NULL, owner INT NOT NULL, active INT NOT NULL, rights TEXT NOT NULL, created INT NOT NULL, created_by TEXT NOT NULL);
CREATE TABLE sessions(token TEXT PRIMARY KEY, kind TEXT NOT NULL, uid INT NOT NULL, finger TEXT NOT NULL, created INT NOT NULL, seen INT NOT NULL);
CREATE TABLE prefs(kind TEXT NOT NULL, uid INT NOT NULL, data TEXT NOT NULL, PRIMARY KEY(kind, uid));
CREATE TABLE audit(id INTEGER PRIMARY KEY, at INT NOT NULL, server TEXT NOT NULL, user TEXT NOT NULL, action TEXT NOT NULL, detail TEXT NOT NULL, ok INT NOT NULL);
CREATE TABLE channels(id INTEGER PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, settings TEXT NOT NULL, events TEXT NOT NULL, servers TEXT NOT NULL, enabled INT NOT NULL, sent_at INT NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '');
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);`, `
ALTER TABLE sessions ADD COLUMN browser TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN stays INT NOT NULL DEFAULT 1;`}

// Site is the database of the website.
type Site struct {
	settings
	db *sql.DB
}

// SiteFile is the name of the database file within the data folder.
const SiteFile = "site.db"

func OpenSite(dataDir string) (*Site, error) {
	db, err := open(filepath.Join(dataDir, SiteFile), siteMigrations)
	if err != nil {
		return nil, err
	}
	return &Site{settings{db}, db}, nil
}

func (s *Site) Close() error { return s.db.Close() }

// ---------------------------------------------------------------- Accounts

type Account struct {
	ID        int64               `json:"id"`
	Name      string              `json:"name"`
	Password  string              `json:"-"` // bcrypt
	Owner     bool                `json:"owner"`
	Active    bool                `json:"active"`
	Rights    map[string][]string `json:"rights"` // by server ID
	Created   int64               `json:"created"`
	CreatedBy string              `json:"createdBy"`
}

const accountColumns = "id,name,password,owner,active,rights,created,created_by"

func scanAccount(r scanner) (a Account, err error) {
	err = r.Scan(&a.ID, &a.Name, &a.Password, &a.Owner, &a.Active, asJSON{&a.Rights}, &a.Created, &a.CreatedBy)
	return a, err
}

func (s *Site) Accounts() ([]Account, error) {
	return list(s.db, scanAccount, "SELECT "+accountColumns+" FROM accounts ORDER BY name")
}

func (s *Site) Account(id int64) (*Account, error) {
	return first(s.db, scanAccount, "SELECT "+accountColumns+" FROM accounts WHERE id=?", id)
}

func (s *Site) AccountByName(name string) (*Account, error) {
	return first(s.db, scanAccount, "SELECT "+accountColumns+" FROM accounts WHERE name=?", name)
}

// SaveAccount creates the account if it has no ID yet.
func (s *Site) SaveAccount(a Account) error {
	if a.Rights == nil {
		a.Rights = map[string][]string{}
	}
	if a.ID == 0 {
		_, err := s.db.Exec("INSERT INTO accounts(name,password,owner,active,rights,created,created_by) VALUES(?,?,?,?,?,?,?)",
			a.Name, a.Password, a.Owner, a.Active, toJSON(a.Rights), time.Now().Unix(), a.CreatedBy)
		return err
	}
	_, err := s.db.Exec("UPDATE accounts SET name=?, password=?, owner=?, active=?, rights=? WHERE id=?",
		a.Name, a.Password, a.Owner, a.Active, toJSON(a.Rights), a.ID)
	return err
}

func (s *Site) DeleteAccount(id int64) error {
	for _, query := range []string{
		"DELETE FROM accounts WHERE id=?",
		"DELETE FROM sessions WHERE kind='web' AND uid=?",
		"DELETE FROM prefs WHERE kind='web' AND uid=?",
	} {
		if _, err := s.db.Exec(query, id); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- Sessions

// Session belongs to an account of the website ("web") or of the panel ("panel").
// Finger is derived from the password, so that a new password ends old sessions.
type Session struct {
	ID      int64
	Token   string // only its hash
	Kind    string
	UID     int64
	Finger  string
	Created int64
	Seen    int64
	Browser string // what the browser calls itself
	Stays   bool   // also after the browser was closed
}

const sessionColumns = "rowid,token,kind,uid,finger,created,seen,browser,stays"

func scanSession(r scanner) (x Session, err error) {
	err = r.Scan(&x.ID, &x.Token, &x.Kind, &x.UID, &x.Finger, &x.Created, &x.Seen, &x.Browser, &x.Stays)
	return x, err
}

func (s *Site) AddSession(x Session) error {
	_, err := s.db.Exec("INSERT INTO sessions(token,kind,uid,finger,created,seen,browser,stays) VALUES(?,?,?,?,?,?,?,?)",
		x.Token, x.Kind, x.UID, x.Finger, x.Created, x.Seen, x.Browser, x.Stays)
	return err
}

func (s *Site) Session(token string) (*Session, error) {
	return first(s.db, scanSession, "SELECT "+sessionColumns+" FROM sessions WHERE token=?", token)
}

// Sessions lists all of an account, the last used one first.
func (s *Site) Sessions(kind string, uid int64) ([]Session, error) {
	return list(s.db, scanSession, "SELECT "+sessionColumns+" FROM sessions WHERE kind=? AND uid=? ORDER BY seen DESC", kind, uid)
}

func (s *Site) RenewSession(token, finger string, seen int64) error {
	_, err := s.db.Exec("UPDATE sessions SET finger=?, seen=? WHERE token=?", finger, seen, token)
	return err
}

func (s *Site) SetSessionStays(token string, stays bool) error {
	_, err := s.db.Exec("UPDATE sessions SET stays=? WHERE token=?", stays, token)
	return err
}

func (s *Site) DeleteSession(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token=?", token)
	return err
}

// DeleteSessionOf ends one session by its ID, but only if it belongs to this account.
func (s *Site) DeleteSessionOf(kind string, uid, id int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE rowid=? AND kind=? AND uid=?", id, kind, uid)
	return err
}

func (s *Site) DeleteOtherSessions(kind string, uid int64, token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE kind=? AND uid=? AND token<>?", kind, uid, token)
	return err
}

// DeleteOldSessions removes those that were last used before these times.
func (s *Site) DeleteOldSessions(staying, brief int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE seen < CASE stays WHEN 1 THEN ? ELSE ? END", staying, brief)
	return err
}

// ---------------------------------------------------------------- Preferences

func (s *Site) Prefs(kind string, uid int64) (json.RawMessage, error) {
	data, err := first(s.db, func(r scanner) (data string, err error) {
		err = r.Scan(&data)
		return data, err
	}, "SELECT data FROM prefs WHERE kind=? AND uid=?", kind, uid)
	if err != nil || data == nil {
		return json.RawMessage("{}"), err
	}
	return json.RawMessage(*data), nil
}

func (s *Site) SavePrefs(kind string, uid int64, prefs map[string]string) error {
	_, err := s.db.Exec("INSERT INTO prefs VALUES(?,?,?) ON CONFLICT(kind,uid) DO UPDATE SET data=excluded.data", kind, uid, toJSON(prefs))
	return err
}

// ---------------------------------------------------------------- Log of who did what

type AuditEntry struct {
	ID     int64  `json:"id"`
	At     int64  `json:"at"`
	Server string `json:"server"` // empty: concerns the whole website
	User   string `json:"user"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	OK     bool   `json:"ok"`
}

const auditKeep = 5000

// Audit never fails the action it records. Without a time it happened now.
func (s *Site) Audit(e AuditEntry) {
	if e.At == 0 {
		e.At = time.Now().Unix()
	}
	if r := []rune(e.Detail); len(r) > 300 {
		e.Detail = string(r[:300])
	}
	_, err := s.db.Exec("INSERT INTO audit(at,server,user,action,detail,ok) VALUES(?,?,?,?,?,?)", e.At, e.Server, e.User, e.Action, e.Detail, e.OK)
	if err == nil {
		_, err = s.db.Exec("DELETE FROM audit WHERE id <= (SELECT max(id) FROM audit) - ?", auditKeep)
	}
	if err != nil {
		slog.Error("writing the log", "error", err)
	}
}

const auditColumns = "id,at,server,user,action,detail,ok"

func scanAudit(r scanner) (e AuditEntry, err error) {
	err = r.Scan(&e.ID, &e.At, &e.Server, &e.User, &e.Action, &e.Detail, &e.OK)
	return e, err
}

// Audits returns entries older than the one with the ID before, newest first.
func (s *Site) Audits(before int64, limit int) ([]AuditEntry, error) {
	return list(s.db, scanAudit, "SELECT "+auditColumns+" FROM audit WHERE id<? ORDER BY id DESC LIMIT ?", before, limit)
}

// AuditsAfter returns entries newer than the one with the ID after, oldest first.
func (s *Site) AuditsAfter(after int64, limit int) ([]AuditEntry, error) {
	return list(s.db, scanAudit, "SELECT "+auditColumns+" FROM audit WHERE id>? ORDER BY id LIMIT ?", after, limit)
}

// AuditsOf returns only entries about these servers and about the website itself.
func (s *Site) AuditsOf(servers []string, before int64, limit int) ([]AuditEntry, error) {
	return list(s.db, scanAudit, "SELECT "+auditColumns+` FROM audit
		WHERE id<? AND (server='' OR server IN (SELECT value FROM json_each(?)))
		ORDER BY id DESC LIMIT ?`, before, toJSON(servers), limit)
}

// ---------------------------------------------------------------- Notification channels

type Channel struct {
	ID       int64
	Kind     string
	Name     string
	Settings form.Values
	Events   []string
	Servers  []string // empty: all
	Enabled  bool
	SentAt   int64
	Error    string // of the last attempt
}

const channelColumns = "id,kind,name,settings,events,servers,enabled,sent_at,error"

func scanChannel(r scanner) (c Channel, err error) {
	err = r.Scan(&c.ID, &c.Kind, &c.Name, asJSON{&c.Settings}, asJSON{&c.Events}, asJSON{&c.Servers}, &c.Enabled, &c.SentAt, &c.Error)
	return c, err
}

func (s *Site) Channels() ([]Channel, error) {
	return list(s.db, scanChannel, "SELECT "+channelColumns+" FROM channels ORDER BY id")
}

func (s *Site) Channel(id int64) (*Channel, error) {
	return first(s.db, scanChannel, "SELECT "+channelColumns+" FROM channels WHERE id=?", id)
}

// SaveChannel creates the channel if it has no ID yet.
func (s *Site) SaveChannel(c Channel) error {
	if c.ID == 0 {
		_, err := s.db.Exec("INSERT INTO channels(kind,name,settings,events,servers,enabled) VALUES(?,?,?,?,?,?)",
			c.Kind, c.Name, toJSON(c.Settings), toJSON(c.Events), toJSON(c.Servers), c.Enabled)
		return err
	}
	_, err := s.db.Exec("UPDATE channels SET name=?, settings=?, events=?, servers=?, enabled=?, error='' WHERE id=?",
		c.Name, toJSON(c.Settings), toJSON(c.Events), toJSON(c.Servers), c.Enabled, c.ID)
	return err
}

func (s *Site) DeleteChannel(id int64) error {
	_, err := s.db.Exec("DELETE FROM channels WHERE id=?", id)
	return err
}

func (s *Site) ChannelResult(id, sentAt int64, problem string) error {
	_, err := s.db.Exec("UPDATE channels SET sent_at=max(sent_at,?), error=? WHERE id=?", sentAt, problem, id)
	return err
}
