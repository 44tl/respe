package breaker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

var errFail = errors.New("fail")

func TestExecuteNilFunc(t *testing.T) {
	b := New()
	err := b.Execute(context.Background(), nil)
	if !errors.Is(err, ErrNilFunc) {
		t.Fatalf("err = %v, want ErrNilFunc", err)
	}
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed (nil call must not count as failure)", b.State())
	}
}

func TestStartsClosed(t *testing.T) {
	b := New()
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed", b.State())
	}
}

func TestTripsAfterThreshold(t *testing.T) {
	b := New(WithFailureThreshold(3))
	for range 2 {
		_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	}
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed after 2 failures", b.State())
	}
	_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	if b.State() != Open {
		t.Fatalf("state = %v, want open after 3 failures", b.State())
	}
}

func TestOpenRejectsImmediately(t *testing.T) {
	b := New(WithFailureThreshold(1))
	_ = b.Execute(context.Background(), func(context.Context) error { return errFail })

	called := false
	err := b.Execute(context.Background(), func(context.Context) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrOpen) {
		t.Fatalf("err = %v, want ErrOpen", err)
	}
	if called {
		t.Fatal("function should not have been called while open")
	}
}

func TestSuccessResetsFailureCount(t *testing.T) {
	b := New(WithFailureThreshold(3))
	for range 2 {
		_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	}
	_ = b.Execute(context.Background(), func(context.Context) error { return nil })
	for range 2 {
		_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	}
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed (success reset the count)", b.State())
	}
}

func TestHalfOpenTransitionAndRecovery(t *testing.T) {
	now := time.Unix(0, 0)
	b := New(
		WithFailureThreshold(1),
		WithOpenTimeout(10*time.Second),
		WithSuccessThreshold(2),
	)
	b.now = func() time.Time { return now }

	_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	if b.State() != Open {
		t.Fatalf("state = %v, want open", b.State())
	}

	now = now.Add(11 * time.Second)
	if b.State() != HalfOpen {
		t.Fatalf("state = %v, want half-open after timeout", b.State())
	}

	_ = b.Execute(context.Background(), func(context.Context) error { return nil })
	if b.State() != HalfOpen {
		t.Fatalf("state = %v, want half-open after 1 success", b.State())
	}
	_ = b.Execute(context.Background(), func(context.Context) error { return nil })
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed after 2 successes", b.State())
	}
}

func TestHalfOpenFailureReopens(t *testing.T) {
	now := time.Unix(0, 0)
	b := New(WithFailureThreshold(1), WithOpenTimeout(time.Second))
	b.now = func() time.Time { return now }

	_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	now = now.Add(2 * time.Second)
	_ = b.State()

	err := b.Execute(context.Background(), func(context.Context) error { return errFail })
	if err == nil {
		t.Fatal("expected probe failure to propagate")
	}
	if b.State() != Open {
		t.Fatalf("state = %v, want open after failed probe", b.State())
	}
}

func TestHalfOpenLimitsProbes(t *testing.T) {
	now := time.Unix(0, 0)
	b := New(WithFailureThreshold(1), WithOpenTimeout(time.Second), WithMaxHalfOpen(1))
	b.now = func() time.Time { return now }

	_ = b.Execute(context.Background(), func(context.Context) error { return errFail })
	now = now.Add(2 * time.Second)
	_ = b.State()

	started := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_ = b.Execute(context.Background(), func(context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	err := b.Execute(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, ErrOpen) {
		t.Fatalf("err = %v, want ErrOpen for concurrent probe", err)
	}
	close(release)
}

func TestConcurrentExecute(t *testing.T) {
	b := New(WithFailureThreshold(1000))
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = b.Execute(context.Background(), func(context.Context) error {
				if i%2 == 0 {
					return errFail
				}
				return nil
			})
		}()
	}
	wg.Wait()
}

func BenchmarkExecuteClosed(b *testing.B) {
	br := New(WithFailureThreshold(1 << 30))
	ctx := context.Background()
	for b.Loop() {
		_ = br.Execute(ctx, func(context.Context) error { return nil })
	}
}
