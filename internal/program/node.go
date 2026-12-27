package program

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
	"github.com/therealmaxo/BeamServ-UI/internal/web"
)

// RunNode looks after the game servers of this machine for a website on another one, see package node.
// Ready gets the code for that website.
func RunNode(ctx context.Context, o Options) (again bool, err error) {
	settings, err := config.Load(o.DataDir)
	if err != nil {
		return false, fmt.Errorf("config.json: %w", err)
	}
	settings.Listen = cmp.Or(o.Listen, settings.Listen, ":"+node.Port)
	db, err := store.OpenSite(o.DataDir) // creates the folder as well
	if err != nil {
		return false, err
	}
	defer db.Close()
	identity, err := node.LoadIdentity(o.DataDir)
	if err != nil {
		return false, err
	}
	listener, err := net.Listen("tcp", settings.Listen)
	if err != nil {
		return false, err
	}
	defer listener.Close()

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	restart := func() { again = true; stop() }

	outbox := node.NewOutbox()
	manager, err := servers.Start(context.Background(), settings, db, outbox)
	if err != nil {
		return false, err
	}
	defer manager.Close()
	updates := update.NewChecker(update.Program{Name: o.Name, Version: o.Version, DataDir: o.DataDir}, db, outbox, manager, restart)

	slog.Info("The service of BeamServ-UI is running", "version", o.Version, "address", settings.Listen)
	if o.Ready != nil {
		code, err := identity.Code(settings.Listen, "")
		if err != nil {
			return false, err
		}
		o.Ready(settings.Listen, code)
	}
	err = answer(ctx, identity.Listener(listener), web.NewService(settings, db, manager, updates, identity, outbox))
	return again, err
}

// NodeCode is what the website needs to connect this machine, see node.Identity.
func NodeCode(dataDir, listen, outside string) (string, error) {
	if !node.HasIdentity(dataDir) {
		return "", errors.New("start the service first, or use --data to name its folder")
	}
	settings, err := config.Load(dataDir)
	if err != nil {
		return "", err
	}
	identity, err := node.LoadIdentity(dataDir)
	if err != nil {
		return "", err
	}
	return identity.Code(cmp.Or(listen, settings.Listen, ":"+node.Port), outside)
}
