# respe

[![CI](https://github.com/44tl/respe/actions/workflows/ci.yml/badge.svg)](https://github.com/44tl/respe/actions/workflows/ci.yml)
[![No AI](https://raw.githubusercontent.com/nuxy/no-ai-badge/master/badge.svg)](https://github.com/nuxy/no-ai-badge)

Your service is calling an API that times out, a downstream that dies randomly, and everything hammers it the second it recovers. respe is three small tools for exactly that: retries with backoff, a circuit breaker, and rate limiting.

Zero dependencies. Standard library only. Race-tested.

```sh
go get github.com/44tl/respe
```

## retry

Stop hammering a dead API. Give up like a normal person after 5 tries.

```go
err := retry.Do(ctx, func(ctx context.Context, attempt int) error {
    return callFlakyAPI(ctx)
},
    retry.WithMaxAttempts(5),
    retry.WithBackoff(retry.Exponential(100*time.Millisecond, 10*time.Second, 2)),
    retry.WithJitter(0.2),
)
```

Context cancelled mid-backoff? It stops immediately and returns the cause. Non-retryable error? Pass `retry.WithRetryIf` and it bails on the first one.

## breaker

When the downstream is fully dead, stop calling it. After 5 straight failures the breaker opens and calls fail instantly instead of piling up timeouts. After 30s it lets a probe through to check if things healed.

```go
b := breaker.New(
    breaker.WithFailureThreshold(5),
    breaker.WithOpenTimeout(30*time.Second),
)

err := b.Execute(ctx, callDownstream)
if errors.Is(err, breaker.ErrOpen) {
    return ErrDownstreamDown
}
```

## ratelimit

Classic token bucket. 100 events per second, bursts up to 20.

```go
l := ratelimit.New(100, 20)

if !l.Allow() {
    return ErrTooBusy
}
```

Or block until a token frees up with `l.Wait(ctx)` — respects cancellation.

## notes

- Bad input fails fast with errors (`ErrNilFunc`, `ErrExceedsBurst`), never panics.
- Breaker and limiter take injectable clocks, so tests don't sleep.
- Everything runs under `-race` in CI on Go 1.24 → current.
