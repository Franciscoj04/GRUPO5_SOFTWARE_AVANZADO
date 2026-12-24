// Package metrics expone métricas RED (peticiones, errores, duración) del monolito en formato Prometheus,
// sin dependencias externas (mismo enfoque que el servicio Inventario). El monolito solo servía gRPC en :50051;
// esto añade un puerto HTTP separado (METRICS_ADDR, por defecto :9091) para el scraping.
package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type requestKey struct{ method, code string }

type histogram struct {
	count int64
	sum   float64
	le    []int64
}

// Registry acumula contadores e histogramas por método gRPC.
type Registry struct {
	mu        sync.Mutex
	requests  map[requestKey]int64
	durations map[string]*histogram
}

func NewRegistry() *Registry {
	return &Registry{requests: map[requestKey]int64{}, durations: map[string]*histogram{}}
}

// UnaryServerInterceptor mide cada llamada gRPC unaria.
func (r *Registry) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		r.Observe(info.FullMethod, status.Code(err).String(), time.Since(start).Seconds())
		return resp, err
	}
}

// Observe registra una llamada (público para poder probarlo).
func (r *Registry) Observe(method, code string, seconds float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[requestKey{method, code}]++
	h, ok := r.durations[method]
	if !ok {
		h = &histogram{le: make([]int64, len(durationBuckets))}
		r.durations[method] = h
	}
	h.count++
	h.sum += seconds
	for i, b := range durationBuckets {
		if seconds <= b {
			h.le[i]++
		}
	}
}

// Handler devuelve /metrics. Si db no es nil agrega las órdenes por estado (métrica de negocio).
func (r *Registry) Handler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		orders := map[string]int64{}
		if db != nil {
			if rows, err := db.Query(`SELECT estado, count(*) FROM orders.ordenes GROUP BY estado`); err == nil {
				for rows.Next() {
					var e string
					var n int64
					if rows.Scan(&e, &n) == nil {
						orders[e] = n
					}
				}
				rows.Close()
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintln(w, "# HELP monolito_grpc_server_requests_total Total de solicitudes gRPC.")
		fmt.Fprintln(w, "# TYPE monolito_grpc_server_requests_total counter")
		keys := make([]requestKey, 0, len(r.requests))
		for k := range r.requests {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].method == keys[j].method {
				return keys[i].code < keys[j].code
			}
			return keys[i].method < keys[j].method
		})
		for _, k := range keys {
			fmt.Fprintf(w, "monolito_grpc_server_requests_total{method=%q,code=%q} %d\n", k.method, k.code, r.requests[k])
		}
		fmt.Fprintln(w, "# HELP monolito_grpc_server_request_duration_seconds Duración de solicitudes gRPC.")
		fmt.Fprintln(w, "# TYPE monolito_grpc_server_request_duration_seconds histogram")
		methods := make([]string, 0, len(r.durations))
		for m := range r.durations {
			methods = append(methods, m)
		}
		sort.Strings(methods)
		for _, m := range methods {
			h := r.durations[m]
			for i, b := range durationBuckets {
				fmt.Fprintf(w, "monolito_grpc_server_request_duration_seconds_bucket{method=%q,le=%q} %d\n", m, fmt.Sprintf("%g", b), h.le[i])
			}
			fmt.Fprintf(w, "monolito_grpc_server_request_duration_seconds_bucket{method=%q,le=\"+Inf\"} %d\n", m, h.count)
			fmt.Fprintf(w, "monolito_grpc_server_request_duration_seconds_sum{method=%q} %g\n", m, h.sum)
			fmt.Fprintf(w, "monolito_grpc_server_request_duration_seconds_count{method=%q} %d\n", m, h.count)
		}
		fmt.Fprintln(w, "# HELP monolito_orders Órdenes por estado.")
		fmt.Fprintln(w, "# TYPE monolito_orders gauge")
		states := make([]string, 0, len(orders))
		for s := range orders {
			states = append(states, s)
		}
		sort.Strings(states)
		for _, s := range states {
			fmt.Fprintf(w, "monolito_orders{estado=%q} %d\n", s, orders[s])
		}
	}
}
