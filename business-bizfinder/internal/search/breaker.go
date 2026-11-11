package search

import (
	"errors"
	"sync"
	"time"
)

const (
	breakerFailureThreshold = 3
	breakerOpenFor          = 30 * time.Second
)

// ErrOpen is returned when the breaker is open and the index client is not called.
var ErrOpen = errors.New("search breaker open")

type breakerState int

const (
	breakerClosed breakerState = iota
	breakerOpen
	breakerHalfOpen
)

// Breaker skips the search index after three consecutive failures.
// A nil error is success, including a query that returned no hits.
type Breaker struct {
	mu          sync.Mutex
	state       breakerState
	consecutive int
	openUntil   time.Time
	now         func() time.Time
}

// NewBreaker returns a closed in-process breaker.
func NewBreaker() *Breaker {
	return newBreaker(time.Now)
}

func newBreaker(now func() time.Time) *Breaker {
	if now == nil {
		now = time.Now
	}
	return &Breaker{now: now}
}

// Do runs fn unless the breaker is open. While open, fn is not called.
// After the open interval, one trial runs: success closes the breaker and
// failure opens it again for the same interval.
func (b *Breaker) Do(fn func() error) error {
	if b == nil {
		if fn == nil {
			return ErrOpen
		}
		return fn()
	}

	b.mu.Lock()
	if !b.allowLocked() {
		b.mu.Unlock()
		return ErrOpen
	}
	b.mu.Unlock()

	err := fn()

	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.onFailureLocked()
		return err
	}
	b.onSuccessLocked()
	return nil
}

func (b *Breaker) allowLocked() bool {
	switch b.state {
	case breakerOpen:
		if b.now().Before(b.openUntil) {
			return false
		}
		b.state = breakerHalfOpen
		return true
	case breakerHalfOpen:
		return false
	default:
		return true
	}
}

func (b *Breaker) onSuccessLocked() {
	b.state = breakerClosed
	b.consecutive = 0
	b.openUntil = time.Time{}
}

func (b *Breaker) onFailureLocked() {
	if b.state == breakerHalfOpen {
		b.openLocked()
		return
	}
	b.consecutive++
	if b.consecutive >= breakerFailureThreshold {
		b.openLocked()
	}
}

func (b *Breaker) openLocked() {
	b.state = breakerOpen
	b.consecutive = breakerFailureThreshold
	b.openUntil = b.now().Add(breakerOpenFor)
}
