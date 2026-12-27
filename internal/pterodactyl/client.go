// Package pterodactyl talks to a Pterodactyl panel: it controls a server and knows its accounts.
package pterodactyl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

// Client controls one server through the client API of the panel. It is a game.Server.
type Client struct {
	panel config.Panel
	http  *http.Client
}

func NewClient(p config.Panel) *Client {
	p.URL = strings.TrimRight(p.URL, "/")
	return &Client{p, &http.Client{Timeout: 25 * time.Second}}
}

var (
	errAway  = errors.New("The Pterodactyl panel is not reachable")
	errReply = errors.New("The Pterodactyl panel sent an unreadable answer")
)

func (c *Client) request(method, path, contentType string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequest(method, c.panel.URL+"/api/client"+path, body)
	if err != nil {
		return nil, errors.New("The Pterodactyl panel address is invalid")
	}
	if c.panel.Host != "" {
		req.Host = c.panel.Host
	}
	req.Header.Set("Authorization", "Bearer "+c.panel.Key)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, errAway
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, errors.New("The Pterodactyl panel rejects the key")
	case res.StatusCode == http.StatusForbidden:
		return nil, errors.New("The key lacks a permission in the Pterodactyl panel")
	case res.StatusCode == http.StatusNotFound:
		return nil, errors.New("Not found in the Pterodactyl panel")
	case res.StatusCode == http.StatusBadGateway: // the panel cannot reach the console
		return nil, game.ErrOff
	case res.StatusCode >= 400:
		return nil, fmt.Errorf("The Pterodactyl panel answers with %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, errAway
	}
	return raw, nil
}

// server sends a request about the managed server.
func (c *Client) server(method, path, contentType string, body io.Reader) ([]byte, error) {
	short, _, _ := strings.Cut(c.panel.Server, "-")
	return c.request(method, "/servers/"+url.PathEscape(short)+path, contentType, body)
}

func (c *Client) post(path string, body map[string]string) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = c.server("POST", path, "application/json", bytes.NewReader(raw))
	return err
}

type ServerName struct {
	ID   string `json:"id"` // UUID
	Name string `json:"name"`
	Node string `json:"node"` // the machine it runs on, as the panel calls it
}

const mostPages = 40 // of 50 servers each

// Servers lists what the key can see. Administrators get the servers of everybody, though the panel
// leaves those out unless asked for them.
func (c *Client) Servers() ([]ServerName, error) {
	names, err := c.serversOf("")
	if err != nil {
		return nil, err
	}
	others, _ := c.serversOf("&type=admin-all") // empty for everybody else
	for _, s := range others {
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	return names, nil
}

func (c *Client) serversOf(filter string) ([]ServerName, error) {
	names := []ServerName{}
	for page := 1; page <= mostPages; page++ {
		raw, err := c.request("GET", fmt.Sprintf("?per_page=50&page=%d%s", page, filter), "", nil)
		if err != nil {
			return nil, err
		}
		var reply struct {
			Data []struct {
				Attributes struct{ UUID, Name, Node string }
			}
			Meta struct {
				Pagination struct {
					Pages int `json:"total_pages"`
				}
			}
		}
		if json.Unmarshal(raw, &reply) != nil {
			return nil, errors.New("This is not a Pterodactyl panel")
		}
		for _, s := range reply.Data {
			names = append(names, ServerName{s.Attributes.UUID, s.Attributes.Name, s.Attributes.Node})
		}
		if page >= reply.Meta.Pagination.Pages {
			break
		}
	}
	return names, nil
}

// Node tells which machine the server runs on: its name in the panel and the address for its files.
func (c *Client) Node() (name, address string) {
	raw, err := c.server("GET", "", "", nil)
	var reply struct {
		Attributes struct {
			Node string
			SFTP struct{ IP string } `json:"sftp_details"`
		}
	}
	if err != nil || json.Unmarshal(raw, &reply) != nil {
		return "", ""
	}
	return reply.Attributes.Node, reply.Attributes.SFTP.IP
}

func (c *Client) Power() (game.Power, error) {
	raw, err := c.server("GET", "/resources", "", nil)
	if err != nil {
		return game.Power{Status: game.Unknown}, err
	}
	var reply struct {
		Attributes struct {
			State     string `json:"current_state"`
			Resources struct {
				CPU    float64 `json:"cpu_absolute"`
				Memory int64   `json:"memory_bytes"`
				Uptime int64   `json:"uptime"` // milliseconds
			}
		}
	}
	if json.Unmarshal(raw, &reply) != nil {
		return game.Power{Status: game.Unknown}, errReply
	}
	r := reply.Attributes.Resources
	return game.Power{Status: reply.Attributes.State, CPU: math.Round(r.CPU*10) / 10, Memory: r.Memory, Uptime: r.Uptime / 1000}, nil
}

func (c *Client) Signal(signal string) error {
	return c.post("/power", map[string]string{"signal": signal})
}

func (c *Client) Command(line string) error {
	return c.post("/command", map[string]string{"command": line})
}

func (c *Client) ReadFile(path string) ([]byte, error) {
	return c.server("GET", "/files/contents?file="+url.QueryEscape("/"+path), "", nil)
}

func (c *Client) WriteFile(path string, data []byte) error {
	_, err := c.server("POST", "/files/write?file="+url.QueryEscape("/"+path), "application/octet-stream", bytes.NewReader(data))
	return err
}

// Names lists the files and folders in a folder of the server with their sizes, as the panel sees them.
// Folders have the size -1.
func (c *Client) Names(dir string) (map[string]int64, error) {
	raw, err := c.server("GET", "/files/list?directory="+url.QueryEscape(dir), "", nil)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data []struct {
			Attributes struct {
				Name   string
				Size   int64
				IsFile bool `json:"is_file"`
			}
		}
	}
	if json.Unmarshal(raw, &reply) != nil {
		return nil, errReply
	}
	names := map[string]int64{}
	for _, entry := range reply.Data {
		size := entry.Attributes.Size
		if !entry.Attributes.IsFile {
			size = -1
		}
		names[entry.Attributes.Name] = size
	}
	return names, nil
}
