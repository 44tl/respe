package ratelimit

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"
)

func TestAllowBurst(t *testing.T) {
	l := New(100, 5)
	for range 5 {
		if !l.Allow() {
			t.Fatal("expected Allow within burst")
		}
	}
	if l.Allow() {
		t.Fatal("expected denial after burst exhausted")
	}
}

func TestAllowRefillsOverTime(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(10, 1)
	l.now = func() time.Time { return now }

	if !l.Allow() {
		t.Fatal("first Allow should pass")
	}
	if l.Allow() {
		t.Fatal("second immediate Allow should fail")
	}

	now = now.Add(100 * time.Millisecond)
	if !l.Allow() {
		t.Fatal("Allow should pass after refill interval")
	}
}

func TestReserveReturnsDelay(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(10, 1)
	l.now = func() time.Time { return now }

	_, _ = l.Reserve()
	delay, ok := l.Reserve()
	if !ok {
		t.Fatal("expected reservation to succeed")
	}
	if delay != 100*time.Millisecond {
		t.Fatalf("delay = %v, want 100ms", delay)
	}
}

func TestNewNonFiniteRate(t *testing.T) {
	now := time.Unix(0, 0)
	for _, rate := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -5} {
		l := New(rate, 2)
		l.now = func() time.Time { return now }
		first, second := l.Allow(), l.Allow()
		if !first || !second {
			t.Fatalf("rate %v: expected two Allows within burst", rate)
		}
		if l.Allow() {
			t.Fatalf("rate %v: expected denial after burst exhausted", rate)
		}
	}
}

func TestReserveTinyRateDoesNotOverflow(t *testing.T) {
	l := New(1e-9, 1)
	if !l.Allow() {
		t.Fatal("first Allow should pass")
	}
	delay, ok := l.Reserve()
	if !ok {
		t.Fatal("expected reservation to succeed")
	}
	if delay <= 0 {
		t.Fatalf("delay = %v, want positive (int64 overflow produced a negative duration)", delay)
	}
}

func TestReserveNExceedingBurstFails(t *testing.T) {
	l := New(10, 2)
	if _, ok := l.ReserveN(3); ok {
		t.Fatal("expected ReserveN(3) to fail with burst 2")
	}
}

func TestWaitNBlocksUntilRefill(t *testing.T) {
	l := New(200, 1)
	if !l.Allow() {
		t.Fatal("first Allow should pass")
	}
	start := time.Now()
	if err := l.Wait(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed < 4*time.Millisecond {
		t.Fatalf("returned too early: %v", elapsed)
	}
}

func TestWaitContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l := New(0.001, 1)
	_ = l.Allow()
	if err := l.Wait(ctx); err == nil {
		t.Fatal("expected context error from Wait on cancelled ctx")
	}
}

func TestConcurrentAllow(t *testing.T) {
	l := New(0.000001, 50)
	var mu sync.Mutex
	granted := 0
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow() {
				mu.Lock()
				granted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if granted > 50 {
		t.Fatalf("granted = %d, want <= 50 (burst)", granted)
	}
}

func BenchmarkAllow(b *testing.B) {
	l := New(1e9, 1<<30)
	for b.Loop() {
		l.Allow()
	}
}

func BenchmarkAllowContended(b *testing.B) {
	l := New(1e9, 1<<30)
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			l.Allow()
		}
	})
}
