package main

import (
	"context"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

const serviceName = "inventario"

var (
	requestCount = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_requests_total",
		Help: "Peticiones gRPC recibidas por servicio, método y código.",
	}, []string{"service", "method", "code"})
	requestErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_request_errors_total",
		Help: "Peticiones gRPC que terminaron con error.",
	}, []string{"service", "method", "code"})
	requestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ticketera_request_duration_seconds",
		Help:    "Duración de peticiones gRPC.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, .75, 1, 1.5, 2, 3, 5, 10},
	}, []string{"service", "method", "code"})
	reservas = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_inventario_reservas_total",
		Help: "Resultado de las reservas de asiento.",
	}, []string{"status"})
)

// methodName convierte la ruta gRPC en un valor acotado, por ejemplo ReservarAsiento.
func methodName(fullMethod string) string {
	if i := strings.LastIndex(fullMethod, "/"); i >= 0 && i < len(fullMethod)-1 {
		return fullMethod[i+1:]
	}
	return "unknown"
}

// redInterceptor mide todas las llamadas incluyendo el tiempo de la lógica de negocio.
func redInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	started := time.Now()
	response, err := handler(ctx, req)
	code := status.Code(err).String()
	method := methodName(info.FullMethod)
	requestCount.WithLabelValues(serviceName, method, code).Inc()
	requestDuration.WithLabelValues(serviceName, method, code).Observe(time.Since(started).Seconds())
	if err != nil {
		requestErrors.WithLabelValues(serviceName, method, code).Inc()
	}
	return response, err
}

func initMetrics() {
	requestCount.WithLabelValues(serviceName, "ReservarAsiento", "OK")
	requestCount.WithLabelValues(serviceName, "ReservarAsiento", "Unavailable")
	requestErrors.WithLabelValues(serviceName, "ReservarAsiento", "Unavailable")
	requestDuration.WithLabelValues(serviceName, "ReservarAsiento", "OK")
	requestDuration.WithLabelValues(serviceName, "ReservarAsiento", "Unavailable")
	reservas.WithLabelValues("reserved")
	reservas.WithLabelValues("rejected")
	reservas.WithLabelValues("error")
}
