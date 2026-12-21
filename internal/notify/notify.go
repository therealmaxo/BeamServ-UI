// Package notify tells people what happens on the servers, by e-mail, Discord and so on.
//
// A new kind of channel needs a type that implements sender, and a line in kinds.
package notify

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// Event is something people can be told about.
type Event string

const (
	ServerDown   Event = "down"
	ServerUp     Event = "up"
	PlayerJoined Event = "join"
	Moderation   Event = "moderation"
	ModAdded     Event = "mod"
	ModRejected  Event = "rejected"
	ModsAway     Event = "folder"
	SourceFails  Event = "source"
	Guessing     Event = "guessing"
	NewVersion   Event = "update"
)

type EventInfo struct {
	ID      Event  `json:"id"`
	Name    string `json:"name"`
	Icon    string `json:"icon"`
	Default bool   `json:"default"`
}

var Events = []EventInfo{
	{ServerDown, "Server goes offline", "power", true},
	{ServerUp, "Server is back", "play", true},
	{PlayerJoined, "Somebody joins", "user", false},
	{Moderation, "Kicks, bans and changed rights", "gavel", false},
	{ModAdded, "New mod", "package", true},
	{ModRejected, "Mod rejected", "triangle-alert", true},
	{SourceFails, "Cloud cannot be reached", "cloud", true},
	{ModsAway, "Mod folder is gone", "folder", true},
	{Guessing, "Somebody is guessing passwords", "lock", true},
	{NewVersion, "New version of BeamServ-UI", "download", true},
}

// Message says what happened. The text is English and gets translated before it is sent.
type Message struct {
	Event    Event
	ServerID string // empty: concerns the website
	Server   string // its name
	Text     string
}

// note is what a channel delivers.
type note struct {
	Title string
	Text  string
	Event Event // of the first message
	Link  string
}

type sender interface {
	send(ctx context.Context, n note) error
}

// Error is a message for the user. It never contains a password or a secret address.
type Error string

func (e Error) Error() string { return string(e) }

type kind struct {
	form.Kind
	connect func(form.Values) (sender, error)
}

var kinds = []kind{emailKind, discordKind, telegramKind, ntfyKind, webhookKind}

func Kinds() []form.Kind {
	var all []form.Kind
	for _, k := range kinds {
		all = append(all, k.Kind)
	}
	return all
}

func Kind(id string) (form.Kind, bool) {
	k, ok := find(id)
	return k.Kind, ok
}

func find(id string) (kind, bool) {
	i := slices.IndexFunc(kinds, func(k kind) bool { return k.ID == id })
	if i < 0 {
		return kind{}, false
	}
	return kinds[i], true
}

// Look is how messages present themselves.
type Look struct{ Title, Language, Link string }

const (
	collect     = 3 * time.Second // messages within this time become one
	tries       = 3
	sendTimeout = 30 * time.Second
)

var retryPause = 15 * time.Second

// Center passes messages on to all channels that want them.
type Center struct {
	db    *store.Site
	look  func() Look
	queue chan Message
}

func NewCenter(db *store.Site, look func() Look) *Center {
	return &Center{db, look, make(chan Message, 200)}
}

// Send never blocks.
func (c *Center) Send(m Message) {
	select {
	case c.queue <- m:
	default:
		slog.Warn("too many notifications, dropping one", "event", m.Event)
	}
}

// Run delivers until ctx ends.
func (c *Center) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case first := <-c.queue:
			c.deliver(ctx, append([]Message{first}, c.more(ctx)...))
		}
	}
}

// more waits a moment and takes whatever else happened by then.
func (c *Center) more(ctx context.Context) (messages []Message) {
	end := time.After(collect)
	for {
		select {
		case m := <-c.queue:
			messages = append(messages, m)
		case <-end:
			return messages
		case <-ctx.Done():
			return messages
		}
	}
}

func (c *Center) deliver(ctx context.Context, messages []Message) {
	channels, err := c.db.Channels()
	if err != nil {
		slog.Error("reading the notification channels", "error", err)
		return
	}
	var wait sync.WaitGroup
	for _, channel := range channels {
		wanted := slices.DeleteFunc(slices.Clone(messages), func(m Message) bool { return !wants(channel, m) })
		if len(wanted) > 0 {
			wait.Go(func() { c.deliverTo(ctx, channel, wanted) })
		}
	}
	wait.Wait()
}

func wants(c store.Channel, m Message) bool {
	return c.Enabled && slices.Contains(c.Events, string(m.Event)) &&
		(m.ServerID == "" || len(c.Servers) == 0 || slices.Contains(c.Servers, m.ServerID))
}

func (c *Center) deliverTo(ctx context.Context, channel store.Channel, messages []Message) {
	n := compose(c.look(), messages)
	var err error
	for try := 1; try <= tries; try++ {
		if err = send(ctx, channel.Kind, channel.Settings, n); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryPause * time.Duration(try)):
		}
	}
	var sentAt int64
	problem := ""
	if err == nil {
		sentAt = time.Now().Unix()
	} else {
		problem = err.Error()
		slog.Warn("notification", "channel", channel.Kind, "error", problem)
	}
	if err := c.db.ChannelResult(channel.ID, sentAt, problem); err != nil {
		slog.Error("saving the state of a notification channel", "error", err)
	}
}

// compose puts messages into one note. The name of the server is the title if it is the same for all.
func compose(look Look, messages []Message) note {
	same := !slices.ContainsFunc(messages, func(m Message) bool { return m.Server != messages[0].Server })
	n := note{Title: look.Title, Event: messages[0].Event, Link: look.Link}
	if n.Title == "" {
		n.Title = "BeamServ-UI"
	}
	if same && messages[0].Server != "" {
		n.Title = messages[0].Server
	}
	var lines []string
	for _, m := range messages {
		line := i18n.Text(look.Language, m.Text)
		if !same && m.Server != "" {
			line = m.Server + ": " + line
		}
		lines = append(lines, line)
	}
	n.Text = strings.Join(lines, "\n")
	return n
}

func send(ctx context.Context, kindID string, settings form.Values, n note) error {
	k, ok := find(kindID)
	if !ok {
		return Error("Unknown kind of channel")
	}
	s, err := k.connect(settings)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	err = s.send(ctx, n)
	var known Error
	if err != nil && !errors.As(err, &known) {
		return Error("Not reachable")
	}
	return err
}

// Test sends an example, so that people see at once whether the settings are right.
func (c *Center) Test(ctx context.Context, kindID string, settings form.Values) error {
	return send(ctx, kindID, settings, compose(c.look(), []Message{{Text: "This is what messages from BeamServ-UI look like"}}))
}
