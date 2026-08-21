package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errFail = errors.New("fail")

type spyBackoff struct {
	durations []time.Duration
	calls     int
}

func (s *spyBackoff) Next(int) time.Duration {
	d := s.durations[min(s.calls, len(s.durations)-1)]
	s.calls++
	return d
}

func TestDoNilFunc(t *testing.T) {
	err := Do(context.Background(), nil)
	if !errors.Is(err, ErrNilFunc) {
		t.Fatalf("err = %v, want ErrNilFunc", err)
	}
}

func TestDoSucceedsFirstTry(t *testing.T) {
	calls := 0
	err := Do(context.Background(), func(context.Context, int) error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestDoRetriesUntilSuccess(t *testing.T) {
	calls := 0
	backoff := &spyBackoff{durations: []time.Duration{0}}
	err := Do(context.Background(), func(_ context.Context, attempt int) error {
		calls++
		if attempt < 2 {
			return errFail
		}
		return nil
	}, WithMaxAttempts(5), WithBackoff(backoff))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
	if backoff.calls != 2 {
		t.Fatalf("backoff calls = %d, want 2", backoff.calls)
	}
}

func TestDoReturnsLastError(t *testing.T) {
	calls := 0
	err := Do(context.Background(), func(context.Context, int) error {
		calls++
		return errFail
	}, WithMaxAttempts(3), WithBackoff(Constant(0)))
	if !errors.Is(err, errFail) {
		t.Fatalf("err = %v, want %v", err, errFail)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestDoStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, func(context.Context, int) error { return errFail },
		WithMaxAttempts(10), WithBackoff(Constant(time.Hour)))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestDoContextCancelledDuringSleep(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	err := Do(ctx, func(context.Context, int) error { return errFail },
		WithMaxAttempts(3), WithBackoff(Constant(time.Minute)))
	elapsed := time.Since(start)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed > time.Minute {
		t.Fatalf("took %v, should have returned early on cancel", elapsed)
	}
}

func TestDoRetryIf(t *testing.T) {
	calls := 0
	err := Do(context.Background(), func(context.Context, int) error {
		calls++
		return errFail
	}, WithMaxAttempts(10), WithBackoff(Constant(0)), WithRetryIf(func(error) bool {
		return false
	}))
	if !errors.Is(err, errFail) {
		t.Fatalf("err = %v, want %v", err, errFail)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no retry allowed)", calls)
	}
}

func TestDoOnRetryCallback(t *testing.T) {
	type record struct {
		attempt int
		err     error
		delay   time.Duration
	}
	var got []record
	Do(context.Background(), func(context.Context, int) error { return errFail },
		WithMaxAttempts(3), WithBackoff(Constant(5*time.Millisecond)),
		WithOnRetry(func(attempt int, err error, delay time.Duration) {
			got = append(got, record{attempt, err, delay})
		}))
	if len(got) != 2 {
		t.Fatalf("onRetry called %d times, want 2", len(got))
	}
	for i, r := range got {
		if r.attempt != i || r.err != errFail || r.delay != 5*time.Millisecond {
			t.Fatalf("got[%d] = %+v", i, r)
		}
	}
}

func TestExponentialBackoff(t *testing.T) {
	b := Exponential(100*time.Millisecond, 1*time.Second, 2)
	want := []time.Duration{
		100 * time.Millisecond,
		200 * time.Millisecond,
		400 * time.Millisecond,
		800 * time.Millisecond,
		1 * time.Second,
		1 * time.Second,
	}
	for i, w := range want {
		if got := b.Next(i); got != w {
			t.Errorf("Next(%d) = %v, want %v", i, got, w)
		}
	}
}

func TestConstantBackoff(t *testing.T) {
	b := Constant(50 * time.Millisecond)
	for i := range 3 {
		if got := b.Next(i); got != 50*time.Millisecond {
			t.Errorf("Next(%d) = %v, want 50ms", i, got)
		}
	}
}

func TestJitterBounds(t *testing.T) {
	base := 100 * time.Millisecond
	j := Jitter(Constant(base), 0.25)
	for range 1000 {
		got := j.Next(0)
		if got < 75*time.Millisecond || got > 125*time.Millisecond {
			t.Fatalf("jittered duration %v outside [75ms, 125ms]", got)
		}
	}
}

func BenchmarkDoSuccess(b *testing.B) {
	ctx := context.Background()
	for b.Loop() {
		_ = Do(ctx, func(context.Context, int) error { return nil }, WithMaxAttempts(1))
	}
}

func BenchmarkExponentialNext(b *testing.B) {
	bk := Exponential(time.Millisecond, time.Second, 2)
	for b.Loop() {
		_ = bk.Next(b.N % 20)
	}
}
