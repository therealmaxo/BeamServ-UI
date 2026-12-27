package pterodactyl

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"slices"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
)

// rightFor maps a permission of the panel to the rights it gives on the website.
var rightFor = map[string][]string{
	"control.console":   {auth.Players, auth.Sky, auth.Rules, auth.Settings},
	"file.create":       {auth.Upload},
	"file.delete":       {auth.Delete},
	"file.read-content": {auth.Download},
	"control.start":     {auth.Start},
	"control.stop":      {auth.Stop},
	"control.restart":   {auth.Restart},
	"user.create":       {auth.Accounts},
}

// Accounts reads the accounts from the database of the panel. It is an auth.Directory.
type Accounts struct {
	db      *sql.DB
	servers func() []config.Server
}

// OpenAccounts prepares the access. servers returns the currently managed servers.
func OpenAccounts(d config.Database, servers func() []config.Server) (*Accounts, error) {
	c := mysql.NewConfig()
	c.Net, c.Addr, c.User, c.Passwd, c.DBName = "tcp", d.Host, d.User, d.Pass, d.Name
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		c.Addr = net.JoinHostPort(c.Addr, "3306")
	}
	c.Timeout, c.ReadTimeout, c.WriteTimeout = 5*time.Second, 8*time.Second, 8*time.Second
	c.Logger = log.New(io.Discard, "", 0) // the sign-in reports errors itself
	connector, err := mysql.NewConnector(c)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(3)
	db.SetConnMaxIdleTime(30 * time.Second)
	return &Accounts{db, servers}, nil
}

func (a *Accounts) Close() error { return a.db.Close() }

// Test checks whether the login works and the database knows the server.
func (a *Accounts) Test(serverUUID string) error {
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM servers WHERE uuid=?", serverUUID).Scan(&n); err != nil {
		slog.Warn("panel database", "error", err)
		return errors.New("The Pterodactyl database is not reachable or the login is wrong")
	}
	if n == 0 {
		return errors.New("The server is not in this Pterodactyl database")
	}
	return nil
}

func (a *Accounts) ByLogin(nameOrEmail string) (*auth.PanelUser, error) {
	return a.find("username=? OR email=?", nameOrEmail, nameOrEmail)
}

func (a *Accounts) ByID(id int64) (*auth.PanelUser, error) { return a.find("id=?", id) }

func (a *Accounts) find(where string, args ...any) (*auth.PanelUser, error) {
	u := auth.PanelUser{Rights: map[string][]string{}}
	err := a.db.QueryRow("SELECT id, username, password, root_admin, use_totp FROM users WHERE "+where+" LIMIT 1", args...).
		Scan(&u.ID, &u.Name, &u.Password, &u.Admin, &u.TOTP)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, s := range a.servers() {
		if s.Kind != config.Pterodactyl {
			continue
		}
		rights, err := a.rights(u.ID, s.Panel.Server)
		if err != nil {
			return nil, err
		}
		if len(rights) > 0 {
			u.Rights[s.ID] = rights
		}
	}
	return &u, nil
}

// rights returns what the account may do on one server: everything as its owner, or what it was given.
func (a *Accounts) rights(user int64, serverUUID string) ([]string, error) {
	var owner int64
	var granted sql.NullString
	err := a.db.QueryRow(`SELECT s.owner_id, (SELECT su.permissions FROM subusers su WHERE su.server_id=s.id AND su.user_id=? LIMIT 1)
		FROM servers s WHERE s.uuid=?`, user, serverUUID).Scan(&owner, &granted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if owner == user {
		return auth.AllRights, nil
	}
	var permissions []string
	json.Unmarshal([]byte(granted.String), &permissions)
	var rights []string
	for _, p := range permissions {
		rights = append(rights, rightFor[p]...)
	}
	slices.Sort(rights)
	return rights, nil
}
