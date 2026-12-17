package bootstrap

import (
	"strings"
	"testing"
)

func TestRegistrarRequiresRemoteInventory(t *testing.T) {
	t.Setenv("INVENTORY_GRPC_TARGET", "")

	_, err := Registrar(nil, nil)
	if err == nil || !strings.Contains(err.Error(), "INVENTORY_GRPC_TARGET") {
		t.Fatalf("Registrar() error = %v, want required remote inventory target", err)
	}
}
