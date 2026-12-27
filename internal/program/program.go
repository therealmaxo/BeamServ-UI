// Package program runs BeamServ-UI as a whole: the website and the game servers it manages.
package program

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/servers"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
	"github.com/therealmaxo/BeamServ-UI/internal/web"
)

type Options struct {
	Name    string // of the program file in a release
	Version string
	DataDir string
	Listen  string // address and port; empty means as in the settings
	// Ready is called as soon as the website answers. The code is empty if the setup is done.
	Ready func(listen, setupCode string)
}

// Run keeps the website running until ctx ends. It returns again = true if an update wants a new start.
func Run(ctx context.Context, o Options) (again bool, err error) {
	settings, err := config.Load(o.DataDir)
	if err != nil {
		return false, fmt.Errorf("config.json: %w", err)
	}
	settings.Listen = cmp.Or(o.Listen, settings.Listen, ":3010")
	listener, err := net.Listen("tcp", settings.Listen)
	if err != nil {
		return false, err
	}
	defer listener.Close()
	db, err := store.OpenSite(o.DataDir)
	if err != nil {
		return false, err
	}
	defer db.Close()

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	restart := func() { again = true; stop() }

	center := notify.NewCenter(db, func() notify.Look { return web.Look(db, settings.Origin) })
	manager, err := servers.Start(context.Background(), settings, db, center)
	if err != nil {
		return false, err
	}
	defer manager.Close()
	nodes := node.Start(ctx, settings, db, center)
	accounts := auth.New(db, func(name string) {
		center.Send(notify.Message{Event: notify.Guessing, Text: fmt.Sprintf("Several wrong passwords for the account %s", name)})
	})
	updates := update.NewChecker(update.Program{Name: o.Name, Version: o.Version, DataDir: o.DataDir}, db, center, manager, restart)
	updates.Others = func(ctx context.Context) { web.UpdateNodes(ctx, nodes) }
	site, err := web.New(settings, db, accounts, manager, center, updates, nodes)
	if err != nil {
		return false, err
	}
	go center.Run(ctx)
	go updates.Run(ctx)

	slog.Info("BeamServ-UI is running", "version", o.Version, "address", settings.Listen)
	if o.Ready != nil {
		o.Ready(settings.Listen, site.SetupCode())
	}
	err = answer(ctx, listener, site)
	return again, err
}

// answer serves requests until ctx ends.
func answer(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ErrorLog: slog.NewLogLogger(slog.Default().Handler(), slog.LevelDebug), ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("stopping")
	goodbye, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	server.Shutdown(goodbye)
	return nil
}
