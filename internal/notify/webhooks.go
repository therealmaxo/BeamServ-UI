package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

// Channels that take a message as JSON over HTTP.

var web = &http.Client{
	Timeout: sendTimeout,
	// the address is a secret in most cases and must not be passed on
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func post(ctx context.Context, address, authorization string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", address, bytes.NewReader(raw))
	if err != nil {
		return Error("The address is invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "BeamServ-UI")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := web.Do(req)
	if err != nil {
		return Error("Not reachable")
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden, res.StatusCode == http.StatusNotFound:
		return Error("The address or the token is wrong")
	}
	return Error(fmt.Sprintf("Answers with %d", res.StatusCode))
}

// ---------------------------------------------------------------- Discord

var discordKind = kind{form.Kind{
	ID: "discord", Name: "Discord", Icon: "message-square",
	Summary: "Into a channel of your Discord server",
	Help: []string{
		"Open the settings of the Discord channel, then Integrations, then Webhooks.",
		"Create a webhook, give it a name and copy its URL.",
		"Paste the URL here. Whoever knows it can write into the channel, so keep it to yourself.",
	},
	Fields: []form.Field{{Key: "url", Label: "Webhook URL", Type: form.Password, Icon: "link", Placeholder: "https://discord.com/api/webhooks/…"}},
}, newDiscord}

var discordURL = regexp.MustCompile(`^https://(?:ptb\.|canary\.)?discord(?:app)?\.com/api/webhooks/\d+/[\w-]+$`)

type discord string

func newDiscord(v form.Values) (sender, error) {
	if !discordURL.MatchString(v["url"]) {
		return nil, Error("This is not the URL of a Discord webhook")
	}
	return discord(v["url"]), nil
}

var bad = map[Event]bool{ServerDown: true, ModRejected: true, SourceFails: true, ModsAway: true, Guessing: true}

func (d discord) send(ctx context.Context, n note) error {
	colour := 0x2fbf71
	if bad[n.Event] {
		colour = 0xe5202b
	}
	embed := map[string]any{"title": cut(n.Title, 250), "description": cut(n.Text, 4000), "color": colour, "timestamp": time.Now().UTC().Format(time.RFC3339)}
	if strings.HasPrefix(n.Link, "https://") {
		embed["url"] = n.Link
	}
	return post(ctx, string(d), "", map[string]any{
		"embeds":           []any{embed},
		"allowed_mentions": map[string]any{"parse": []string{}}, // names of players must not ping anybody
	})
}

func cut(s string, length int) string {
	if r := []rune(s); len(r) > length {
		return string(r[:length-1]) + "…"
	}
	return s
}

// ---------------------------------------------------------------- Telegram

var telegramKind = kind{form.Kind{
	ID: "telegram", Name: "Telegram", Icon: "send",
	Summary: "From your own bot, to you or a group",
	Help: []string{
		"Write to @BotFather in Telegram, send /newbot and follow its questions. It gives you a token.",
		"Write any message to your new bot, or add it to a group.",
		"Write to @userinfobot to learn your own ID. For a group, add that bot to it for a moment. Group IDs start with a minus.",
		"Enter the token and the ID here.",
	},
	HelpURL: "https://core.telegram.org/bots#how-do-i-create-a-bot",
	Fields: []form.Field{
		{Key: "token", Label: "Bot token", Type: form.Password, Icon: "key", Placeholder: "123456:ABC…"},
		{Key: "chat", Label: "Your ID or that of the group", Type: form.Text, Icon: "users", Placeholder: "-1001234567890"},
	},
}, newTelegram}

type telegram struct{ api, token, chat string }

var telegramToken = regexp.MustCompile(`^\d+:[\w-]+$`)

func newTelegram(v form.Values) (sender, error) {
	if !telegramToken.MatchString(v["token"]) {
		return nil, Error("This is not the token of a Telegram bot")
	}
	return telegram{"https://api.telegram.org", v["token"], v["chat"]}, nil
}

func (t telegram) send(ctx context.Context, n note) error {
	return post(ctx, t.api+"/bot"+t.token+"/sendMessage", "", map[string]any{
		"chat_id": t.chat, "text": cut(n.Title+"\n"+n.Text, 4000), "link_preview_options": map[string]bool{"is_disabled": true},
	})
}

// ---------------------------------------------------------------- ntfy

var ntfyKind = kind{form.Kind{
	ID: "ntfy", Name: "ntfy", Icon: "smartphone",
	Summary: "Push message to your phone, free and without an account",
	Help: []string{
		"Install the app ntfy on your phone.",
		"Subscribe to a topic there. Choose a long name that nobody can guess, as everybody who knows it can read along.",
		"Enter the same topic here. The server only changes if you run your own.",
	},
	HelpURL: "https://docs.ntfy.sh",
	Fields: []form.Field{
		{Key: "topic", Label: "Topic", Type: form.Text, Icon: "tag", Placeholder: "beamng-x7k2p9"},
		{Key: "server", Label: "Server", Type: form.URL, Icon: "server", Default: "https://ntfy.sh"},
		{Key: "token", Label: "Access token", Type: form.Password, Icon: "key", Optional: true},
	},
}, newNtfy}

type ntfy struct{ server, topic, token string }

func newNtfy(v form.Values) (sender, error) {
	return ntfy{v["server"], v["topic"], v["token"]}, nil
}

func (s ntfy) send(ctx context.Context, n note) error {
	authorization := ""
	if s.token != "" {
		authorization = "Bearer " + s.token
	}
	body := map[string]any{"topic": s.topic, "title": n.Title, "message": cut(n.Text, 3500)}
	if bad[n.Event] {
		body["priority"] = 4
	}
	if n.Link != "" {
		body["click"] = n.Link
	}
	return post(ctx, s.server, authorization, body)
}

// ---------------------------------------------------------------- Anything else

var webhookKind = kind{form.Kind{
	ID: "webhook", Name: "Webhook", Icon: "plug",
	Summary: "For Home Assistant, n8n or your own program",
	Help: []string{
		"Every message is sent to the address as a POST request with JSON.",
		"The JSON has the fields event, title, text and time.",
		"If the receiver needs a token, enter it. It is sent as Authorization: Bearer.",
	},
	Fields: []form.Field{
		{Key: "url", Label: "Address", Type: form.Password, Icon: "link", Placeholder: "https://example.com/hook"},
		{Key: "token", Label: "Access token", Type: form.Password, Icon: "key", Optional: true},
	},
}, newWebhook}

type webhook struct{ url, token string }

func newWebhook(v form.Values) (sender, error) {
	if !strings.HasPrefix(v["url"], "https://") && !strings.HasPrefix(v["url"], "http://") {
		return nil, Error("The address starts with http:// or https://")
	}
	return webhook{v["url"], v["token"]}, nil
}

func (w webhook) send(ctx context.Context, n note) error {
	authorization := ""
	if w.token != "" {
		authorization = "Bearer " + w.token
	}
	return post(ctx, w.url, authorization, map[string]any{"event": n.Event, "title": n.Title, "text": n.Text, "time": time.Now().UTC().Format(time.RFC3339)})
}
