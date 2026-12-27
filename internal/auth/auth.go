// Package auth checks who signs in: accounts of the website and, if set up, accounts of the Pterodactyl panel.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

const (
	// SessionDays is how long somebody stays signed in without visiting.
	SessionDays = 30
	// MinPassword is the shortest password, in characters.
	MinPassword = 10

	stayTime  = SessionDays * 24 * time.Hour
	briefTime = 12 * time.Hour // the same for those who do not want to stay signed in

	recheck  = 30 * time.Second // how long rights may be out of date
	patience = 10 * time.Minute // how long the last known rights count while the panel is away
)

// Rights an account can have on a server.
const (
	Players  = "players"
	Sky      = "sky"
	Rules    = "rules"
	Settings = "settings"
	Upload   = "upload"
	Delete   = "delete"
	Download = "download"
	Start    = "start"
	Stop     = "stop"
	Restart  = "restart"
	Accounts = "accounts"
)

var AllRights = []string{Players, Sky, Rules, Settings, Upload, Delete, Download, Start, Stop, Restart, Accounts}

// Kinds of accounts.
const (
	Web   = "web"
	Panel = "panel"
)

// User is somebody who is signed in. An owner may do everything on every server.
type User struct {
	Kind   string
	ID     int64
	Name   string
	Owner  bool
	Rights map[string][]string // by server ID; an empty list means: may only look
	finger string
}

func (u *User) Can(server, right string) bool {
	return u.Owner || slices.Contains(u.Rights[server], right)
}

// Sees tells whether the server exists for this user.
func (u *User) Sees(server string) bool {
	_, listed := u.Rights[server]
	return u.Owner || listed
}

// Level is the rank compared to players on the server.
func (u *User) Level() int {
	if u.Owner {
		return 1000
	}
	return 10
}

// PanelUser is an account of the panel with its rights on the managed servers.
type PanelUser struct {
	ID       int64
	Name     string
	Password string // bcrypt
	TOTP     bool   // uses two-factor authentication
	Admin    bool
	Rights   map[string][]string
}

// Directory looks up panel accounts. It returns nil if there is no such account.
type Directory interface {
	ByLogin(nameOrEmail string) (*PanelUser, error)
	ByID(id int64) (*PanelUser, error)
}

// Denied is the reason why a sign-in failed, for the user to read.
type Denied string

func (d Denied) Error() string { return string(d) }

// Wait means that there were too many attempts. The password was not even looked at.
type Wait string

func (w Wait) Error() string { return string(w) }

type known struct {
	at   time.Time
	user *User
}

type Auth struct {
	db     *store.Site
	guard  *guard
	decoy  string // compared if there is no such account, so that the answer takes equally long
	attack func(name string)

	mu        sync.Mutex
	directory Directory
	cache     map[string]known
}

// New creates the sign-in. It calls attack when somebody keeps guessing the password of an account.
func New(db *store.Site, attack func(name string)) *Auth {
	return &Auth{db: db, guard: newGuard(db), decoy: Hash("decoy"), attack: attack, cache: map[string]known{}}
}

// UseDirectory allows panel accounts to sign in. With nil they cannot.
func (a *Auth) UseDirectory(d Directory) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.directory = d
	clear(a.cache)
}

func (a *Auth) panel() Directory {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.directory
}

func (a *Auth) HasPanel() bool { return a.panel() != nil }

// PanelHas tells whether a name is already used in the panel.
func (a *Auth) PanelHas(name string) (bool, error) {
	d := a.panel()
	if d == nil {
		return false, nil
	}
	u, err := d.ByLogin(name)
	return u != nil, err
}

// ---------------------------------------------------------------- Passwords

// bcrypt looks at no more than 72 bytes
func passwordBytes(password string) []byte {
	b := []byte(password)
	return b[:min(len(b), 72)]
}

