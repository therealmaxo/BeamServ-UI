package node

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Identity is the key and the certificate of a node. Both are made at its first start.
type Identity struct {
	Key         string `json:"key"`
	Certificate string `json:"certificate"` // PEM
	Private     string `json:"private"`     // PEM

	pair tls.Certificate
}

const identityFile = "node.json"

// HasIdentity tells whether this machine was a node before.
func HasIdentity(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, identityFile))
	return err == nil
}

// LoadIdentity reads the identity of this machine, or makes one.
func LoadIdentity(dataDir string) (*Identity, error) {
	file := filepath.Join(dataDir, identityFile)
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return newIdentity(file)
	}
	if err != nil {
		return nil, err
	}
	i := &Identity{}
	if err := json.Unmarshal(raw, i); err != nil {
		return nil, err
	}
	if len(i.Key) != keySize*2 {
		return nil, errors.New(identityFile + " is damaged")
	}
	i.pair, err = tls.X509KeyPair([]byte(i.Certificate), []byte(i.Private))
	return i, err
}

func newIdentity(file string) (*Identity, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	// The website compares the fingerprint. Name and dates mean nothing to it.
	certificate := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "BeamServ-UI"},
		NotBefore: time.Now().AddDate(-1, 0, 0), NotAfter: time.Now().AddDate(100, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &private.PublicKey, private)
	if err != nil {
		return nil, err
	}
	secret, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, err
	}
	key := make([]byte, keySize)
	rand.Read(key)
	i := &Identity{
		Key:         hex.EncodeToString(key),
		Certificate: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		Private:     string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret})),
		pair:        tls.Certificate{Certificate: [][]byte{der}, PrivateKey: private},
	}
	raw, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return nil, err
	}
	return i, os.WriteFile(file, raw, 0o600)
}

func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// Code is what somebody enters on the website to connect this machine. The website reaches it at the address outside,
// or if that is empty, at one that this machine knows itself.
func (i *Identity) Code(listen, outside string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	if outside != "" {
		if host, port, err = net.SplitHostPort(outside); err != nil {
			host, port = strings.Trim(outside, "[]"), Port
		}
		if _, err := strconv.ParseUint(port, 10, 16); err != nil || host == "" || strings.ContainsAny(host, " /") {
			return "", errors.New("the address looks like 192.168.1.20:" + Port)
		}
		listen = net.JoinHostPort(host, port)
	}
	a := Access{Addresses: addresses(port), Key: i.Key, Print: fingerprint(i.pair.Certificate[0])}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		a.Addresses = []string{listen}
	}
	if len(a.Addresses) == 0 {
		return "", errors.New("this machine has no address in a network")
	}
	return a.Code(), nil
}

// Listener encrypts what goes through.
func (i *Identity) Listener(inner net.Listener) net.Listener {
	return tls.NewListener(inner, &tls.Config{Certificates: []tls.Certificate{i.pair}, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}})
}

const bearer = "Bearer "

// Trusts tells whether a request comes from the website.
func (i *Identity) Trusts(r *http.Request) bool {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), bearer)
	return ok && subtle.ConstantTimeCompare([]byte(key), []byte(i.Key)) == 1
}
