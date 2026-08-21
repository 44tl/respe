package ratelimit_test

import (
	"context"
	"fmt"

	"github.com/44tl/respe/ratelimit"
)

func ExampleLimiter_Allow() {
	l := ratelimit.New(10, 3)
	for range 4 {
		fmt.Print(l.Allow(), " ")
	}
	// Output: true true true false
}

func ExampleLimiter_Wait() {
	l := ratelimit.New(1000, 1)
	_ = l.Allow()
	err := l.Wait(context.Background())
	fmt.Println(err == nil)
	// Output: true
}
