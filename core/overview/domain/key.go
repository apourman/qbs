package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Key is a secret. One that only the user's own programs can read, and that stays,
// signs what they say to each other and tickets. Another, new each time qbs starts,
// signs what a browser keeps. Nothing signed gives the key away.
type Key []byte

// KeyStore keeps the user's key.
type KeyStore interface {
	// Key returns it, making one when there is none.
	Key() (Key, error)
}

// TicketLasts is how long a ticket can still be used.
const TicketLasts = 10 * time.Minute

// sign returns what only a holder of k can say about words.
func (k Key) sign(words ...string) string {
	mac := hmac.New(sha256.New, k)
	mac.Write([]byte(strings.Join(words, "\n")))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Same compares two signatures without telling by its speed how alike they are. An
// empty one is never the same.
func Same(a, b string) bool { return a != "" && hmac.Equal([]byte(a), []byte(b)) }

// Ticket lets one browser in to the app at port, once. It may be seen by others on
// its way there, as in the command that opens a window.
func (k Key) Ticket(port string, now time.Time) string {
	expires, once := strconv.FormatInt(now.Add(TicketLasts).Unix(), 10), rand.Text()
	return expires + "." + once + "." + k.sign("ticket", port, expires, once)
}

// Admits reports whether ticket is one for port that has not run out and was signed
// since qbs started, and when it runs out. Whoever asks has to see to it that it is
// used once, which is why an older one is no good.
func (k Key) Admits(ticket, port string, started, now time.Time) (until time.Time, ok bool) {
	parts := strings.Split(ticket, ".")
	if len(parts) != 3 || !Same(parts[2], k.sign("ticket", port, parts[0], parts[1])) {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseInt(parts[0], 10, 64)
	until = time.Unix(seconds, 0)
	signed := until.Add(-TicketLasts)
	return until, err == nil && now.Before(until) && !signed.Before(started.Truncate(time.Second))
}

// Tickets lets each ticket for one app in, once.
type Tickets struct {
	key     Key
	port    string
	started time.Time

	mutex sync.Mutex
	used  map[string]time.Time // each used ticket, until it would have run out
}

// NewTickets returns the tickets of the app that started at started and serves port.
func NewTickets(key Key, port string, started time.Time) *Tickets {
	return &Tickets{key: key, port: port, started: started, used: map[string]time.Time{}}
}

// Take uses ticket up. It returns false for one that is no good or was used before.
func (t *Tickets) Take(ticket string, now time.Time) bool {
	until, ok := t.key.Admits(ticket, t.port, t.started, now)
	if !ok {
		return false
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	for old, until := range t.used {
		if now.After(until) {
			delete(t.used, old)
		}
	}
	if _, used := t.used[ticket]; used {
		return false
	}
	t.used[ticket] = until
	return true
}

// Pass is what a browser that was let in shows from then on.
func (k Key) Pass() string { return k.sign("pass") }

// Files opens one folder of project, and nothing else, to whoever has it.
func (k Key) Files(project, folder string) string { return k.sign("files", project, folder) }

// Asks signs one qbs's request to another at port. Once is different each time.
func (k Key) Asks(request, port, once string) string { return k.sign("asks", request, port, once) }

// Answers proves to the one that asked that it reached a qbs with the same key.
func (k Key) Answers(request, port, once string) string {
	return k.sign("answers", request, port, once)
}
