package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

const (
	freeAttempts = 5 // wrong passwords before the account pauses
	longestPause = 2 * time.Minute
)

// guard slows down guessing of passwords.
//
// Behind a reverse proxy all visitors may share one address, so attempts are counted per account.
// Whoever signed in before has a device cookie and is counted separately. That way
// a stranger who keeps guessing cannot lock out the real user.
type guard struct {
	secret    []byte
	slots     chan struct{} // checking a password costs computing time on purpose
	strangers *rate.Limiter // all unknown devices together

	mu       sync.Mutex
	failures map[string]failure
}

type failure struct {
	count int
	last  time.Time
}

func newGuard(db *store.Site) *guard {
	var secret string
	db.Get("device_secret", &secret)
	if secret == "" {
		secret = randomToken()
		if err := db.Set("device_secret", secret); err != nil {
			slog.Error("saving the device secret", "error", err)
		}
	}
	return &guard{
		secret:    []byte(secret),
		slots:     make(chan struct{}, 2),
		strangers: rate.NewLimiter(rate.Every(2*time.Second), 40),
		failures:  map[string]failure{},
	}
}

func (g *guard) slot() (release func()) {
	g.slots <- struct{}{}
	return func() { <-g.slots }
}

func (g *guard) sign(name, id string) string {
	mac := hmac.New(sha256.New, g.secret)
	mac.Write([]byte(strings.ToLower(name) + "\x00" + id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// DeviceCookie is a token that marks a browser as known for this account name.
func (a *Auth) DeviceCookie(name string) string {
	id := randomToken()
	return id + "." + a.guard.sign(name, id)
}

func (g *guard) knows(name, device string) bool {
	id, signature, ok := strings.Cut(device, ".")
	return ok && hmac.Equal([]byte(signature), []byte(g.sign(name, id)))
}

type attempt struct {
	g   *guard
	key string
}

func (g *guard) enter(name, device string) (*attempt, error) {
	key := "name " + strings.ToLower(name)
	if g.knows(name, device) {
		key = "device " + device
	} else if !g.strangers.Allow() {
		return nil, Wait("Too many attempts. Wait a minute")
	}
	return g.count(key)
}

// count takes the attempt as failed right away, so that parallel ones do not slip through.
func (g *guard) count(key string) (*attempt, error) {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, f := range g.failures {
		if now.Sub(f.last) > time.Hour {
			delete(g.failures, k)
		}
	}
	f := g.failures[key]
	if left := f.last.Add(pause(f.count)).Sub(now); left > 0 {
		return nil, Wait(fmt.Sprintf("Too many attempts. Wait %d s", int(left.Seconds())+1))
	}
	g.failures[key] = failure{f.count + 1, now}
	return &attempt{g, key}, nil
}

// pause is 5 s after the first attempts and doubles with each further one.
func pause(count int) time.Duration {
	if count < freeAttempts {
		return 0
	}
	return min(longestPause, 5*time.Second<<min(count-freeAttempts, 6))
}

// failed tells whether this attempt was the one that makes the account pause.
func (a *attempt) failed() bool {
	a.g.mu.Lock()
	defer a.g.mu.Unlock()
	return a.g.failures[a.key].count == freeAttempts
}

func (a *attempt) succeeded() {
	a.g.mu.Lock()
	defer a.g.mu.Unlock()
	delete(a.g.failures, a.key)
}
