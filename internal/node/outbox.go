package node

import (
	"log/slog"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/notify"
)

// Outbox keeps notifications until the website fetches them.
type Outbox chan letter

type letter struct {
	message notify.Message
	at      time.Time
}

const outdated = 10 * time.Minute // nobody wants to know after that

func NewOutbox() Outbox { return make(Outbox, 200) }

// Send never blocks.
func (o Outbox) Send(m notify.Message) {
	select {
	case o <- letter{m, time.Now()}:
	default:
		slog.Warn("too many notifications, dropping one", "event", m.Event)
	}
}

// Next returns the next notification, or nil if there is none.
func (o Outbox) Next() *notify.Message {
	for {
		select {
		case l := <-o:
			if time.Since(l.at) < outdated {
				return &l.message
			}
		default:
			return nil
		}
	}
}
