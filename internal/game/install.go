package game

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Options describe a new server.
type Options struct {
	Name       string `json:"name"`
	AuthKey    string `json:"authKey"`
	Map        string `json:"map"`
	Port       int    `json:"port"`
	MaxPlayers int    `json:"maxPlayers"`
	MaxCars    int    `json:"maxCars"`
	Private    bool   `json:"private"`
}

// ConfigFile holds the settings of the BeamMP server.
const ConfigFile = "ServerConfig.toml"

const configTemplate = `# Settings of the BeamMP server, created by BeamServ-UI.
# Get the AuthKey from https://keymaster.beammp.com
[General]
Name = %s
Description = "BeamMP"
AuthKey = %s
Map = %s
Port = %d
MaxPlayers = %d
MaxCars = %d
Private = %t
AllowGuests = false
LogChat = false
Debug = false
Tags = "Freeroam"
ResourceFolder = "Resources"
InformationPacket = true

[Misc]
ImScaredOfUpdates = true
UpdateReminderTime = "30d"
`

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ").Replace(s) + `"`
}

// InstallLocal sets up a complete server. Whatever is already there stays as it is.
func InstallLocal(ctx context.Context, dir string, o Options, progress Progress) error {
	modDir := filepath.Join(dir, "Resources", "Client")
	if os.MkdirAll(modDir, 0o755) != nil {
		return errors.New("The server folder cannot be created")
	}
	if !exists(filepath.Join(dir, Binary())) {
		if err := InstallServer(ctx, dir, progress); err != nil {
			return err
		}
	}
	if _, err := InstalledVersion(ctx, dir); err != nil {
		return err
	}
	if file := filepath.Join(dir, ConfigFile); !exists(file) {
		content := fmt.Sprintf(configTemplate, quote(o.Name), quote(o.AuthKey), quote(o.Map), o.Port, o.MaxPlayers, o.MaxCars, o.Private)
		if os.WriteFile(file, []byte(content), 0o600) != nil {
			return errors.New("ServerConfig.toml cannot be written")
		}
	}
	return InstallPlugins(ctx, NewLocal(dir, nil), modDir, progress)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
