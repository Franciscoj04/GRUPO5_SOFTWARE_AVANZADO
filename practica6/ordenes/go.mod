module ticketera-ordenes

go 1.23

require (
	github.com/confluentinc/confluent-kafka-go/v2 v2.6.1
	github.com/google/uuid v1.6.0
	github.com/linkedin/goavro/v2 v2.13.0
	github.com/prometheus/client_golang v1.20.5
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.59.0
	go.opentelemetry.io/otel v1.34.0
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc v1.34.0
	go.opentelemetry.io/otel/sdk v1.34.0
	go.opentelemetry.io/otel/trace v1.34.0
	google.golang.org/grpc v1.69.4
	google.golang.org/protobuf v1.36.3
)
