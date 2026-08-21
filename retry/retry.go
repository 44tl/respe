package retry

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

var ErrNilFunc = errors.New("retry: nil function")

type Func func(ctx context.Context, attempt int) error

type Backoff interface {
	Next(attempt int) time.Duration
}

type config struct {
	maxAttempts int
	backoff     Backoff
	jitter      float64
	retryIf     func(error) bool
	onRetry     func(attempt int, err error, delay time.Duration)
}

type Option func(*config)

func WithMaxAttempts(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.maxAttempts = n
		}
	}
}

func WithBackoff(b Backoff) Option {
	return func(c *config) {
		if b != nil {
			c.backoff = b
		}
	}
}

func WithJitter(fraction float64) Option {
	return func(c *config) {
		if fraction >= 0 && fraction <= 1 {
			c.jitter = fraction
		}
	}
}

func WithRetryIf(f func(error) bool) Option {
	return func(c *config) {
		if f != nil {
			c.retryIf = f
		}
	}
}

func WithOnRetry(f func(attempt int, err error, delay time.Duration)) Option {
	return func(c *config) {
		if f != nil {
			c.onRetry = f
		}
	}
}

func Do(ctx context.Context, fn Func, opts ...Option) error {
	if fn == nil {
		return ErrNilFunc
	}
	cfg := &config{
		maxAttempts: 5,
		backoff:     Exponential(100*time.Millisecond, 10*time.Second, 2),
	}
	for _, opt := range opts {
		opt(cfg)
	}

	var lastErr error
	for attempt := 0; attempt < cfg.maxAttempts; attempt++ {
		if attempt > 0 {
			delay := applyJitter(cfg.backoff.Next(attempt-1), cfg.jitter)
			if cfg.onRetry != nil {
				cfg.onRetry(attempt-1, lastErr, delay)
			}
			if err := sleep(ctx, delay); err != nil {
				return err
			}
		}

		err := fn(ctx, attempt)
		if err == nil {
			return nil
		}
		lastErr = err

		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if cfg.retryIf != nil && !cfg.retryIf(err) {
			return err
		}
	}
	return lastErr
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-t.C:
		return nil
	}
}

func applyJitter(d time.Duration, fraction float64) time.Duration {
	if d <= 0 || fraction <= 0 {
		return d
	}
	spread := float64(d) * fraction
	return time.Duration(float64(d) - spread + 2*spread*rand.Float64())
}

type constant struct {
	d time.Duration
}

func Constant(d time.Duration) Backoff { return constant{d} }

func (c constant) Next(int) time.Duration { return c.d }

type exponential struct {
	initial time.Duration
	max     time.Duration
	factor  float64
}

func Exponential(initial, max time.Duration, factor float64) Backoff {
	if initial <= 0 {
		initial = time.Millisecond
	}
	if factor < 1 {
		factor = 1
	}
	return exponential{initial, max, factor}
}

func (e exponential) Next(attempt int) time.Duration {
	d := float64(e.initial)
	for i := 0; i < attempt; i++ {
		d *= e.factor
		if d >= float64(e.max) {
			return e.max
		}
	}
	if d > float64(e.max) {
		return e.max
	}
	return time.Duration(d)
}

type jittered struct {
	b        Backoff
	fraction float64
}

func Jitter(b Backoff, fraction float64) Backoff {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	return jittered{b, fraction}
}

func (j jittered) Next(attempt int) time.Duration {
	return applyJitter(j.b.Next(attempt), j.fraction)
}
