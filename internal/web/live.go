package web

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// signedOutCode closes a WebSocket so that the browser knows why.
const signedOutCode = 4401

// live sends everything about a server through a WebSocket, and changes as soon as they happen.
func (s *Site) live(r *request) (any, error) {
	if !s.isService && !s.sameOrigin(r.Request) {
		return nil, errForbidden
	}
	socket, err := websocket.Accept(r.w, r.Request, &websocket.AcceptOptions{InsecureSkipVerify: true}) // the origin is checked above
	if err != nil {
		return nil, errAnswered
	}
	defer socket.CloseNow()
	http.NewResponseController(r.w).SetReadDeadline(time.Time{})
	ctx := socket.CloseRead(r.Context()) // nobody needs to send anything here
	mine := r.server.Feed.Subscribe()
	defer r.server.Feed.Unsubscribe(mine)
	r.server.Poke()
	check := time.NewTicker(10 * time.Second)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, errAnswered
		case update := <-mine.Updates:
			err = withTimeout(ctx, func(ctx context.Context) error { return socket.Write(ctx, websocket.MessageText, update) })
		case <-check.C:
			user := s.identify(r.Request)
			if user == nil || !user.Sees(r.server.ID) || s.servers.Get(r.server.ID) != r.server {
				socket.Close(signedOutCode, "")
				return nil, errAnswered
			}
			err = withTimeout(ctx, socket.Ping)
		}
		if err != nil {
			return nil, errAnswered
		}
	}
}

func withTimeout(ctx context.Context, do func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return do(ctx)
}
