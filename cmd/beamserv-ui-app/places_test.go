package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindsTheAddress(t *testing.T) {
	answer := `{"setup":false,"title":"Sunday Drivers"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, answer) }))
	defer server.Close()
	for _, typed := range []string{server.URL, server.URL + "/mods", strings.TrimPrefix(server.URL, "http://"), " " + server.URL + " "} {
		if found, err := find(typed); err != nil || found != (place{server.URL, "Sunday Drivers"}) {
			t.Error(typed, found, err)
		}
	}
	answer = "<!doctype html>"
	if _, err := find(server.URL); err != errOther {
		t.Error(err)
	}
	for _, typed := range []string{"", "two words", "ftp://example.com", "javascript://x"} {
		if _, err := find(typed); err != errNoAddress {
			t.Errorf("%q: %v", typed, err)
		}
	}
}

func TestOnlyTheOwnNetworkWorksWithoutHTTPS(t *testing.T) {
	for typed, want := range map[string]bool{
		"192.168.1.20:3010": true, "10.0.0.5": true, "100.100.1.1": true, "localhost:3010": true, "nas": true, "nas.local:3010": true, "[fd00::1]:3010": true,
		"beam.example.com": false, "10.example.com": false, "8.8.8.8:3010": false, "172.32.0.1": false, "[2001:db8::1]": false,
	} {
		if got := isAtHome(typed); got != want {
			t.Errorf("%s: %v", typed, got)
		}
	}
}

func TestRemembersPlaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "places.json")
	p := loadPlaces(path)
	p.use(place{"https://a", "A"})
	p.use(place{"https://b", "B"})
	p.use(place{"https://a", "A2"})
	all, last := loadPlaces(path).list()
	if fmt.Sprint(all, " ", last) != "[{https://a A2} {https://b B}] https://a" {
		t.Error(all, last)
	}
	p.forget("https://a")
	if all, last := loadPlaces(path).list(); len(all) != 1 || last != "" {
		t.Error(all, last)
	}
}
