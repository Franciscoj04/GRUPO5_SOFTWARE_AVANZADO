package resilience

import (
"context"
"errors"
"log/slog"
"sync"
"time"

"google.golang.org/grpc/codes"
"google.golang.org/grpc/status"
)

var (
// ErrCircuitOpen se devuelve de inmediato cuando el circuito está abierto.
ErrCircuitOpen = errors.New("circuit breaker abierto")
// ErrBulkheadFull se devuelve de inmediato cuando se alcanzó el límite de concurrencia.
ErrBulkheadFull = errors.New("bulkhead saturado: demasiadas solicitudes en vuelo")
)

type cbState int

const (
stateClosed cbState = iota
stateOpen
stateHalfOpen
)

// CircuitBreaker protege dependencias remotas evitando cascadas de espera cuando fallan o están lentas.
type CircuitBreaker struct {
mu            sync.Mutex
name          string
threshold     int
cooldown      time.Duration
failures      int
state         cbState
openedAt      time.Time
halfOpenProbe bool
}

func NewCircuitBreaker(name string, threshold int, cooldown time.Duration) *CircuitBreaker {
if threshold < 1 {
threshold = 5
}
if cooldown <= 0 {
cooldown = 10 * time.Second
}
return &CircuitBreaker{name: name, threshold: threshold, cooldown: cooldown, state: stateClosed}
}

func (cb *CircuitBreaker) State() string {
cb.mu.Lock()
defer cb.mu.Unlock()
switch cb.state {
case stateOpen:
return "open"
case stateHalfOpen:
return "half_open"
default:
return "closed"
}
}

func (cb *CircuitBreaker) Allow() error {
cb.mu.Lock()
defer cb.mu.Unlock()
switch cb.state {
case stateClosed:
return nil
case stateOpen:
if time.Since(cb.openedAt) >= cb.cooldown {
cb.state = stateHalfOpen
cb.halfOpenProbe = true
slog.Info("circuit breaker en half_open", "breaker", cb.name)
return nil
}
return ErrCircuitOpen
case stateHalfOpen:
if cb.halfOpenProbe {
return ErrCircuitOpen
}
cb.halfOpenProbe = true
return nil
default:
return nil
}
}

func (cb *CircuitBreaker) Record(err error) {
cb.mu.Lock()
defer cb.mu.Unlock()
sysFail := isSystemFailure(err)
if cb.state == stateHalfOpen {
cb.halfOpenProbe = false
if sysFail {
cb.state = stateOpen
cb.openedAt = time.Now()
slog.Warn("circuit breaker reabierto", "breaker", cb.name, "error", err)
return
}
cb.state = stateClosed
cb.failures = 0
slog.Info("circuit breaker cerrado nuevamente", "breaker", cb.name)
return
}
if !sysFail {
cb.failures = 0
return
}
cb.failures++
if cb.failures >= cb.threshold {
cb.state = stateOpen
cb.openedAt = time.Now()
slog.Warn("circuit breaker abierto", "breaker", cb.name, "fallos_consecutivos", cb.failures, "cooldown", cb.cooldown.String())
}
}

// isSystemFailure solo cuenta fallos de transporte, timeout, saturación o servidor interno.
// Errores de negocio (NotFound, FailedPrecondition, InvalidArgument, etc.) no abren el circuito.
func isSystemFailure(err error) bool {
if err == nil {
return false
}
if errors.Is(err, context.DeadlineExceeded) {
return true
}
switch status.Code(err) {
case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Internal, codes.Unknown:
return true
default:
return false
}
}

// Bulkhead acota la concurrencia máxima hacia una dependencia (aislamiento + backpressure).
type Bulkhead struct {
name string
sem  chan struct{}
}

func NewBulkhead(name string, maxConcurrent int) *Bulkhead {
if maxConcurrent < 1 {
maxConcurrent = 16
}
return &Bulkhead{name: name, sem: make(chan struct{}, maxConcurrent)}
}

func (b *Bulkhead) Acquire() bool {
select {
case b.sem <- struct{}{}:
return true
default:
return false
}
}

func (b *Bulkhead) Release() {
<-b.sem
}

// Execute aplica Bulkhead -> CircuitBreaker -> Do (deadlines + reintentos seguros).
func Execute(ctx context.Context, bh *Bulkhead, cb *CircuitBreaker, totalTimeout, attemptTimeout time.Duration, maxAttempts int, idempotent bool, call func(context.Context) error) error {
if bh != nil {
if !bh.Acquire() {
return ErrBulkheadFull
}
defer bh.Release()
}
if cb != nil {
if err := cb.Allow(); err != nil {
return err
}
}
err := Do(ctx, totalTimeout, attemptTimeout, maxAttempts, idempotent, call)
if cb != nil {
cb.Record(err)
}
return err
}
