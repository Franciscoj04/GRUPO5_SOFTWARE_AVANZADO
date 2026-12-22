package main

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Solo etiquetas acotadas: service, method, code y status. Nunca ids.
var (
	labels   = []string{"service", "method", "code"}
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_requests_total", Help: "Peticiones recibidas.",
	}, labels)
	requestErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_request_errors_total", Help: "Peticiones con error del servidor (5xx).",
	}, labels)
	duration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "ticketera_request_duration_seconds", Help: "Duración de las peticiones.",
		Buckets: []float64{.01, .025, .05, .1, .25, .5, .75, 1, 1.5, 2, 3, 5, 10},
	}, labels)
	ordenes = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_ordenes_creadas_total", Help: "Órdenes procesadas por resultado.",
	}, []string{"status"})
)

const methodCompra = "POST /api/compras"

func initMetrics() {
	// Series en cero desde el arranque para que las consultas no salgan vacías.
	ordenes.WithLabelValues("ok")
	ordenes.WithLabelValues("error")
	requests.WithLabelValues(serviceName, methodCompra, "201")
	requestErrors.WithLabelValues(serviceName, methodCompra, "502")
}

func observe(code int, start time.Time) {
	c := strconv.Itoa(code)
	requests.WithLabelValues(serviceName, methodCompra, c).Inc()
	duration.WithLabelValues(serviceName, methodCompra, c).Observe(time.Since(start).Seconds())
	if code >= 500 {
		requestErrors.WithLabelValues(serviceName, methodCompra, c).Inc()
	}
}
