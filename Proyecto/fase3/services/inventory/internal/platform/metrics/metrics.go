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

type requestKey struct {
	method string
	code   string
}

type histogram struct {
	count int64
	sum   float64
	le    []int64
}

type Registry struct {
	mu        sync.Mutex
	requests  map[requestKey]int64
	durations map[string]*histogram
}

func NewRegistry() *Registry {
	return &Registry{requests: map[requestKey]int64{}, durations: map[string]*histogram{}}
}

func (r *Registry) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		r.observe(info.FullMethod, status.Code(err).String(), time.Since(start).Seconds())
		return resp, err
	}
}

func (r *Registry) observe(method, code string, seconds float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[requestKey{method: method, code: code}]++
	h, ok := r.durations[method]
	if !ok {
		h = &histogram{le: make([]int64, len(durationBuckets))}
		r.durations[method] = h
	}
	h.count++
	h.sum += seconds
	for i, bucket := range durationBuckets {
		if seconds <= bucket {
			h.le[i]++
		}
	}
}

func (r *Registry) ServeHTTP(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		var libres, reservados, vendidos int64
		err := db.QueryRow(`
			SELECT count(*) FILTER (WHERE estado = 'LIBRE'),
			       count(*) FILTER (WHERE estado = 'RESERVADO'),
			       count(*) FILTER (WHERE estado = 'VENDIDO')
			FROM inventory.asientos`).Scan(&libres, &reservados, &vendidos)
		if err != nil {
			http.Error(w, "no se pudieron consultar métricas de inventario", http.StatusServiceUnavailable)
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintln(w, "# HELP inventory_grpc_server_requests_total Total de solicitudes gRPC.")
		fmt.Fprintln(w, "# TYPE inventory_grpc_server_requests_total counter")
		keys := make([]requestKey, 0, len(r.requests))
		for key := range r.requests {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].method == keys[j].method {
				return keys[i].code < keys[j].code
			}
			return keys[i].method < keys[j].method
		})
		for _, key := range keys {
			fmt.Fprintf(w, "inventory_grpc_server_requests_total{method=%q,code=%q} %d\n",
				key.method, key.code, r.requests[key])
		}
		fmt.Fprintln(w, "# HELP inventory_grpc_server_request_duration_seconds Duración de solicitudes gRPC.")
		fmt.Fprintln(w, "# TYPE inventory_grpc_server_request_duration_seconds histogram")
		methods := make([]string, 0, len(r.durations))
		for method := range r.durations {
			methods = append(methods, method)
		}
		sort.Strings(methods)
		for _, method := range methods {
			h := r.durations[method]
			for i, bucket := range durationBuckets {
				fmt.Fprintf(w, "inventory_grpc_server_request_duration_seconds_bucket{method=%q,le=%q} %d\n",
					method, fmt.Sprintf("%g", bucket), h.le[i])
			}
			fmt.Fprintf(w, "inventory_grpc_server_request_duration_seconds_bucket{method=%q,le=\"+Inf\"} %d\n", method, h.count)
			fmt.Fprintf(w, "inventory_grpc_server_request_duration_seconds_sum{method=%q} %g\n", method, h.sum)
			fmt.Fprintf(w, "inventory_grpc_server_request_duration_seconds_count{method=%q} %d\n", method, h.count)
		}
		fmt.Fprintln(w, "# HELP inventory_seats Asientos en la proyección CQRS por estado.")
		fmt.Fprintln(w, "# TYPE inventory_seats gauge")
		fmt.Fprintf(w, "inventory_seats{state=\"LIBRE\"} %d\n", libres)
		fmt.Fprintf(w, "inventory_seats{state=\"RESERVADO\"} %d\n", reservados)
		fmt.Fprintf(w, "inventory_seats{state=\"VENDIDO\"} %d\n", vendidos)
	}
}
