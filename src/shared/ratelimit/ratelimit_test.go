package ratelimit

import (
	"context"
	"testing"
	"time"
)

// fakeClock advances only when the limiter sleeps.
type fakeClock struct {
	now   time.Time
	slept time.Duration
}

func newFake(rate int64) (*Limiter, *fakeClock) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	limiter := New(rate)
	limiter.now = func() time.Time { return clock.now }
	limiter.sleep = func(_ context.Context, duration time.Duration) error {
		clock.now = clock.now.Add(duration)
		clock.slept += duration
		return nil
	}
	return limiter, clock
}

func TestUnlimitedNeverWaits(t *testing.T) {
	limiter, clock := newFake(0)
	for range 100 {
		if err := limiter.Wait(context.Background(), 1<<20); err != nil {
			t.Fatal(err)
		}
	}
	if clock.slept != 0 {
		t.Fatalf("slept %s without a limit", clock.slept)
	}
}

func TestLimitSpacesTheBytes(t *testing.T) {
	const rate = 1_000_000
	limiter, clock := newFake(rate)
	for range 40 {
		if err := limiter.Wait(context.Background(), 100_000); err != nil {
			t.Fatal(err)
		}
	}
	// 4 MB at 1 MB/s takes about 4 s, less the first burst of 0.25 s.
	if clock.slept < 3500*time.Millisecond || clock.slept > 4100*time.Millisecond {
		t.Fatalf("slept %s for 4 MB at 1 MB/s", clock.slept)
	}
}

func TestSetRateWhileRunning(t *testing.T) {
	limiter, clock := newFake(1_000)
	limiter.SetRate(0)
	if err := limiter.Wait(context.Background(), 1_000_000); err != nil || clock.slept != 0 {
		t.Fatalf("after removing the limit it slept %s", clock.slept)
	}
	if limiter.Rate() != 0 {
		t.Fatal("rate should read back zero")
	}
}

func TestWaitStopsWithTheContext(t *testing.T) {
	limiter := New(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := limiter.Wait(ctx, 1_000_000); err == nil {
		t.Fatal("a canceled wait returns an error")
	}
}
