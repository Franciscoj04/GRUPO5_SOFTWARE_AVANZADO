package resilience

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDoDoesNotRetryNonIdempotentCall(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), time.Second, time.Second, 3, false, func(context.Context) error {
		attempts++
		return status.Error(codes.Unavailable, "not available")
	})
	if status.Code(err) != codes.Unavailable || attempts != 1 {
		t.Fatalf("error=%v attempts=%d; expected one non-idempotent attempt", err, attempts)
	}
}

func TestDoRetriesIdempotentCall(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), time.Second, time.Second, 3, true, func(context.Context) error {
		attempts++
		if attempts < 2 {
			return status.Error(codes.Unavailable, "not available")
		}
		return nil
	})
	if err != nil || attempts != 2 {
		t.Fatalf("error=%v attempts=%d; expected success on retry", err, attempts)
	}
}

func TestDoHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, time.Second, time.Second, 3, true, func(context.Context) error {
		return errors.New("must not be called")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
