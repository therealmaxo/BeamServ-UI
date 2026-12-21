package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	proxyAddress    = "127.0.0.1:3128"
	certificateFile = "/data/certificates.pem" // the ones of the system and the one of the playground
)

// network is the internet as BeamServ-UI sees it: a proxy that answers for some hosts itself and lets the rest through.
type network struct {
	hosts map[string]http.Handler
	ca    *x509.Certificate
	key   *ecdsa.PrivateKey

	mu    sync.Mutex
	known map[string]*tls.Certificate
}

func newNetwork(hosts map[string]http.Handler) *network {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(err)
	n := &network{hosts: hosts, key: key, known: map[string]*tls.Certificate{}}
	template := n.template("Playground")
	template.IsCA, template.BasicConstraintsValid, template.KeyUsage = true, true, x509.KeyUsageCertSign
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	must(err)
	n.ca, err = x509.ParseCertificate(raw)
	must(err)
	all, err := os.ReadFile("/etc/ssl/certs/ca-certificates.crt")
	must(err)
	all = append(all, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})...)
	must(os.WriteFile(certificateFile, all, 0o644))
	go func() { must(http.ListenAndServe(proxyAddress, n)) }()
	return n
}

func (n *network) template(name string) *x509.Certificate {
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	return &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(2, 0, 0),
	}
}

// certificate makes one for any host. BeamServ-UI trusts it, as it knows the certificate of the playground.
func (n *network) certificate(host string) *tls.Certificate {
	n.mu.Lock()
	defer n.mu.Unlock()
	if c := n.known[host]; c != nil {
		return c
	}
	template := n.template(host)
	template.DNSNames, template.ExtKeyUsage = []string{host}, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	raw, err := x509.CreateCertificate(rand.Reader, template, n.ca, &n.key.PublicKey, n.key)
	must(err)
	n.known[host] = &tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: n.key}
	return n.known[host]
}

func (n *network) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	handler := n.hosts[host]
	switch {
	case r.Method == http.MethodConnect && handler != nil:
		n.play(w, host, handler)
	case r.Method == http.MethodConnect:
		pass(w, r.Host)
	case handler != nil:
		handler.ServeHTTP(w, r)
	default:
		http.Error(w, "not in the playground", http.StatusBadGateway)
	}
}

// play answers an encrypted connection as if it were the host.
func (n *network) play(w http.ResponseWriter, host string, handler http.Handler) {
	conn, err := hijack(w)
	if err != nil {
		return
	}
	secure := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*n.certificate(host)}})
	server := &http.Server{Handler: handler}
	server.Serve(&single{conn: secure})
}

// pass connects to the real host.
func pass(w http.ResponseWriter, address string) {
	there, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer there.Close()
	here, err := hijack(w)
	if err != nil {
		return
	}
	defer here.Close()
	go func() {
		io.Copy(there, here)
		there.Close()
	}()
	io.Copy(here, there)
}

func hijack(w http.ResponseWriter) (net.Conn, error) {
	conn, buffer, err := w.(http.Hijacker).Hijack()
	if err != nil {
		slog.Error("proxy", "error", err)
		return nil, err
	}
	io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
	return buffered{conn, buffer.Reader}, nil
}

// buffered does not lose what was read together with the first request.
type buffered struct {
	net.Conn
	reader *bufio.Reader
}

func (b buffered) Read(p []byte) (int, error) { return b.reader.Read(p) }

// single is a listener with one connection.
type single struct {
	conn net.Conn
	once sync.Once
}

func (s *single) Accept() (conn net.Conn, err error) {
	err = net.ErrClosed
	s.once.Do(func() { conn, err = s.conn, nil })
	return conn, err
}
func (s *single) Close() error   { return nil }
func (s *single) Addr() net.Addr { return s.conn.LocalAddr() }
