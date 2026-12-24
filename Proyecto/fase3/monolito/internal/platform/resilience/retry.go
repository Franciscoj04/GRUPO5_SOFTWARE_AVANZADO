package resilience

import (
"context"
"errors"
"math/rand"
"time"

"google.golang.org/grpc/codes"
"google.golang.org/grpc/status"
)

func Do(ctx context.Context, totalTimeout, attemptTimeout time.Duration, maxAttempts int, idempotent bool, call func(context.Context) error) error {
if maxAttempts < 1 {
maxAttempts = 1
}
if !idempotent {
maxAttempts = 1
}
callCtx, cancel := context.WithTimeout(ctx, totalTimeout)
defer cancel()
if err := callCtx.Err(); err != nil {
return err
}

var err error
for attempt := 1; attempt <= maxAttempts; attempt++ {
attemptCtx, attemptCancel := context.WithTimeout(callCtx, attemptTimeout)
err = call(attemptCtx)
attemptCancel()
if err == nil || !retryable(err) || attempt == maxAttempts || callCtx.Err() != nil {
return err
}
delay := 50 * time.Millisecond
for backoffAttempt := 1; backoffAttempt < attempt && delay < 250*time.Millisecond; backoffAttempt++ {
delay *= 2
}
delay = time.Duration(float64(delay) * (0.75 + rand.Float64()*0.5))
if delay > 250*time.Millisecond {
delay = 250 * time.Millisecond
}
timer := time.NewTimer(delay)
select {
case <-callCtx.Done():
timer.Stop()
return callCtx.Err()
case <-timer.C:
}
}
return err
}

func retryable(err error) bool {
if errors.Is(err, ErrCircuitOpen) || errors.Is(err, ErrBulkheadFull) {
return false
}
switch status.Code(err) {
case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
return true
default:
return false
}
}
