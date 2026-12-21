package main

import (
	_ "embed"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

//go:embed players.lua
var playersLua []byte

const extensions = "Resources/Server/CobaltEssentials/extensions"

// gameFolders lists all servers that exist at the moment.
func gameFolders() []string {
	own, _ := filepath.Glob("/data/*/servers/*/game")
	panel, _ := filepath.Glob(panelDir + "/*")
	return append(own, panel...)
}

// addPlayers puts the invented players into every new server before it starts for the first time.
func addPlayers() {
	for range time.Tick(200 * time.Millisecond) {
		for _, folder := range gameFolders() {
			file := filepath.Join(folder, extensions, "ZPlayground.lua")
			if _, err := os.Stat(file); err != nil {
				os.WriteFile(file, playersLua, 0o644) // fails until Cobalt Essentials is there
			}
		}
	}
}

var someNames = []string{"Kurvenkalle", "Miss_Boost", "RallyRita", "TurboTim", "LowriderLou", "OffroadOli", "SlideSina", "VmaxVera", "GripGustav", "NitroNele"}
var someCars = []string{"etk800", "vivace", "sunburst", "covet", "bastion", "scintilla", "pickup", "pessima"}

// tellPlayers sends a line to the invented players of all servers.
func tellPlayers(line string) error {
	for _, folder := range gameFolders() {
		file, err := os.OpenFile(filepath.Join(folder, "playground-players.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		fmt.Fprintln(file, line)
		file.Close()
	}
	return nil
}

func somebodyJoins() error {
	return tellPlayers("join " + someNames[rand.IntN(len(someNames))] + " " + someCars[rand.IntN(len(someCars))])
}

func everybodyLeaves() error {
	for _, name := range append([]string{"Maxine", "Apex_Anton", "DriftDora"}, someNames...) {
		if err := tellPlayers("leave " + name); err != nil {
			return err
		}
	}
	return nil
}

// crash kills the game servers in a folder the hard way.
func crash(folder string) error {
	programs, err := filepath.Glob("/proc/[0-9]*/cwd")
	if err != nil {
		return err
	}
	for _, link := range programs {
		at, err := os.Readlink(link)
		if inside, _ := filepath.Match(folder, at); err != nil || !inside {
			continue
		}
		var id int
		fmt.Sscanf(link, "/proc/%d/cwd", &id)
		if p, err := os.FindProcess(id); err == nil {
			p.Kill()
		}
	}
	return nil
}
