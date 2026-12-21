package notify

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func TestEveryKindIsComplete(t *testing.T) {
	for _, k := range Kinds() {
		if k.ID == "" || k.Name == "" || k.Icon == "" || k.Summary == "" || len(k.Help) == 0 || len(k.Fields) == 0 {
			t.Errorf("%s lacks something", k.ID)
		}
	}
}

// mailServer accepts one message and returns it, together with the commands before.
func mailServer(t *testing.T, refuseLogin bool) (port string, commands, message chan string) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	commands, message = make(chan string, 20), make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		in := bufio.NewScanner(conn)
		fmt.Fprint(conn, "220 hello\r\n")
		for in.Scan() {
			line := in.Text()
			commands <- line
			switch {
			case strings.HasPrefix(line, "EHLO"):
				fmt.Fprint(conn, "250-hello\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(line, "AUTH") && refuseLogin:
				fmt.Fprint(conn, "535 no\r\n")
			case strings.HasPrefix(line, "AUTH"):
				fmt.Fprint(conn, "235 yes\r\n")
			case line == "DATA":
				fmt.Fprint(conn, "354 go on\r\n")
				var body strings.Builder
				for in.Scan() && in.Text() != "." {
					body.WriteString(in.Text() + "\r\n")
				}
				message <- body.String()
				fmt.Fprint(conn, "250 ok\r\n")
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	_, port, _ = net.SplitHostPort(listener.Addr().String())
	return port, commands, message
}

func emailSettings(port string) form.Values {
	return form.Values{"host": "localhost", "port": port, "security": plainText, "user": "me", "password": "secret", "from": "Server <beamng@example.com>", "to": "a@example.com, B <b@example.com>"}
}

func TestEmail(t *testing.T) {
	port, _, message := mailServer(t, false)
	if err := send(t.Context(), "email", emailSettings(port), note{Title: "Müllers Server", Text: "Neuer Mod: äöü\nzweite Zeile", Link: "https://example.com"}); err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-message))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if subject != "Müllers Server: Neuer Mod: äöü" {
		t.Error("subject:", subject)
	}
	if _, err := m.Header.Date(); err != nil {
		t.Error(err)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	if !strings.Contains(string(body), "äöü\r\nzweite Zeile") || !strings.Contains(string(body), "https://example.com") {
		t.Errorf("body: %q", body)
	}
}

func TestEmailErrorsAreHelpful(t *testing.T) {
	port, _, _ := mailServer(t, true)
	if err := send(t.Context(), "email", emailSettings(port), note{Text: "x"}); err == nil || err.Error() != "The mail server rejects name or password (535)" {
		t.Error(err)
	}
	port, commands, _ := mailServer(t, false)
	settings := emailSettings(port)
	settings["security"] = startTLS
	if err := send(t.Context(), "email", settings, note{Text: "x"}); err == nil {
		t.Error("without encryption nothing may be sent")
	}
	for len(commands) > 0 {
		if c := <-commands; strings.HasPrefix(c, "AUTH") {
			t.Error("the password was sent without encryption")
		}
	}
}

func TestErrorsDoNotTellSecrets(t *testing.T) {
	for kind, settings := range map[string]form.Values{
		"discord":  {"url": "https://example.com/secret"},
		"telegram": {"token": "secret", "chat": "1"},
		"webhook":  {"url": "http://127.0.0.1:1/secret"},
		"ntfy":     {"server": "http://127.0.0.1:1/secret", "topic": "secret"},
	} {
		err := send(t.Context(), kind, settings, note{Text: "x"})
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Error(kind, err)
		}
	}
}

func TestChannelsGetWhatTheyWant(t *testing.T) {
	retryPause = time.Millisecond
	got := make(chan map[string]any, 10)
	failures := 1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failures > 0 {
			failures--
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		body := map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		body["token"] = r.Header.Get("Authorization")
		got <- body
	}))
	defer server.Close()
	db, err := store.OpenSite(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, c := range []store.Channel{
		{Kind: "webhook", Settings: form.Values{"url": server.URL, "token": "T"}, Events: []string{"down", "mod"}, Servers: []string{"one"}, Enabled: true},
		{Kind: "webhook", Settings: form.Values{"url": server.URL}, Events: []string{"down"}},
	} {
		if err := db.SaveChannel(c); err != nil {
			t.Fatal(err)
		}
	}
	center := NewCenter(db, func() Look { return Look{Title: "My site"} })
	center.deliver(t.Context(), []Message{
		{ServerDown, "one", "First", "The server is off"}, {ModAdded, "one", "First", "New mod"},
		{ServerDown, "two", "Second", "The server is off"}, {PlayerJoined, "one", "First", "Max"},
	})
	if len(got) != 1 {
		t.Fatal("expected one message, got", len(got))
	}
	if m := <-got; m["title"] != "First" || m["text"] != "The server is off\nNew mod" || m["token"] != "Bearer T" || m["event"] != "down" {
		t.Error(m)
	}
	channels, _ := db.Channels()
	if channels[0].SentAt == 0 || channels[0].Error != "" {
		t.Error("result not saved")
	}
}
