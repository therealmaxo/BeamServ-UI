// Package node connects the website with other machines. "beamserv-ui node" runs there: the same program, but
// without a website and accounts. It looks after the game servers of its machine and does what the website asks.
package node

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

// Port is where a node listens unless it is told otherwise.
const Port = "3011"

// Access is what the website has to know to reach a node.
type Access struct {
	Addresses []string // with port. One machine often has several
	Key       string   // hex, proves that it is the website
	Print     string   // hex, SHA-256 of the certificate, proves that it is the node
}

const (
	prefix  = "BSUI1-"
	keySize = 32
)

var errCode = Refused{http.StatusBadRequest, "This code is not complete. Copy all of it"}

// Code packs the access into one line to copy.
func (a Access) Code() string {
	key, _ := hex.DecodeString(a.Key)
	print, _ := hex.DecodeString(a.Print)
	return prefix + base64.RawURLEncoding.EncodeToString(slices.Concat(key, print, []byte(strings.Join(a.Addresses, " "))))
}

// ParseCode reads a code again. Terminals like to break long lines, so spaces do not matter.
func ParseCode(code string) (Access, error) {
	code = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, code)
	packed, ok := strings.CutPrefix(code, prefix)
	raw, err := base64.RawURLEncoding.DecodeString(packed)
	if !ok || err != nil || len(raw) <= keySize+sha256.Size {
		return Access{}, errCode
	}
	a := Access{
		Key:       hex.EncodeToString(raw[:keySize]),
		Print:     hex.EncodeToString(raw[keySize : keySize+sha256.Size]),
		Addresses: strings.Fields(string(raw[keySize+sha256.Size:])),
	}
	for _, address := range a.Addresses {
		if _, _, err := net.SplitHostPort(address); err != nil {
			return Access{}, errCode
		}
	}
	if len(a.Addresses) == 0 {
		return Access{}, errCode
	}
	return a, nil
}

// inside are the names of networks that only exist within one machine.
var inside = []string{"docker", "br-", "veth", "virbr", "pterodactyl", "pelican", "cni", "flannel", "lxc"}

// addresses lists under which addresses this machine may be reached, the most likely one first.
func addresses(port string) []string {
	var hosts []string
	if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil { // sends nothing, only finds out the own address
		hosts = append(hosts, c.LocalAddr().(*net.UDPAddr).IP.String())
		c.Close()
	}
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || slices.ContainsFunc(inside, func(name string) bool { return strings.HasPrefix(i.Name, name) }) {
			continue
		}
		networks, _ := i.Addrs()
		for _, n := range networks {
			if ip, ok := n.(*net.IPNet); ok && ip.IP.IsGlobalUnicast() && (ip.IP.To4() != nil || !ip.IP.IsPrivate()) {
				hosts = append(hosts, ip.IP.String())
			}
		}
	}
	var all []string
	for _, host := range hosts {
		if address := net.JoinHostPort(host, port); !slices.Contains(all, address) && len(all) < 5 {
			all = append(all, address)
		}
	}
	return all
}
