package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"time"
)

const (
	mailHost = "mail.example"
	mailUser = "beamng@mail.example"
)

// startMail opens a mail server that puts everything into the inbox: 25 without encryption, 587 with STARTTLS, 465 with TLS.
func startMail(in *inbox, certificate func(string) *tls.Certificate) {
	settings := &tls.Config{Certificates: []tls.Certificate{*certificate(mailHost)}}
	for _, port := range []string{"25", "587", "465"} {
		listener, err := net.Listen("tcp", "127.0.0.1:"+port)
		must(err)
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				conn.SetDeadline(time.Now().Add(2 * time.Minute))
				s := &mailSession{in: in, conn: conn, port: port, settings: settings}
				if port == "465" {
					s.encrypt()
				}
				go s.talk()
			}
		}()
	}
}

type mailSession struct {
	in        *inbox
	conn      net.Conn
	lines     *bufio.Reader
	port      string
	settings  *tls.Config
	encrypted bool
	signedIn  bool
}

func (s *mailSession) encrypt() {
	s.conn, s.encrypted = tls.Server(s.conn, s.settings), true
	s.lines = nil
}

func (s *mailSession) say(line string) { io.WriteString(s.conn, line+"\r\n") }

func (s *mailSession) read() (string, error) {
	if s.lines == nil {
		s.lines = bufio.NewReader(s.conn)
	}
	line, err := s.lines.ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}

func (s *mailSession) talk() {
	defer s.conn.Close()
	s.say("220 " + mailHost + " playground")
	for {
		line, err := s.read()
		if err != nil {
			return
		}
		command, rest, _ := strings.Cut(line, " ")
		switch strings.ToUpper(command) {
		case "EHLO", "HELO":
			s.greet()
		case "STARTTLS":
			if s.port != "587" || s.encrypted {
				s.say("502 not here")
				continue
			}
			s.say("220 go ahead")
			s.encrypt()
		case "AUTH":
			s.signIn(rest)
		case "MAIL":
			if s.signedIn || s.port == "25" {
				s.say("250 ok")
			} else {
				s.say("530 sign in first")
			}
		case "DATA":
			s.say("354 go on")
			if s.receive() != nil {
				return
			}
			s.say("250 delivered")
		case "QUIT":
			s.say("221 bye")
			return
		default:
			s.say("250 ok")
		}
	}
}

func (s *mailSession) greet() {
	s.say("250-" + mailHost)
	if s.port == "587" && !s.encrypted {
		s.say("250-STARTTLS")
	}
	s.say("250 AUTH PLAIN LOGIN")
}

func (s *mailSession) signIn(how string) {
	method, first, _ := strings.Cut(how, " ")
	if strings.ToUpper(method) != "PLAIN" {
		s.say("504 use PLAIN")
		return
	}
	raw, _ := base64.StdEncoding.DecodeString(first)
	s.signedIn = string(raw) == "\x00"+mailUser+"\x00"+password
	if s.signedIn {
		s.say("235 welcome")
	} else {
		s.say("535 wrong name or password")
	}
}

func (s *mailSession) receive() error {
	var raw strings.Builder
	for {
		line, err := s.read()
		if err != nil {
			return err
		}
		if line == "." {
			break
		}
		raw.WriteString(strings.TrimPrefix(line, ".") + "\r\n")
	}
	m, err := mail.ReadMessage(strings.NewReader(raw.String()))
	if err != nil {
		return err
	}
	header := func(name string) string {
		value, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get(name))
		if err != nil {
			return m.Header.Get(name)
		}
		return value
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	s.in.add(message{Channel: "email", Title: header("Subject"), Text: string(body), From: header("From"), To: header("To"), Raw: raw.String()})
	return nil
}
