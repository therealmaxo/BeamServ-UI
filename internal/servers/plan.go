package servers

import (
	"cmp"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
	"github.com/therealmaxo/BeamServ-UI/internal/pterodactyl"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Plan describes a server that is to be added.
type Plan struct {
	Kind      string
	Dir       string // empty: BeamServ-UI picks one, only for self-run servers
	Panel     config.Panel
	Options   game.Options // only for self-run servers
	GameOwner string       // player who becomes owner in the game
	Restart   bool         // load new plugins right away
}

var authKey = regexp.MustCompile(`^[\w-]{10,60}$`)

// Check finds out whether the plan can work, before anything is changed.
func (p Plan) Check() error {
	switch p.Kind {
	case config.Local:
		if err := game.Supported(); err != nil {
			return err
		}
		if p.Dir != "" && !filepath.IsAbs(p.Dir) {
			return errors.New("Enter the full path of the folder")
		}
		if _, err := os.Stat(filepath.Join(p.Dir, game.ConfigFile)); p.Dir != "" && err == nil {
			return nil // has settings already
		}
		if !authKey.MatchString(p.Options.AuthKey) {
			return errors.New("The AuthKey does not look right")
		}
		return nil
	case config.Pterodactyl:
		if _, err := CheckFolder(p.Dir); err != nil {
			return err
		}
		_, err := pterodactyl.NewClient(p.Panel).Power()
		return err
	}
	return errors.New("Unknown kind of server")
}

// install returns whether a running server has to restart because of it.
func (p Plan) install(ctx context.Context, c config.Server, progress game.Progress) (restart bool, err error) {
	if c.Kind == config.Local {
		return false, game.InstallLocal(ctx, c.Dir, p.Options, progress)
	}
	if isFresh(c.Dir) {
		if err := os.MkdirAll(c.ModDir(), 0o755); err != nil {
			return false, errReadOnly
		}
	}
	client := pterodactyl.NewClient(c.Panel)
	if game.CheckPlugins(client) == (game.Plugins{Cobalt: true, CEI: true, Bridge: true}) {
		return false, nil
	}
	return true, game.InstallPlugins(ctx, client, c.ModDir(), progress)
}

// remember stores what the server needs to know at its first start.
func (p Plan) remember(dataDir string) error {
	db, err := store.OpenServer(dataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	return errors.Join(
		db.Set(settingName, cmp.Or(p.Options.Name, nameIn(p.Dir))),
		db.Set(settingGameOwner, p.GameOwner),
		db.Set(settingRunning, p.Kind == config.Local),
	)
}

var errReadOnly = errors.New("BeamServ-UI may not write into this folder. It has to run as the user the folder belongs to")

// CheckFolder looks whether the folder belongs to a server and is writable. It returns how many mods are in it.
func CheckFolder(dir string) (modCount int, err error) {
	if !filepath.IsAbs(dir) {
		return 0, errors.New("Enter the full path of the folder")
	}
	modDir := config.Server{Dir: dir}.ModDir()
	if isFresh(dir) {
		modDir = dir // the folder for mods gets created later
	}
	entries, err := os.ReadDir(modDir)
	if errors.Is(err, os.ErrPermission) {
		return 0, errors.New("No permission to read the folder")
	}
	if err != nil {
		return 0, errors.New("There is no folder Resources/Client in it")
	}
	test := filepath.Join(modDir, ".beamserv-test")
	if os.WriteFile(test, nil, 0o600) != nil {
		return 0, errReadOnly
	}
	os.Remove(test)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".zip") {
			modCount++
		}
	}
	return modCount, nil
}

const firstPort = 30814

// FreePort suggests a port for another server on this machine.
func FreePort() int {
	for port := firstPort; port < firstPort+100; port++ {
		address := ":" + strconv.Itoa(port)
		tcp, err := net.Listen("tcp", address)
		if err != nil {
			continue
		}
		tcp.Close()
		udp, err := net.ListenPacket("udp", address)
		if err != nil {
			continue
		}
		udp.Close()
		return port
	}
	return firstPort
}
