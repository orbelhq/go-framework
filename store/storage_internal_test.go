package store

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheEndOfATransactionOnAFrozenServerHoldsNoRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		thawed := make(chan struct{})
		defer close(thawed)

		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()

		start := time.Now()
		err := ended(ctx, func() error {
			<-thawed

			return nil
		})

		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Second {
			t.Errorf("a commit that never ends = %v after %s, want the end of its context", err, time.Since(start))
		}
	})
}
