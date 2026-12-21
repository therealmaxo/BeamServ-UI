package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func pause(seconds int) { time.Sleep(time.Duration(seconds) * time.Second) }

//go:embed panel.sql
var panelSQL string

// startDatabase offers the database of the Pterodactyl panel. It starts with the same accounts every time.
func startDatabase() {
	const folder = "/data/mysql"
	if _, err := os.Stat(folder); err != nil {
		out, err := exec.Command("mariadb-install-db", "--user=mysql", "--datadir="+folder, "--skip-test-db").CombinedOutput()
		if err != nil {
			must(fmt.Errorf("mariadb-install-db: %w %s", err, out))
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 8)
	must(err)
	must(os.WriteFile("/run/panel.sql", []byte(strings.ReplaceAll(panelSQL, "PASSWORD", string(hash))), 0o644))
	must(os.MkdirAll("/run/mysqld", 0o755))
	must(exec.Command("chown", "mysql:", "/run/mysqld").Run())
	keepRunning("mariadbd", "--no-defaults", "--user=mysql", "--datadir="+folder, "--socket=/run/mysqld/mysqld.sock", "--bind-address=127.0.0.1",
		"--init-file=/run/panel.sql", "--performance-schema=off", "--innodb-buffer-pool-size=16M", "--key-buffer-size=1M", "--max-connections=20")
}

func addNetworkUser() {
	exec.Command("useradd", "--no-create-home", password).Run() // it exists already after a restart
	cmd := exec.Command("smbpasswd", "-s", "-a", password)
	cmd.Stdin = strings.NewReader(password + "\n" + password + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		must(fmt.Errorf("smbpasswd: %w %s", err, out))
	}
}
