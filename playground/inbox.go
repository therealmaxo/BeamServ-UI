package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// message is something BeamServ-UI has sent, no matter how.
type message struct {
	ID      int       `json:"id"`
	Channel string    `json:"channel"`
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	From    string    `json:"from,omitempty"`
	To      string    `json:"to,omitempty"`
	Colour  string    `json:"colour,omitempty"`
	Raw     string    `json:"raw"`
	Time    time.Time `json:"time"`
}

type inbox struct {
	mu       sync.Mutex
	count    int
	messages []message // the newest one first
}

func (in *inbox) add(m message) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.count++
	m.ID, m.Time = in.count, time.Now()
	in.messages = append([]message{m}, in.messages[:min(len(in.messages), 99)]...)
}

func (in *inbox) list() []message {
	in.mu.Lock()
	defer in.mu.Unlock()
	return append([]message{}, in.messages...)
}

func (in *inbox) clear() {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.messages = nil
}

// receive takes JSON, if allowed says so.
func receive(allowed func(*http.Request) bool, take func(r *http.Request, body map[string]any, raw string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r) {
			http.Error(w, `{"message":"unknown"}`, http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, `{"message":"no JSON"}`, http.StatusBadRequest)
			return
		}
		raw, _ := json.MarshalIndent(body, "", "  ")
		take(r, body, string(raw))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	})
}

func text(v any) string { s, _ := v.(string); return s }

func discord(in *inbox) http.Handler {
	ours := func(r *http.Request) bool { return r.URL.Path == "/api/webhooks/123456789/playground" }
	return receive(ours, func(_ *http.Request, body map[string]any, raw string) {
		embeds, _ := body["embeds"].([]any)
		for _, e := range embeds {
			embed, _ := e.(map[string]any)
			colour, _ := embed["color"].(float64)
			in.add(message{Channel: "discord", Title: text(embed["title"]), Text: text(embed["description"]), Colour: hexColour(int(colour)), Raw: raw})
		}
	})
}

func hexColour(c int) string {
	const digits = "0123456789abcdef"
	out := []byte("#000000")
	for i := 6; i > 0; i-- {
		out[i] = digits[c&15]
		c >>= 4
	}
	return string(out)
}

func telegram(in *inbox) http.Handler {
	ours := func(r *http.Request) bool { return r.URL.Path == "/bot123456:playground/sendMessage" }
	return receive(ours, func(_ *http.Request, body map[string]any, raw string) {
		title, rest, _ := strings.Cut(text(body["text"]), "\n")
		in.add(message{Channel: "telegram", Title: title, Text: rest, To: text(body["chat_id"]), Raw: raw})
	})
}

func ntfy(in *inbox) http.Handler {
	ours := func(r *http.Request) bool {
		return slices.Contains([]string{"", "Bearer " + password}, r.Header.Get("Authorization"))
	}
	return receive(ours, func(_ *http.Request, body map[string]any, raw string) {
		in.add(message{Channel: "ntfy", Title: text(body["title"]), Text: text(body["message"]), To: text(body["topic"]), Raw: raw})
	})
}

func webhook(in *inbox) http.Handler {
	anybody := func(*http.Request) bool { return true }
	return receive(anybody, func(r *http.Request, body map[string]any, raw string) {
		if token := r.Header.Get("Authorization"); token != "" {
			raw = "Authorization: " + token + "\n\n" + raw
		}
		in.add(message{Channel: "webhook", Title: text(body["title"]), Text: text(body["text"]), To: r.URL.Path, Raw: raw})
	})
}
