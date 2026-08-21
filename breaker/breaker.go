package breaker

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrOpen    = errors.New("breaker: circuit open")
	ErrNilFunc = errors.New("breaker: nil function")
)

type State int

const (
	Closed State = iota
	Open
	HalfOpen
)

func (s State) String() string {
	switch s {
	case Closed:
		return "closed"
	case Open:
		return "open"
	case HalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

type config struct {
	failureThreshold int
	successThreshold int
	openTimeout      time.Duration
	maxHalfOpen      int
}

type Option func(*config)

func WithFailureThreshold(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.failureThreshold = n
		}
	}
}

func WithSuccessThreshold(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.successThreshold = n
		}
	}
}

func WithOpenTimeout(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.openTimeout = d
		}
	}
}

func WithMaxHalfOpen(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.maxHalfOpen = n
		}
	}
}

type Breaker struct {
	mu  sync.Mutex
	cfg config
	now func() time.Time

	state        State
	failures     int
	successes    int
	halfOpenUsed int
	openedAt     time.Time
}

func New(opts ...Option) *Breaker {
	b := &Breaker{
		cfg: config{
			failureThreshold: 5,
			successThreshold: 2,
			openTimeout:      30 * time.Second,
			maxHalfOpen:      1,
		},
		state: Closed,
		now:   time.Now,
	}
	for _, opt := range opts {
		opt(&b.cfg)
	}
	return b
}

func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.current()
}

func (b *Breaker) current() State {
	if b.state == Open && b.now().Sub(b.openedAt) >= b.cfg.openTimeout {
		b.state = HalfOpen
		b.successes = 0
		b.halfOpenUsed = 0
	}
	return b.state
}

func (b *Breaker) Execute(ctx context.Context, fn func(ctx context.Context) error) error {
	if fn == nil {
		return ErrNilFunc
	}
	b.mu.Lock()
	switch b.current() {
	case Open:
		b.mu.Unlock()
		return ErrOpen
	case HalfOpen:
		if b.halfOpenUsed >= b.cfg.maxHalfOpen {
			b.mu.Unlock()
			return ErrOpen
		}
		b.halfOpenUsed++
	}
	b.mu.Unlock()

	err := fn(ctx)

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == HalfOpen {
		b.halfOpenUsed--
	}
	if err != nil {
		b.onFailure()
	} else {
		b.onSuccess()
	}
	return err
}

func (b *Breaker) onFailure() {
	switch b.state {
	case Closed:
		b.failures++
		if b.failures >= b.cfg.failureThreshold {
			b.trip()
		}
	case HalfOpen:
		b.trip()
	}
}

func (b *Breaker) onSuccess() {
	switch b.state {
	case Closed:
		b.failures = 0
	case HalfOpen:
		b.successes++
		if b.successes >= b.cfg.successThreshold {
			b.state = Closed
			b.failures = 0
			b.successes = 0
			b.halfOpenUsed = 0
		}
	}
}

func (b *Breaker) trip() {
	b.state = Open
	b.openedAt = b.now()
	b.failures = 0
	b.successes = 0
	b.halfOpenUsed = 0
}
