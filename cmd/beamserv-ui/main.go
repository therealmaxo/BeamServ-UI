// BeamServ-UI manages BeamNG servers (BeamMP) in the browser.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/program"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

const name = "beamserv-ui"

var version = "dev" // set by the build

const usage = `BeamServ-UI %s
%s

  beamserv-ui [--data FOLDER] [--listen :3010]   starts the website
  beamserv-ui [--data FOLDER] passwd NAME        sets a new password for an account
  beamserv-ui update                             installs the newest version
  beamserv-ui healthy                            tells whether the website answers, for Docker
  beamserv-ui version                            shows the version
`

func main() {
	data := flag.String("data", defaultDataDir(), "folder for settings and databases")
	listen := flag.String("listen", "", "address and port, such as :3010")
	flag.Usage = func() { fmt.Fprintf(flag.CommandLine.Output(), usage, version, update.Repository) }
	flag.Parse()
	var err error
	switch flag.Arg(0) {
	case "":
		err = serve(*data, *listen)
	case "version":
		fmt.Println(version)
	case "update":
		err = installUpdate()
	case "healthy":
		err = checkHealth(*data, *listen)
	case "passwd":
		err = setPassword(*data, flag.Arg(1))
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func defaultDataDir() string {
	if dir := os.Getenv("DATA_DIR"); dir != "" {
		return dir
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(program.Folder(), "data")
	}
	return "data"
}

func serve(dataDir, listen string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	again, err := program.Run(ctx, program.Options{Name: name, Version: version, DataDir: dataDir, Listen: listen, Ready: showSetup})
	if err != nil || !again {
		return err
	}
	return program.StartAgain()
}

// showSetup prints the link to the setup, as long as that is not done.
func showSetup(listen, code string) {
	if code == "" {
		return
	}
	link := "http://" + reachableAt(listen) + "/#" + code
	fmt.Printf("\n  Setup:  %s\n  Code:   %s\n\n", link, code)
	if runtime.GOOS == "windows" {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Start()
	}
}

// reachableAt turns an address to listen on into one to enter in the browser.
func reachableAt(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
		if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil { // sends nothing, only finds out the own address
			host = c.LocalAddr().(*net.UDPAddr).IP.String()
			c.Close()
		}
	}
	return net.JoinHostPort(host, port)
}

func checkHealth(dataDir, listen string) error {
	settings, err := config.Load(dataDir)
	if err != nil {
		return err
	}
	if listen != "" {
		settings.Listen = listen
	}
	host, port, err := net.SplitHostPort(settings.Listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
		host = "localhost"
	}
	client := http.Client{Timeout: 5 * time.Second}
	answer, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return errors.New(answer.Status)
	}
	return nil
}

// installUpdate is also what the systemd unit beamserv-ui-update runs.
func installUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	installed, err := update.Program{Name: name, Version: version}.Update(ctx, update.GitHub)
	if err != nil {
		return err
	}
	if installed == "" {
		fmt.Println("This is the newest version already.")
		return nil
	}
	fmt.Println("Installed", installed)
	return nil
}

func setPassword(dataDir, name string) error {
	if _, err := os.Stat(filepath.Join(dataDir, store.SiteFile)); err != nil {
		return errors.New("there is no database in this folder, use --data to name the right one")
	}
	db, err := store.OpenSite(dataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	account, err := db.AccountByName(name)
	if err != nil {
		return err
	}
	if account == nil {
		return errors.New("there is no such account")
	}
	password, err := askPassword()
	if err != nil {
		return err
	}
	account.Password, account.Active = auth.Hash(password), true
	if err := db.SaveAccount(*account); err != nil {
		return err
	}
	fmt.Println("Changed.")
	return nil
}
