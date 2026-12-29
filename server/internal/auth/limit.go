package auth

import (
	"sync"
	"time"
)

// Limit allows Burst tries at once for each key, and then one more every Every. It is kept in
// memory: a restart forgives everyone.
type Limit struct {
	Burst int
	Every time.Duration

	mu     sync.Mutex
	paid   map[string]time.Time // when a key will have all its tries back
	tidyAt int
}

// Take uses up one try. If there is none left it returns how long to wait, and takes nothing.
func (l *Limit) Take(key string, now time.Time) (wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if wait := l.wait(key, now); wait > 0 {
		return wait
	}
	if len(l.paid) >= max(l.tidyAt, 1000) {
		for k, t := range l.paid {
			if !t.After(now) {
				delete(l.paid, k)
			}
		}
		l.tidyAt = 2 * len(l.paid)
	}
	if l.paid == nil {
		l.paid = map[string]time.Time{}
	}
	from := l.paid[key]
	if from.Before(now) {
		from = now
	}
	l.paid[key] = from.Add(l.Every)
	return 0
}

// Wait is Take without taking.
func (l *Limit) Wait(key string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.wait(key, now)
}

func (l *Limit) wait(key string, now time.Time) time.Duration {
	paid, ok := l.paid[key]
	if !ok {
		return 0
	}
	return max(0, paid.Sub(now)-time.Duration(l.Burst-1)*l.Every)
}

// GiveBack returns a try that turned out to be right. It returns one, not all: otherwise someone
// with an account could sign in to it between guesses at another.
func (l *Limit) GiveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, ok := l.paid[key]; ok {
		l.paid[key] = t.Add(-l.Every)
	}
}
