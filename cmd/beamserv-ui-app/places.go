package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// place is a BeamServ-UI that was used before.
type place struct {
	Address string `json:"address"`
	Name    string `json:"name"`
}

// places remembers them in a file.
type places struct {
	path string
	mu   sync.Mutex
	data struct {
		Places []place `json:"places"`
		Last   string  `json:"last"`
	}
}

func loadPlaces(path string) *places {
	p := &places{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &p.data); err != nil {
			slog.Warn("places.json is damaged", "error", err)
		}
	}
	return p
}

func (p *places) list() (all []place, last string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]place{}, p.data.Places...), p.data.Last
}

func (p *places) change(edit func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	edit()
	raw, err := json.Marshal(p.data)
	if err == nil {
		err = os.WriteFile(p.path, raw, 0o600)
	}
	if err != nil {
		slog.Error("saving places.json", "error", err)
	}
}

func (p *places) without(address string) []place {
	return slices.DeleteFunc(p.data.Places, func(x place) bool { return x.Address == address })
}

// use puts a place on top of the list. The app opens it by itself next time.
func (p *places) use(x place) {
	p.change(func() {
		p.data.Places = append([]place{x}, p.without(x.Address)...)
		p.data.Last = x.Address
	})
}

func (p *places) useHere() { p.change(func() { p.data.Last = here }) }

func (p *places) forget(address string) {
	p.change(func() {
		p.data.Places = p.without(address)
		if p.data.Last == address {
			p.data.Last = ""
		}
	})
}

var (
	errNoAddress   = errors.New("This is not an address")
	errUnreachable = errors.New("Not reachable")
	errNoHTTPS     = errors.New("This address does not answer over HTTPS. Type http:// in front of it if you want to use it without encryption.")
	errOther       = errors.New("There is no BeamServ-UI at this address")
)

// find turns what somebody typed into the address of a BeamServ-UI. The app for Android does the same in Greeting.java.
func find(typed string) (place, error) {
	typed = strings.TrimSpace(typed)
	if strings.Contains(typed, "://") {
		return greet(typed)
	}
	found, err := greet("https://" + typed)
	if err != errUnreachable {
		return found, err
	}
	if !isAtHome(typed) {
		return place{}, errNoHTTPS // passwords must not travel through the internet in the open without anybody noticing
	}
	return greet("http://" + typed)
}

var nameAtHome = regexp.MustCompile(`^[^.]+$|\.(local|lan|home|internal|arpa|box)$`)

// isAtHome tells whether an address without a scheme lies in the own network, where hardly anybody uses HTTPS.
func isAtHome(typed string) bool {
	u, err := url.Parse("http://" + typed)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil {
		return nameAtHome.MatchString(u.Hostname())
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || carrierNet.Contains(ip)
}

var carrierNet = netip.MustParsePrefix("100.64.0.0/10") // used by Tailscale

// greet asks the BeamServ-UI at this address who it is. Only scheme, name and port of the address count.
func greet(address string) (place, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
		return place{}, errNoAddress
	}
	address = u.Scheme + "://" + strings.ToLower(u.Host)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", address+"/api/hello", nil)
	if err != nil {
		return place{}, errNoAddress
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Info("no answer", "address", address, "error", err)
		return place{}, errUnreachable
	}
	defer res.Body.Close()
	var hello struct {
		Setup *bool
		Title string
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&hello) != nil || hello.Setup == nil {
		return place{}, errOther
	}
	return place{address, hello.Title}, nil
}
