package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// setup is for the first start. It asks for a code that only the console and the installer show.
// Otherwise the first stranger who finds the website could take it over.
type setup struct {
	site     *Site
	code     string
	failures *rate.Limiter // wrong codes, all visitors together
	routes   *http.ServeMux
	install  installation
}

type setupInput struct {
	Code     string
	Server   serverInput
	Name     string
	Password string
	Title    string
	Language string
}

func newSetup(s *Site) (*setup, error) {
	u := &setup{site: s, failures: rate.NewLimiter(rate.Every(6*time.Second), 10), routes: http.NewServeMux()}
	if !s.config.Ready() {
		var err error
		if u.code, err = loadCode(u.codeFile()); err != nil {
			return nil, err
		}
	}
	u.routes.HandleFunc("GET /api/hello", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, map[string]bool{"setup": true})
	})
	u.handle("defaults", func(setupInput) (any, error) { return defaults(), nil })
	u.handle("panel", func(in setupInput) (any, error) { return s.panelServers(in.Server) })
	u.handle("folder", func(in setupInput) (any, error) { return s.checkFolder(in.Server) })
	u.handle("find", func(in setupInput) (any, error) { return s.findFolders(in.Server) })
	u.handle("browse", func(in setupInput) (any, error) { return browse(in.Server) })
	u.handle("database", func(in setupInput) (any, error) { return nil, s.checkDatabase(in.Server) })
	u.handle("finish", u.finish)
	u.handle("progress", func(setupInput) (any, error) { return u.install.progress(), nil })
	u.routes.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { refuse(w, refusal{428, "Not set up yet"}) })
	return u, nil
}

func (u *setup) codeFile() string { return filepath.Join(u.site.config.DataDir, "setup-code") }

const codeLength = 8

// loadCode keeps the code of an earlier start, as the installer may have shown it already.
func loadCode(file string) (string, error) {
	if raw, err := os.ReadFile(file); err == nil && len(strings.TrimSpace(string(raw))) == codeLength {
		return strings.TrimSpace(string(raw)), nil
	}
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	code := make([]byte, codeLength)
	rand.Read(code)
	for i := range code {
		code[i] = letters[int(code[i])%len(letters)]
	}
	return string(code), os.WriteFile(file, append(code, '\n'), 0o600)
}

func (u *setup) check(code string) error {
	if u.code == "" {
		return errNotFound
	}
	if u.failures.Tokens() < 1 {
		return refusal{429, "Too many attempts. Wait a minute"}
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(code))), []byte(u.code)) != 1 {
		u.failures.Allow()
		return refusal{401, "The setup code is wrong"}
	}
	return nil
}

func (u *setup) handle(step string, do func(setupInput) (any, error)) {
	u.routes.HandleFunc("POST /api/setup/"+step, func(w http.ResponseWriter, r *http.Request) {
		answer, err := u.answer(step, do, w, r)
		if err != nil {
			refuse(w, err)
			return
		}
		if answer == nil {
			answer = struct{}{}
		}
		reply(w, http.StatusOK, answer)
	})
}

func (u *setup) answer(step string, do func(setupInput) (any, error), w http.ResponseWriter, r *http.Request) (any, error) {
	if u.site.config.Ready() && step != "progress" {
		return nil, errNotFound
	}
	var in setupInput
	if err := readJSON(w, r, &in); err != nil {
		return nil, err
	}
	if err := u.check(in.Code); err != nil {
		return nil, err
	}
	return do(in)
}

// finish checks everything and installs the first server in the background.
func (u *setup) finish(in setupInput) (any, error) {
	s := u.site
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	if len(name) < 3 {
		return nil, invalid("The name needs at least 3 characters")
	}
	if err := checkPassword(in.Password); err != nil {
		return nil, err
	}
	title, err := cleanText(in.Title, 60)
	if err != nil {
		return nil, err
	}
	if !i18n.Known(in.Language) {
		in.Language = i18n.English
	}
	plan, err := s.planOf(in.Server)
	if err != nil {
		return nil, err
	}
	if in.Server.Database.Host != "" {
		if err := s.checkDatabase(in.Server); err != nil {
			return nil, err
		}
	}
	return nil, u.install.start(func(ctx context.Context, progress game.Progress) (*servers.Server, error) {
		account, err := u.createOwner(name, in.Password)
		if err != nil {
			return nil, err
		}
		if err := s.db.Set(settingTitle, title); err != nil {
			return nil, err
		}
		if err := s.db.Set(settingLanguage, in.Language); err != nil {
			return nil, err
		}
		server, err := s.servers.Add(ctx, plan, progress)
		if server == nil { // the next attempt may use another name
			s.db.DeleteAccount(account)
			return nil, err
		}
		os.Remove(u.codeFile())
		return server, s.useDatabase(in.Server.Database)
	})
}

func (u *setup) createOwner(name, password string) (id int64, err error) {
	db := u.site.db
	a, err := db.AccountByName(name)
	if err != nil {
		return 0, err
	}
	if a == nil {
		a = &store.Account{Name: name, CreatedBy: "Setup"}
	}
	a.Password, a.Owner, a.Active = auth.Hash(password), true, true
	if err := db.SaveAccount(*a); err != nil {
		return 0, err
	}
	if a, err = db.AccountByName(name); err != nil {
		return 0, err
	}
	return a.ID, nil
}