func Hash(password string) string {
	hash, err := bcrypt.GenerateFromPassword(passwordBytes(password), 11)
	if err != nil {
		panic(err) // only happens with an invalid cost
	}
	return string(hash)
}

func (a *Auth) matches(password, hash string) bool {
	release := a.guard.slot()
	defer release()
	// PHP calls the same method 2y
	return bcrypt.CompareHashAndPassword([]byte(strings.Replace(hash, "$2y$", "$2b$", 1)), passwordBytes(password)) == nil
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func finger(hash string) string { return digest(hash)[:32] }

// ---------------------------------------------------------------- Signing in

// SignIn is what somebody enters, and what their browser tells.
type SignIn struct {
	Name, Password string
	Device         string // cookie of an earlier sign-in, if any
	Browser        string // what the browser calls itself
	Stay           bool   // stay signed in after the browser was closed
}

// Login checks name and password and opens a session.
func (a *Auth) Login(in SignIn) (*User, string, error) {
	name := strings.TrimSpace(in.Name)
	started := time.Now()
	attempt, err := a.guard.enter(name, in.Device)
	if err != nil {
		return nil, "", err
	}
	user, err := a.check(name, in.Password)
	if err != nil {
		if attempt.failed() {
			a.attack(name)
		}
		time.Sleep(time.Until(started.Add(400 * time.Millisecond))) // the time must not tell which names exist
		return nil, "", err
	}
	attempt.succeeded()
	token, err := a.open(user, in)
	return user, token, err
}

var errWrong = Denied("Wrong name or password")

func (a *Auth) check(name, password string) (*User, error) {
	account, err := a.db.AccountByName(name)
	if err != nil {
		return nil, err
	}
	if account != nil {
		if !a.matches(password, account.Password) || !account.Active {
			return nil, errWrong
		}
		return webUser(account), nil
	}
	var p *PanelUser
	if d := a.panel(); d != nil {
		if p, err = d.ByLogin(name); err != nil {
			slog.Warn("panel database", "error", err)
			return nil, Denied("The Pterodactyl panel is not reachable")
		}
	}
	if p == nil {
		a.matches(password, a.decoy)
		return nil, errWrong
	}
	switch {
	case !a.matches(password, p.Password):
		return nil, errWrong
	case p.TOTP:
		return nil, Denied("Pterodactyl accounts with 2FA cannot sign in here yet")
	case !p.Admin && len(p.Rights) == 0:
		return nil, Denied("This account has no access to a server here")
	}
	return panelUser(p), nil
}

func webUser(a *store.Account) *User {
	return &User{Web, a.ID, a.Name, a.Owner, a.Rights, finger(a.Password)}
}

func panelUser(p *PanelUser) *User {
	return &User{Panel, p.ID, p.Name, p.Admin, p.Rights, finger(p.Password)}
}

// ---------------------------------------------------------------- Sessions

func randomToken() string {
	raw := make([]byte, 32)
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (a *Auth) open(u *User, in SignIn) (string, error) {
	token, now := randomToken(), time.Now()
	if err := a.db.DeleteOldSessions(now.Add(-stayTime).Unix(), now.Add(-briefTime).Unix()); err != nil {
		return "", err
	}
	return token, a.db.AddSession(store.Session{
		Token: digest(token), Kind: u.Kind, UID: u.ID, Finger: u.finger, Created: now.Unix(), Seen: now.Unix(), Browser: in.Browser, Stays: in.Stay,
	})
}

// expired tells whether the session was not used for too long.
func expired(s store.Session) bool {
	idle := time.Since(time.Unix(s.Seen, 0))
	if s.Stays {
		return idle > stayTime
	}
	return idle > briefTime
}

// Session returns who a session token belongs to, or nil.
func (a *Auth) Session(token string) *User {
	if token == "" || len(token) > 100 {
		return nil
	}
	s, err := a.db.Session(digest(token))
	if err != nil {
		slog.Error("reading a session", "error", err)
	}
	if s == nil || expired(*s) {
		return nil
	}
	user := a.current(s.Kind, s.UID)
	if user == nil || user.finger != s.Finger {
		return nil
	}
	if now := time.Now().Unix(); now-s.Seen > 300 {
		if err := a.db.RenewSession(s.Token, s.Finger, now); err != nil {
			slog.Error("renewing a session", "error", err)
		}
	}
	return user
}

func (a *Auth) Logout(token string) error { return a.db.DeleteSession(digest(token)) }

// LogoutOthers ends all sessions of the user except this one.
func (a *Auth) LogoutOthers(u *User, token string) error {
	return a.db.DeleteOtherSessions(u.Kind, u.ID, digest(token))
}

// LogoutDevice ends one session of the user.
func (a *Auth) LogoutDevice(u *User, id int64) error {
	return a.db.DeleteSessionOf(u.Kind, u.ID, id)
}

// SetStay changes whether this session outlives the browser.
func (a *Auth) SetStay(token string, stay bool) error {
	return a.db.SetSessionStays(digest(token), stay)
}

// Devices lists where the user is signed in. token tells which of them is asking.
func (a *Auth) Devices(u *User, token string) ([]Device, error) {
	sessions, err := a.db.Sessions(u.Kind, u.ID)
	if err != nil {
		return nil, err
	}
	devices := []Device{}
	for _, s := range sessions {
		if s.Finger != u.finger || expired(s) {
			continue
		}
		d := describe(s.Browser)
		d.ID, d.Since, d.Seen, d.Stays, d.Here = s.ID, s.Created, s.Seen, s.Stays, s.Token == digest(token)
		devices = append(devices, d)
	}
	return devices, nil
}

// ChangePassword is for website accounts. It ends all other sessions, as they carry the old finger.
func (a *Auth) ChangePassword(u *User, token, old, fresh string) error {
	attempt, err := a.guard.count("change " + cacheKey(u.Kind, u.ID))
	if err != nil {
		return err
	}
	account, err := a.db.Account(u.ID)
	if err != nil {
		return err
	}
	if account == nil || !a.matches(old, account.Password) {
		return Denied("The old password is wrong")
	}
	attempt.succeeded()
	account.Password = Hash(fresh)
	if err := a.db.SaveAccount(*account); err != nil {
		return err
	}
	a.Forget(u.Kind, u.ID)
	return a.db.RenewSession(digest(token), finger(account.Password), time.Now().Unix())
}

// ---------------------------------------------------------------- Current rights

func cacheKey(kind string, id int64) string { return fmt.Sprint(kind, ":", id) }

// Forget makes changes to an account count at once.
func (a *Auth) Forget(kind string, id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.cache, cacheKey(kind, id))
}

// current returns the account as it is now, or nil if it may no longer sign in.
func (a *Auth) current(kind string, id int64) *User {
	key, now := cacheKey(kind, id), time.Now()
	a.mu.Lock()
	last, cached := a.cache[key]
	a.mu.Unlock()
	if cached && now.Sub(last.at) < recheck {
		return last.user
	}
	user, err := a.lookUp(kind, id)
	if err != nil {
		if cached && now.Sub(last.at) < patience {
			return last.user
		}
		return nil
	}
	a.mu.Lock()
	a.cache[key] = known{now, user}
	a.mu.Unlock()
	return user
}

var errNoPanel = errors.New("the panel is not connected")

func (a *Auth) lookUp(kind string, id int64) (*User, error) {
	if kind == Web {
		account, err := a.db.Account(id)
		if err != nil || account == nil || !account.Active {
			return nil, err
		}
		return webUser(account), nil
	}
	d := a.panel()
	if d == nil {
		return nil, errNoPanel
	}
	p, err := d.ByID(id)
	if err != nil || p == nil || p.TOTP || !p.Admin && len(p.Rights) == 0 {
		return nil, err
	}
	return panelUser(p), nil
}
