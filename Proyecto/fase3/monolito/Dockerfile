FROM golang:alpine AS builder
ENV GOTOOLCHAIN=auto
# protoc + plugins: el código gRPC se genera en el build (gen/ no se versiona)
RUN apk add --no-cache protobuf protobuf-dev \
 && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6 \
 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
ENV PATH="/go/bin:${PATH}"
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN protoc -I proto --go_out=. --go_opt=module=ticketera \
    --go-grpc_out=. --go-grpc_opt=module=ticketera proto/ticketera.proto
RUN go test ./internal/platform/resilience ./internal/platform/metrics ./internal/orders/... ./internal/bootstrap \
 && CGO_ENABLED=0 GOOS=linux go build -o /monolito ./cmd/server \
 && go build -o /bin/publicar-evento ./cmd/publicar-evento \
 && go build -o /bin/prueba-concurrencia ./cmd/prueba-concurrencia

# Imagen final ligera
FROM alpine:3.22
RUN apk add --no-cache busybox-extras \
 && addgroup -S app \
 && adduser -S -G app app
WORKDIR /app
COPY --from=builder --chown=app:app /monolito /app/monolito
USER app
EXPOSE 50051
CMD ["/app/monolito"]
