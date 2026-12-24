package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerExponeRED(t *testing.T) {
	r := NewRegistry()
	r.Observe("/ticketera.TicketeraService/CrearOrden", "OK", 0.02)
	r.Observe("/ticketera.TicketeraService/CrearOrden", "Internal", 0.7)
	rec := httptest.NewRecorder()
	r.Handler(nil)(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`monolito_grpc_server_requests_total{method="/ticketera.TicketeraService/CrearOrden",code="OK"} 1`,
		`monolito_grpc_server_requests_total{method="/ticketera.TicketeraService/CrearOrden",code="Internal"} 1`,
		`_request_duration_seconds_count{method="/ticketera.TicketeraService/CrearOrden"} 2`,
		`le="0.025"} 1`, `le="+Inf"} 2`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("falta %q en:\n%s", want, body)
		}
	}
}
