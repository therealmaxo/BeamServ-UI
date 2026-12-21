package web

import (
	"context"
	"net/http"
	"sync/atomic"

	"golang.org/x/time/rate"
)

// throttle limits all downloads together. Old routers do not take a long full load well.
type throttle struct{ limiter atomic.Pointer[rate.Limiter] }

const piece = 64 << 10

// set changes the limit, also for running downloads. 0 means no limit.
func (t *throttle) set(megabytesPerSecond float64) {
	if megabytesPerSecond <= 0 {
		t.limiter.Store(nil)
		return
	}
	t.limiter.Store(rate.NewLimiter(rate.Limit(megabytesPerSecond*1e6), 4*piece))
}

// throttled is a response that is written no faster than the throttle allows.
type throttled struct {
	http.ResponseWriter
	ctx      context.Context
	throttle *throttle
}

func (t *throttled) Write(data []byte) (written int, err error) {
	for written < len(data) {
		next := data[written:min(written+piece, len(data))]
		if limiter := t.throttle.limiter.Load(); limiter != nil {
			if err := limiter.WaitN(t.ctx, len(next)); err != nil {
				return written, err
			}
		}
		n, err := t.ResponseWriter.Write(next)
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}
