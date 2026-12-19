// Package ratelimit is the shared speed limit of the transfers: one token
// bucket per direction that every worker draws from.
package ratelimit

import (
	"context"
	"sync"
	"time"
)

// burstSeconds is how much unused rate the bucket keeps, in seconds of the
// limit.
const burstSeconds = 0.25

// minimumBurst keeps small limits from stalling on one buffer.
const minimumBurst = 32 * 1024

// Limiter hands out bytes at a rate. A rate of zero is unlimited. It is safe
// for concurrent use and its rate can change while it is used.
type Limiter struct {
	mutex          sync.Mutex
	bytesPerSecond int64
	available      float64
	last           time.Time
	now            func() time.Time
	sleep          func(ctx context.Context, duration time.Duration) error
}

// New returns a limiter at the given rate.
func New(bytesPerSecond int64) *Limiter {
	return &Limiter{bytesPerSecond: bytesPerSecond, now: time.Now, sleep: sleepContext}
}

// SetRate changes the rate; zero removes the limit.
func (limiter *Limiter) SetRate(bytesPerSecond int64) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	limiter.bytesPerSecond = max(0, bytesPerSecond)
	limiter.available = 0
	limiter.last = limiter.now()
}

// Rate returns the rate in bytes per second, zero when unlimited.
func (limiter *Limiter) Rate() int64 {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	return limiter.bytesPerSecond
}

// Wait blocks until count bytes may pass.
func (limiter *Limiter) Wait(ctx context.Context, count int) error {
	for {
		delay := limiter.reserve(count)
		if delay <= 0 {
			return nil
		}
		if err := limiter.sleep(ctx, delay); err != nil {
			return err
		}
	}
}

// reserve takes the bytes if the bucket holds them and returns zero, or
// returns how long to wait before trying again.
func (limiter *Limiter) reserve(count int) time.Duration {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	if limiter.bytesPerSecond <= 0 {
		return 0
	}
	now := limiter.now()
	if limiter.last.IsZero() {
		limiter.last = now
	}
	rate := float64(limiter.bytesPerSecond)
	burst := max(rate*burstSeconds, minimumBurst, float64(count))
	limiter.available = min(burst, limiter.available+now.Sub(limiter.last).Seconds()*rate)
	limiter.last = now
	if limiter.available >= float64(count) {
		limiter.available -= float64(count)
		return 0
	}
	missing := float64(count) - limiter.available
	return time.Duration(missing / rate * float64(time.Second))
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
