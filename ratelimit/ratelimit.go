package ratelimit

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

var ErrExceedsBurst = errors.New("ratelimit: request exceeds burst size")

type Limiter struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
	now    func() time.Time
}

func New(eventsPerSecond float64, burst int) *Limiter {
	if !(eventsPerSecond > 0) || math.IsInf(eventsPerSecond, 0) {
		eventsPerSecond = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &Limiter{
		rate:   eventsPerSecond,
		burst:  float64(burst),
		tokens: float64(burst),
		now:    time.Now,
	}
}

func (l *Limiter) refill() {
	t := l.now()
	elapsed := t.Sub(l.last).Seconds()
	if elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
	}
	l.last = t
}

func (l *Limiter) Allow() bool {
	return l.AllowN(1)
}

func (l *Limiter) AllowN(n int) bool {
	if n < 0 {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refill()
	if l.tokens >= float64(n) {
		l.tokens -= float64(n)
		return true
	}
	return false
}

func (l *Limiter) Reserve() (time.Duration, bool) {
	return l.ReserveN(1)
}

func (l *Limiter) ReserveN(n int) (time.Duration, bool) {
	if n < 0 || float64(n) > l.burst {
		return 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refill()
	deficit := float64(n) - l.tokens
	l.tokens -= float64(n)
	if deficit <= 0 {
		return 0, true
	}
	secs := deficit / l.rate
	if maxSecs := float64(math.MaxInt64) / float64(time.Second); secs > maxSecs {
		secs = maxSecs
	}
	return time.Duration(secs * float64(time.Second)), true
}

func (l *Limiter) Wait(ctx context.Context) error {
	return l.WaitN(ctx, 1)
}

func (l *Limiter) WaitN(ctx context.Context, n int) error {
	delay, ok := l.ReserveN(n)
	if !ok {
		return ErrExceedsBurst
	}
	if delay <= 0 {
		return nil
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-t.C:
		return nil
	}
}
