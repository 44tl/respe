package breaker_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/44tl/respe/breaker"
)

func ExampleBreaker() {
	b := breaker.New(breaker.WithFailureThreshold(3))
	err := b.Execute(context.Background(), func(context.Context) error {
		return errors.New("boom")
	})
	fmt.Println(err, b.State())
	// Output: boom closed
}

func ExampleState_String() {
	fmt.Println(breaker.Open, breaker.Closed, breaker.HalfOpen)
	// Output: open closed half-open
}
