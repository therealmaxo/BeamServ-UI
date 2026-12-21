package main

import (
	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/source"
)

// What to enter in the forms of BeamServ-UI. The page shows it, and the demo has most of it already.
type settings struct {
	Kind     string
	Settings form.Values
}

var channelExamples = []settings{
	{"email", form.Values{"host": mailHost, "port": "587", "security": "starttls", "user": mailUser, "password": password, "from": mailUser, "to": "you@mail.example"}},
	{"discord", form.Values{"url": "https://discord.com/api/webhooks/123456789/playground"}},
	{"telegram", form.Values{"token": "123456:playground", "chat": "4711"}},
	{"ntfy", form.Values{"topic": "beamng-playground", "server": "https://ntfy.sh"}},
	{"webhook", form.Values{"url": "https://hook.example/beamng", "token": "playground"}},
}

var sourceExamples = []settings{
	{"onedrive", form.Values{"link": oneDriveLink}},
	{"googledrive", form.Values{"link": googleLink, "key": password}},
	{"dropbox", form.Values{"link": dropboxLink, "key": password, "secret": password}},
	{"nextcloud", form.Values{"link": nextcloudLink, "password": password}},
	{"webdav", form.Values{"url": webDAVLink, "user": password, "password": password}},
	{"smb", form.Values{"host": "127.0.0.1", "share": "mods", "user": password, "password": password}},
	{"folder", form.Values{"path": cloudDir}},
}

// value is one line to copy. The label is a text of BeamServ-UI, so the page can translate it.
type value struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type group struct {
	Title  string  `json:"title"`
	Icon   string  `json:"icon"`
	Values []value `json:"values"`
}

func groupsOf(examples []settings, find func(string) (form.Kind, bool)) []group {
	var all []group
	for _, e := range examples {
		kind, ok := find(e.Kind)
		if !ok {
			continue
		}
		g := group{Title: kind.Name, Icon: kind.Icon}
		for _, f := range kind.Fields {
			if v := e.Settings[f.Key]; v != "" {
				g.Values = append(g.Values, value{f.Label, shown(f, v)})
			}
		}
		all = append(all, g)
	}
	return all
}

// shown is how a choice is called in the form.
func shown(f form.Field, v string) string {
	for _, o := range f.Options {
		if o.Value == v {
			return o.Label
		}
	}
	return v
}

func allValues() map[string][]group {
	return map[string][]group{
		"setup": {
			{"New server", "rocket", []value{{"AuthKey", authKey}}},
			{"Pterodactyl", "layout-dashboard", []value{{"Address of the panel", panelURL}, {"API key", panelKey}, {"Folder of the server", panelServers[1].dir()}}},
			{"Database", "database", []value{{"Database (host:port)", "127.0.0.1:3306"}, {"Database user", "beamserv"}, {"Database password", password}, {"Name of the database", "panel"}}},
			{"Panel accounts", "users", []value{{"Owner", "boss"}, {"Panel admin", "admin"}, {"May only use the console", "helper"}, {"Has nothing to do with the server", "stranger"}, {"Two-factor authentication", "twofactor"}, {"Password", password}}},
		},
		"channels": groupsOf(channelExamples, notify.Kind),
		"sources":  groupsOf(sourceExamples, source.Kind),
	}
}
