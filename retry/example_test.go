package retry_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/44tl/respe/retry"
)

func ExampleDo() {
	attempts := 0
	err := retry.Do(context.Background(), func(context.Context, int) error {
		attempts++
		if attempts < 3 {
			return errors.New("transient")
		}
		return nil
	}, retry.WithMaxAttempts(5), retry.WithBackoff(retry.Constant(time.Millisecond)))
	fmt.Println(err, attempts)
	// Output: <nil> 3
}

func ExampleExponential() {
	b := retry.Exponential(100*time.Millisecond, time.Second, 2)
	fmt.Println(b.Next(0), b.Next(1), b.Next(2))
	// Output: 100ms 200ms 400ms
}
