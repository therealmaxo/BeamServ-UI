// The playground: BeamServ-UI with everything it talks to, but nothing of it is real. See playground/README.md.
//
// BeamServ-UI itself runs here as it is. It reaches the internet through a proxy of the playground (proxy.go),
// which plays Discord, Google Drive, the Pterodactyl panel and so on.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	appsDir  = "/apps"                // builds of the apps, if there are any
	programs = "/usr/lib/playground/" // BeamServ-UI in this version and in a later one
	password = "playground"           // for everything
	authKey  = "11111111-2222-3333-4444-555555555555"
)

var version = "dev" // of BeamServ-UI, set by the build

func main() {
	for _, folder := range []string{cloudDir, "/data/cache"} {
		must(os.MkdirAll(folder, 0o777))
	}
	fillCloud()
	in := &inbox{}
	cloud := newCloud()
	releases := &releases{}
	panel := startPanel()
	network := newNetwork(map[string]http.Handler{
		"discord.com":        discord(in),
		"api.telegram.org":   telegram(in),
		"ntfy.sh":            ntfy(in),
		"hook.example":       webhook(in),
		"panel.example":      panel,
		"github.com":         releases,
		"api.github.com":     releases,
		"cloud.example":      cloud.online(cloud.nextcloud()),
		"dav.example":        cloud.online(cloud.webDAV()),
		"www.googleapis.com": cloud.online(cloud.google()),

		"api.dropboxapi.com":              cloud.online(cloud.dropbox()),
		"content.dropboxapi.com":          cloud.online(cloud.dropbox()),
		"api-badgerp.svc.ms":              cloud.online(cloud.oneDrive()),
		"my.microsoftpersonalcontent.com": cloud.online(cloud.oneDrive()),
	})
	startMail(in, network.certificate)
	startDatabase()
	startNetworkDrive()
	go addPlayers()

	setup := newInstance("setup", "3021")
	demo := newInstance("demo", "3022")
	go setup.run()
	go demo.run()
	go prepareDemo(demo)

	stage := &stage{in, cloud, releases, setup, demo}
	slog.Info("the playground is open", "port", 3020)
	must(http.ListenAndServe(":3020", stage.routes()))
}

func must(err error) {
	if err != nil {
		slog.Error("the playground cannot go on", "error", err)
		os.Exit(1)
	}
}

// keepRunning starts a program of the system again whenever it ends.
func keepRunning(name string, args ...string) {
	go func() {
		for {
			out, err := exec.Command(name, args...).CombinedOutput()
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			slog.Warn(filepath.Base(name)+" has ended", "error", err, "last", lines[len(lines)-1])
			pause(5)
		}
	}()
}
