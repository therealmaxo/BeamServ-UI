package servers

import (
	"encoding/json"
	"sync"
)

// Feed keeps the current state as named parts and sends every subscriber only the parts that are new to it.
type Feed struct {
	mu          sync.Mutex
	parts       map[string]json.RawMessage
	subscribers map[*Subscriber]bool
}

type Subscriber struct {
	// Updates carries JSON objects with the changed parts.
	Updates chan []byte
	sent    map[string]string
}

func newFeed() *Feed {
	return &Feed{parts: map[string]json.RawMessage{}, subscribers: map[*Subscriber]bool{}}
}

func (f *Feed) Subscribe() *Subscriber {
	s := &Subscriber{Updates: make(chan []byte, 4), sent: map[string]string{}}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subscribers[s] = true
	f.update(s)
	return s
}

func (f *Feed) Unsubscribe(s *Subscriber) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.subscribers, s)
}

func (f *Feed) watched() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.subscribers) > 0
}

func (f *Feed) publish(parts map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for name, value := range parts {
		f.parts[name] = toJSON(value)
	}
	for s := range f.subscribers {
		f.update(s)
	}
}

func (f *Feed) update(s *Subscriber) {
	changed := map[string]json.RawMessage{}
	for name, value := range f.parts {
		if s.sent[name] != string(value) {
			changed[name] = value
		}
	}
	if len(changed) == 0 {
		return
	}
	select {
	case s.Updates <- toJSON(changed):
		for name, value := range changed {
			s.sent[name] = string(value)
		}
	default: // a slow subscriber gets everything at once next time
	}
}

func toJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // only plain data
	}
	return raw
}
