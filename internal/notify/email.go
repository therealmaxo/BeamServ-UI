package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

const (
	startTLS  = "starttls"
	directTLS = "tls"
	plainText = "none"
)

var emailKind = kind{form.Kind{
	ID: "email", Name: "E-mail", Icon: "mail",
	Summary: "Through your own mail server or any mailbox",
	Help: []string{
		"You need the SMTP details of a mailbox. Every provider lists them in its help pages.",
		"For your own server such as Stalwart or Mailcow: create an account, for example beamng@yourdomain, and use the address of the mail server.",
		"Port 587 belongs to STARTTLS, port 465 to TLS.",
		"The name is mostly the full e-mail address. With Gmail, GMX or Outlook you need an app password instead of your normal one.",
		"The sender must be an address that this mailbox may use.",
	},
	Fields: []form.Field{
		{Key: "host", Label: "Mail server", Type: form.Text, Icon: "server", Placeholder: "mail.example.com"},
		{Key: "port", Label: "Port", Type: form.Number, Icon: "plug", Default: "587"},
		{Key: "security", Label: "Encryption", Type: form.Select, Icon: "lock", Default: startTLS, Options: []form.Option{
			{Value: startTLS, Label: "STARTTLS"}, {Value: directTLS, Label: "TLS"}, {Value: plainText, Label: "None, only within your network"}}},
		{Key: "user", Label: "Name", Type: form.Text, Icon: "user", Optional: true},
		{Key: "password", Label: "Password", Type: form.Password, Icon: "key", Optional: true},
		{Key: "from", Label: "Sender", Type: form.Email, Icon: "send", Placeholder: "beamng@example.com"},
		{Key: "to", Label: "Recipients, separated by commas", Type: form.Email, Icon: "users", Placeholder: "you@example.com"},
	},
}, newEmail}

type email struct {
	host, port, security string
	user, password       string
	from                 *mail.Address
	to                   []*mail.Address
}

func newEmail(v form.Values) (sender, error) {
	from, err := mail.ParseAddress(v["from"])
	if err != nil {
		return nil, Error("The sender is not an e-mail address")
	}
	to, err := mail.ParseAddressList(v["to"])
	if err != nil {
		return nil, Error("A recipient is not an e-mail address")
	}
	return &email{v["host"], v["port"], v["security"], v["user"], v["password"], from, to}, nil
}

func (e *email) send(ctx context.Context, n note) error {
	client, err := e.connect(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	if e.user != "" {
		if err := client.Auth(&login{user: e.user, password: e.password}); err != nil {
			return explain(err, "The mail server rejects name or password")
		}
	}
	if err := client.Mail(e.from.Address); err != nil {
		return explain(err, "The mail server rejects the sender")
	}
	for _, to := range e.to {
		if err := client.Rcpt(to.Address); err != nil {
			return explain(err, "The mail server rejects a recipient")
		}
	}
	w, err := client.Data()
	if err != nil {
		return explain(err, "The mail server rejects the message")
	}
	if _, err := w.Write(e.compose(n)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return explain(err, "The mail server rejects the message")
	}
	return client.Quit()
}

func (e *email) connect(ctx context.Context) (*smtp.Client, error) {
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(e.host, e.port))
	if err != nil {
		return nil, Error("The mail server is not reachable")
	}
	if end, ok := ctx.Deadline(); ok {
		conn.SetDeadline(end)
	}
	settings := &tls.Config{ServerName: e.host}
	if e.security == directTLS {
		conn = tls.Client(conn, settings)
	}
	client, err := smtp.NewClient(conn, e.host)
	if err != nil {
		conn.Close()
		return nil, explainTLS(err)
	}
	if err := client.Hello(domain(e.from.Address)); err != nil {
		client.Close()
		return nil, explain(err, "The mail server refuses the connection")
	}
	if e.security == startTLS {
		if err := client.StartTLS(settings); err != nil {
			client.Close()
			return nil, explainTLS(err)
		}
	}
	return client, nil
}

// login is like smtp.PlainAuth, but also knows the method LOGIN that Outlook needs. It does not insist on
// encryption: connect fails without it, unless it was turned off on purpose.
type login struct{ user, password string }

func (l *login) Start(server *smtp.ServerInfo) (method string, first []byte, err error) {
	if slices.Contains(server.Auth, "LOGIN") && !slices.Contains(server.Auth, "PLAIN") {
		return "LOGIN", nil, nil
	}
	return "PLAIN", []byte("\x00" + l.user + "\x00" + l.password), nil
}

// Next answers the questions of LOGIN, "Username:" and "Password:".
func (l *login) Next(question []byte, more bool) ([]byte, error) {
	switch {
	case !more:
		return nil, nil
	case strings.HasPrefix(strings.ToLower(string(question)), "user"):
		return []byte(l.user), nil
	}
	return []byte(l.password), nil
}

func domain(address string) string { return address[strings.LastIndex(address, "@")+1:] }

func explainTLS(err error) error {
	var certificate *tls.CertificateVerificationError
	if errors.As(err, &certificate) {
		return Error("The certificate of the mail server does not fit its address")
	}
	return Error("No encrypted connection. Check port and encryption")
}

// explain adds the code of the mail server, which helps when searching for the cause.
func explain(err error, message string) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return Error(fmt.Sprintf("%s (%d)", message, reply.Code))
	}
	return Error(message)
}

func (e *email) compose(n note) []byte {
	id := make([]byte, 16)
	rand.Read(id)
	var to []string
	for _, a := range e.to {
		to = append(to, a.String())
	}
	subject, _, _ := strings.Cut(n.Text, "\n")
	var out bytes.Buffer
	for _, header := range [][2]string{
		{"From", e.from.String()},
		{"To", strings.Join(to, ", ")},
		{"Subject", mime.QEncoding.Encode("utf-8", n.Title+": "+subject)},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain(e.from.Address) + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		fmt.Fprintf(&out, "%s: %s\r\n", header[0], header[1])
	}
	out.WriteString("\r\n")
	body := quotedprintable.NewWriter(&out)
	text := n.Title + "\n\n" + n.Text + "\n"
	if n.Link != "" {
		text += "\n" + n.Link + "\n"
	}
	body.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	body.Close()
	return out.Bytes()
}
