// BeamServ-UI manages BeamNG servers (BeamMP) in the browser.
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/node"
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
  beamserv-ui [--data FOLDER] [--listen :3011] node
                                                 runs without a website, for one on another machine
  beamserv-ui [--data FOLDER] node code [ADDRESS]
                                                 shows the code that connects it with the website
  beamserv-ui update                             installs the newest version
  beamserv-ui healthy                            tells whether the website answers, for Docker
  beamserv-ui version                            shows the version
`

func main() {
	data := flag.String("data", defaultDataDir(), "folder for settings and databases")
	listen := flag.String("listen", "", "address and port, such as :3010")
	flag.Usage = func() { fmt.Fprintf(flag.CommandLine.Output(), usage, version, update.Repository) }
	flag.Parse()
	self := update.Program{Name: name, Version: version, DataDir: *data}
	if self.Way() == update.ByDocker {
		if newer := self.Kept(); newer != "" {
			slog.Warn("the version in the data folder does not start", "error", program.HandOver(newer))
		}
	}
	var err error
	switch flag.Arg(0) {
	case "":
		err = serve(*data, *listen)
	case "node":
		err = serveNode(*data, *listen, flag.Arg(1), flag.Arg(2))
	case "version":
		fmt.Println(version)
	case "update":
		err = installUpdate(self)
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

func serveNode(dataDir, listen, order, address string) error {
	switch order {
	case "":
	case "code":
		code, err := program.NodeCode(dataDir, listen, address)
		if err == nil {
			fmt.Println(code)
		}
		return err
	default:
		return errors.New("unknown command")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	again, err := program.RunNode(ctx, program.Options{Name: name, Version: version, DataDir: dataDir, Listen: listen, Ready: showCode})
	if err != nil || !again {
		return err
	}
	return program.StartAgain()
}

// showCode prints the code, but only for somebody who is there. It must not end up in a log.
func showCode(_, code string) {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Printf("\n  Code:   %s\n\n", code)
	}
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
	// Nobody but this machine is asked, so the certificate of a node does not matter
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	answer, err := client.Get(healthAddress("http", cmp.Or(listen, settings.Listen, ":3010")))
	if err != nil || answer.StatusCode == http.StatusBadRequest { // how a node answers to that
		answer, err = client.Get(healthAddress("https", cmp.Or(listen, settings.Listen, ":"+node.Port)))
	}
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return errors.New(answer.Status)
	}
	return nil
}

func healthAddress(scheme, listen string) string {
	host, port, _ := net.SplitHostPort(listen)
	if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
		host = "localhost"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/healthz"
}

// installUpdate is also what the systemd unit beamserv-ui-update runs.
func installUpdate(self update.Program) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	progress, end := update.Publish()
	err := self.Update(ctx, update.GitHub, progress)
	end(err)
	if err == update.ErrNewest {
		fmt.Println("This is the newest version already.")
		return nil
	}
	if err == nil {
		fmt.Println("Installed. It runs after the next start.")
	}
	return err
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
