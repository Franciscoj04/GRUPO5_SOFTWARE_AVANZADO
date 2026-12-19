package resilience

import (
"context"
"errors"
"testing"
"time"

"google.golang.org/grpc/codes"
"google.golang.org/grpc/status"
)

func TestCircuitBreakerAbreYSeRecupera(t *testing.T) {
cb := NewCircuitBreaker("test", 2, 30*time.Millisecond)
unavailable := status.Error(codes.Unavailable, "down")

for i := 0; i < 2; i++ {
_ = Execute(context.Background(), nil, cb, time.Second, 200*time.Millisecond, 1, false, func(context.Context) error {
return unavailable
})
}
if cb.State() != "open" {
t.Fatalf("esperaba estado open, obtuve %s", cb.State())
}
err := Execute(context.Background(), nil, cb, time.Second, 200*time.Millisecond, 3, true, func(context.Context) error {
t.Fatal("no debe invocar la dependencia con el circuito abierto")
return nil
})
if !errors.Is(err, ErrCircuitOpen) {
t.Fatalf("esperaba ErrCircuitOpen, obtuve %v", err)
}

time.Sleep(40 * time.Millisecond)
if err := Execute(context.Background(), nil, cb, time.Second, 200*time.Millisecond, 1, true, func(context.Context) error {
return nil
}); err != nil {
t.Fatalf("esperaba cierre exitoso en half_open, obtuve %v", err)
}
if cb.State() != "closed" {
t.Fatalf("esperaba estado closed, obtuve %s", cb.State())
}
}

func TestErroresNegocioNoAbrenCircuito(t *testing.T) {
cb := NewCircuitBreaker("negocio", 2, time.Second)
for i := 0; i < 5; i++ {
_ = Execute(context.Background(), nil, cb, time.Second, 200*time.Millisecond, 1, false, func(context.Context) error {
return status.Error(codes.FailedPrecondition, "asiento ocupado")
})
}
if cb.State() != "closed" {
t.Fatalf("errores de negocio no deben abrir el circuito, estado=%s", cb.State())
}
}

func TestBulkheadRechazaSaturacion(t *testing.T) {
bh := NewBulkhead("test-bh", 1)
if !bh.Acquire() {
t.Fatal("primer Acquire debió pasar")
}
defer bh.Release()

err := Execute(context.Background(), bh, nil, time.Second, 200*time.Millisecond, 1, true, func(context.Context) error {
return nil
})
if !errors.Is(err, ErrBulkheadFull) {
t.Fatalf("esperaba ErrBulkheadFull, obtuve %v", err)
}
}
