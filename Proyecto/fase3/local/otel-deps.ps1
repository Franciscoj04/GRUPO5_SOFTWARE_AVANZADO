# Ejecutar una vez desde fase3: agrega las dependencias a go.mod y go.sum de ambos servicios.
foreach ($dir in "monolito", "services/inventory") {
    docker run --rm -v "${PWD}/${dir}:/src" -w /src golang:1.27-alpine sh -c "go get go.opentelemetry.io/otel@v1.38.0 go.opentelemetry.io/otel/sdk@v1.38.0 go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc@v1.38.0 go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc@v0.63.0 && go mod tidy -e"
    if ($LASTEXITCODE -ne 0) { throw "fallo en $dir" }
}
