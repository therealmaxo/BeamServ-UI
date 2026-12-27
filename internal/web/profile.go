package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"unicode/utf8"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func (s *Site) hello(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, map[string]any{"setup": false, "title": s.title()})
}

// account is what the website knows about the person who is signed in.
type account struct {
	Name   string              `json:"name"`
	Kind   string              `json:"kind"`
	Owner  bool                `json:"owner"`
	Rights map[string][]string `json:"rights"`
	Prefs  json.RawMessage     `json:"prefs"`
	Title  string              `json:"title"`
	Panel  bool                `json:"panel"`            // panel accounts can sign in
	Update string              `json:"update,omitempty"` // a newer version, only for owners
	Maps   []string            `json:"maps"`             // that have a picture
}

func (s *Site) accountOf(u *auth.User) (account, error) {
	prefs, err := s.db.Prefs(u.Kind, u.ID)
	if err != nil {
		return account{}, err
	}
	a := account{Name: u.Name, Kind: u.Kind, Owner: u.Owner, Rights: u.Rights, Prefs: prefs, Title: s.title(), Panel: s.auth.HasPanel(), Maps: assets.mapPictures()}
	if status := s.updates.Status(); u.Owner && status.Available {
		a.Update = status.Latest
	}
	return a, nil
}

func cut(s string, length int) string {
	if r := []rune(s); len(r) > length {
		return string(r[:length])
	}
	return s
}

func (s *Site) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name, Password string
		Stay, App      bool
	}
	if err := readJSON(w, r, &input); err != nil {
		refuse(w, err)
		return
	}
	browser := cut(r.UserAgent(), 300)
	if input.App {
		browser += " " + auth.AppMark
	}
	name := cut(input.Name, 191)
	user, token, err := s.auth.Login(auth.SignIn{
		Name: name, Password: cut(input.Password, 200), Stay: input.Stay,
		Device: s.cookie(r, deviceCookie), Browser: browser,
	})
	var denied auth.Denied
	var wait auth.Wait
	switch {
	case errors.As(err, &wait):
		refuse(w, refusal{429, wait.Error()})
		return
	case errors.As(err, &denied):
		s.audit(control.ReplaceAllString(cut(name, 40), ""), "Sign-in refused", denied.Error(), false)
		refuse(w, refusal{401, denied.Error()})
		return
	case err != nil:
		refuse(w, err)
		return
	}
	me, err := s.accountOf(user)
	if err != nil {
		refuse(w, err)
		return
	}
	s.audit(user.Name, "Signed in", "", true)
	s.setSession(w, r, token, input.Stay)
	s.setCookie(w, r, deviceCookie, s.auth.DeviceCookie(name), 365)
	reply(w, http.StatusOK, me)
}

// audit writes to the log what concerns the website and not a single server.
func (s *Site) audit(user, action, detail string, ok bool) {
	s.db.Audit(store.AuditEntry{User: user, Action: action, Detail: detail, OK: ok})
}

func (s *Site) logout(r *request) (any, error) {
	s.clearCookie(r.w, r.Request, sessionCookie)
	return nil, s.auth.Logout(s.token(r.Request))
}

func (s *Site) me(r *request) (any, error) { return s.accountOf(r.user) }

func (s *Site) listDevices(r *request) (any, error) {
	return s.auth.Devices(r.user, s.token(r.Request))
}

func (s *Site) signOutDevice(r *request) (any, error) {
	return nil, s.auth.LogoutDevice(r.user, r.id())
}

func (s *Site) saveStay(r *request) (any, error) {
	var input struct{ Stay bool }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	token := s.token(r.Request)
	s.setSession(r.w, r.Request, token, input.Stay)
	return nil, s.auth.SetStay(token, input.Stay)
}

var preferences = map[string]check{
	"accent":   matching(regexp.MustCompile(`^#[0-9a-f]{6}$`), "Invalid colour"),
	"tone":     oneOf("black", "graphite", "warm", "night"),
	"corners":  oneOf("round", "sharp"),
	"motion":   oneOf("full", "calm", "none"),
	"language": oneOf(append(i18n.Languages(), "auto")...),
	"start":    word,
}

func (s *Site) saveProfile(r *request) (any, error) {
	var input map[string]string
	if err := r.read(&input); err != nil {
		return nil, err
	}
	for key, value := range input {
		c, known := preferences[key]
		if !known {
			return nil, invalid("Unknown setting")
		}
		if _, err := c(value); err != nil {
			return nil, err
		}
	}
	return nil, s.db.SavePrefs(r.user.Kind, r.user.ID, input)
}

func checkPassword(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < auth.MinPassword:
		return invalid("The password needs at least 10 characters")
	case n > 200:
		return invalid("The text is too long")
	}
	return nil
}

func (s *Site) savePassword(r *request) (any, error) {
	var input struct{ Old, Password string }
	if err := r.read(&input); err != nil {
		return nil, err
	}
	if r.user.Kind != auth.Web {
		return nil, invalid("You change this password in the Pterodactyl panel")
	}
	if err := checkPassword(input.Password); err != nil {
		return nil, err
	}
	err := s.auth.ChangePassword(r.user, s.token(r.Request), cut(input.Old, 200), input.Password)
	var denied auth.Denied
	var wait auth.Wait
	switch {
	case errors.As(err, &wait):
		return nil, refusal{429, wait.Error()}
	case errors.As(err, &denied):
		return nil, refusal{403, denied.Error()}
	case err != nil:
		return nil, err
	}
	s.audit(r.user.Name, "Password changed", "", true)
	return nil, nil
}

func (s *Site) signOutOthers(r *request) (any, error) {
	return nil, s.auth.LogoutOthers(r.user, s.token(r.Request))
}
