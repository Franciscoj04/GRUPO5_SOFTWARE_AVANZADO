package grpc

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestInternalTokenInterceptor(t *testing.T) {
	tests := []struct {
		name     string
		token    string
		wantCode codes.Code
		wantCall bool
	}{
		{name: "missing token", wantCode: codes.Unauthenticated},
		{name: "wrong token", token: "wrong", wantCode: codes.Unauthenticated},
		{name: "valid token", token: "shared-secret", wantCode: codes.OK, wantCall: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.token != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("x-inventory-internal-token", tt.token))
			}
			called := false
			_, err := InternalTokenInterceptor("shared-secret")(
				ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/ticketera.InventoryService/ConfirmarReserva"},
				func(context.Context, any) (any, error) {
					called = true
					return nil, nil
				},
			)
			if status.Code(err) != tt.wantCode {
				t.Fatalf("status = %s, want %s", status.Code(err), tt.wantCode)
			}
			if called != tt.wantCall {
				t.Fatalf("handler called = %t, want %t", called, tt.wantCall)
			}
		})
	}
}
