package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"path/filepath"
	"time"
)

var panelDatabase = object{"host": "127.0.0.1", "user": "beamserv", "pass": password, "name": "panel"}

// visitor talks to a BeamServ-UI the way the website does.
type visitor struct {
	at   string
	http *http.Client
}

func visit(i *instance) *visitor {
	jar, _ := cookiejar.New(nil)
	return &visitor{i.address(), &http.Client{Jar: jar, Timeout: 2 * time.Minute}}
}

func (v *visitor) call(method, path string, body, into any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, v.at+"/api/"+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("X-App", "1")
	req.Header.Set("Origin", v.at)
	req.Header.Set("Content-Type", "application/json")
	res, err := v.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %d %s", path, res.StatusCode, answer)
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(answer, into)
}

func (v *visitor) signIn(name, password string) error {
	return v.call("POST", "login", object{"name": name, "password": password}, nil)
}

// prepareDemo sets up the demo whenever it is empty.
func prepareDemo(demo *instance) {
	for ; ; pause(2) {
		if !demo.running() || demo.code() == "" {
			continue
		}
		if err := furnish(demo); err != nil {
			slog.Error("preparing the demo", "error", err)
			pause(10)
			continue
		}
		slog.Info("the demo is ready")
	}
}

func furnish(demo *instance) error {
	v, code, panel := visit(demo), demo.code(), panelServers[0]
	if !panel.ready() {
		return errors.New("the panel is still downloading its server")
	}
	input := object{
		"code": code, "name": "owner", "password": password, "title": "Playground", "language": "en",
		"server": object{
			"kind": "pterodactyl", "dir": panel.dir(), "panel": object{"url": panelURL, "key": panelKey, "server": panel.uuid},
			"database": panelDatabase, "gameOwner": "Maxine", "restart": true,
		},
	}
	if err := v.call("POST", "setup/finish", input, nil); err != nil {
		return err
	}
	if err := v.wait("POST", "setup/progress", object{"code": code}); err != nil {
		return err
	}
	if err := v.signIn("owner", password); err != nil {
		return err
	}
	steps := []func() error{v.addServer, v.addMods, v.addAccounts, v.addChannels, v.addCloud}
	var all error
	for _, step := range steps {
		all = errors.Join(all, step())
	}
	if all != nil { // the demo is still good to use
		slog.Warn("parts of the demo are missing", "error", all)
	}
	return nil
}

// wait asks until an installation is done.
func (v *visitor) wait(method, path string, body any) error {
	for range 180 {
		var state struct {
			Done  bool
			Error string
		}
		switch err := v.call(method, path, body, &state); {
		case err != nil:
			return err
		case state.Error != "":
			return errors.New(state.Error)
		case state.Done:
			return nil
		}
		pause(1)
	}
	return errors.New("the installation takes too long")
}

func (v *visitor) server(name string) (id string, err error) {
	var all []struct{ ID, Name string }
	if err := v.call("GET", "servers", nil, &all); err != nil {
		return "", err
	}
	for _, s := range all {
		if s.Name == name {
			return s.ID, nil
		}
	}
	return "", errors.New("there is no server " + name)
}

func (v *visitor) addMods() error {
	id, err := v.server("Sunday Drivers")
	if err != nil {
		return err
	}
	if err := fillMods(filepath.Join("/data/demo/servers", id, "game/Resources/Client")); err != nil {
		return err
	}
	return v.call("POST", "servers/"+id+"/mods/reload", object{}, nil)
}

func (v *visitor) addServer() error {
	server := object{"kind": "local", "gameOwner": "Maxine", "restart": true, "options": object{
		"name": "Sunday Drivers", "authKey": authKey, "map": "/levels/gridmap_v2/info.json", "port": 30821, "maxPlayers": 10, "maxCars": 3, "private": true}}
	if err := v.call("POST", "adding/start", server, nil); err != nil {
		return err
	}
	return v.wait("GET", "adding/progress", nil)
}

func (v *visitor) addAccounts() error {
	id, err := v.server("Sunday Drivers")
	if err != nil {
		return err
	}
	rights := object{id: []string{"players", "upload", "download"}}
	return v.call("POST", "accounts", object{"name": "friend", "password": password, "active": true, "rights": rights}, nil)
}

func (v *visitor) addChannels() error {
	var known struct{ Events []struct{ ID string } }
	if err := v.call("GET", "channels", nil, &known); err != nil {
		return err
	}
	events := []string{}
	for _, e := range known.Events {
		events = append(events, e.ID)
	}
	var all error
	for _, c := range channelExamples {
		body := object{"kind": c.Kind, "name": "", "enabled": true, "events": events, "servers": []string{}, "settings": c.Settings}
		all = errors.Join(all, v.call("POST", "channels", body, nil))
	}
	return all
}

func (v *visitor) addCloud() error {
	id, err := v.server("Sunday Drivers")
	if err != nil {
		return err
	}
	return v.call("POST", "servers/"+id+"/sources", object{"kind": "onedrive", "name": "", "enabled": true, "settings": object{"link": oneDriveLink}}, nil)
}
