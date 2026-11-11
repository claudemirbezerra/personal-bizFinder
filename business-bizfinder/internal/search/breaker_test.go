package search

import (
	"errors"
	"testing"
	"time"
)

func TestBreakerOpensAfterThreeFailures(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	b := newBreaker(func() time.Time { return now })

	calls := 0
	fail := func() error {
		calls++
		return ErrUnavailable
	}

	for i := 1; i <= 3; i++ {
		err := b.Do(fail)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
	if b.state != breakerOpen {
		t.Fatalf("state = %v, want open", b.state)
	}
	wantUntil := now.Add(30 * time.Second)
	if !b.openUntil.Equal(wantUntil) {
		t.Fatalf("openUntil = %s, want %s", b.openUntil, wantUntil)
	}

	if err := b.Do(fail); !errors.Is(err, ErrOpen) {
		t.Fatalf("while open: %v, want ErrOpen", err)
	}
	if calls != 3 {
		t.Fatalf("client called while open: calls = %d", calls)
	}

	now = now.Add(30*time.Second - time.Nanosecond)
	if err := b.Do(fail); !errors.Is(err, ErrOpen) {
		t.Fatalf("before 30s: %v, want ErrOpen", err)
	}
	if calls != 3 {
		t.Fatalf("client called before the open interval elapsed: calls = %d", calls)
	}

	now = wantUntil
	if err := b.Do(fail); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("trial: %v", err)
	}
	if calls != 4 {
		t.Fatalf("trial calls = %d, want 4", calls)
	}
	if b.state != breakerOpen {
		t.Fatalf("state after failed trial = %v, want open", b.state)
	}
	reopenedUntil := wantUntil.Add(30 * time.Second)
	if !b.openUntil.Equal(reopenedUntil) {
		t.Fatalf("reopen until = %s, want %s", b.openUntil, reopenedUntil)
	}

	if err := b.Do(fail); !errors.Is(err, ErrOpen) {
		t.Fatalf("after failed trial: %v, want ErrOpen", err)
	}
	if calls != 4 {
		t.Fatalf("client called while reopened: calls = %d", calls)
	}
}

func TestBreakerSuccessCloses(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	b := newBreaker(func() time.Time { return now })

	calls := 0
	fail := func() error {
		calls++
		return ErrUnavailable
	}
	for i := 0; i < 3; i++ {
		if err := b.Do(fail); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("open the breaker: %v", err)
		}
	}

	now = now.Add(30 * time.Second)
	if err := b.Do(func() error {
		calls++
		return nil
	}); err != nil {
		t.Fatalf("trial success: %v", err)
	}
	if b.state != breakerClosed {
		t.Fatalf("state = %v, want closed", b.state)
	}
	if b.consecutive != 0 {
		t.Fatalf("consecutive = %d, want 0", b.consecutive)
	}

	if err := b.Do(func() error {
		calls++
		return nil
	}); err != nil {
		t.Fatalf("closed call: %v", err)
	}
	if calls != 5 {
		t.Fatalf("calls = %d, want 5", calls)
	}
}

func TestBreakerZeroHitsAreNotAFailure(t *testing.T) {
	b := NewBreaker()
	calls := 0
	fail := func() error {
		calls++
		return ErrUnavailable
	}
	success := func() error {
		calls++
		return nil
	}

	if err := b.Do(fail); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if err := b.Do(fail); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if err := b.Do(success); err != nil {
		t.Fatalf("zero hits: %v", err)
	}
	if b.state != breakerClosed {
		t.Fatalf("state = %v, want closed after zero hits", b.state)
	}

	for i := 1; i <= 2; i++ {
		err := b.Do(fail)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("post-success failure %d: %v", i, err)
		}
		if b.state == breakerOpen {
			t.Fatalf("opened after %d failures following zero hits", i)
		}
	}
	if err := b.Do(fail); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("third consecutive failure: %v", err)
	}
	if b.state != breakerOpen {
		t.Fatal("want open after three consecutive failures")
	}
	if calls != 6 {
		t.Fatalf("calls = %d, want 6", calls)
	}
}
