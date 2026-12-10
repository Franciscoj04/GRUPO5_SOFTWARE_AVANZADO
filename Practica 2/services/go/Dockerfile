FROM golang:1.23-bookworm AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends protobuf-compiler ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY proto /src/proto
COPY services/go/go.mod /src/services/go/go.mod
RUN cd /src/services/go \
    && go mod download \
    && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.1 \
    && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1 \
    && CGO_ENABLED=0 go install github.com/grpc-ecosystem/grpc-health-probe@v0.4.27

COPY services/go /src/services/go
RUN mkdir -p /src/services/go/internal/gen/eventospb \
    && protoc -I /src/proto \
       --plugin=protoc-gen-go=/go/bin/protoc-gen-go \
       --plugin=protoc-gen-go-grpc=/go/bin/protoc-gen-go-grpc \
       --go_out=paths=source_relative:/src/services/go/internal/gen/eventospb \
       --go-grpc_out=paths=source_relative:/src/services/go/internal/gen/eventospb \
       /src/proto/evento.proto \
    && cd /src/services/go \
    && go mod tidy \
    && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/eventos-server ./cmd/eventos

FROM gcr.io/distroless/static-debian12:nonroot

ARG APP_VERSION=1.0.0
LABEL org.opencontainers.image.title="ticketera-eventos-go" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.description="Servicio gRPC de eventos implementado en Go"

COPY --from=build /out/eventos-server /app/eventos-server
COPY --from=build /go/bin/grpc-health-probe /bin/grpc-health-probe
COPY data /app/data

ENV EVENTOS_DATA=/app/data/eventos.json
EXPOSE 50051
USER nonroot:nonroot

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/bin/grpc-health-probe", "-addr=:50051"]

ENTRYPOINT ["/app/eventos-server"]
