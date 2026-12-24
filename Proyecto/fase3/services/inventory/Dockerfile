FROM golang:1.27-alpine AS builder
ENV GOTOOLCHAIN=auto
RUN apk add --no-cache protobuf protobuf-dev \
 && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12 \
 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
ENV PATH="/go/bin:${PATH}"
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN protoc -I proto --go_out=. --go_opt=module=ticketera \
    --go-grpc_out=. --go-grpc_opt=module=ticketera proto/ticketera.proto \
 && go test ./internal/inventory/... ./internal/platform/... \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /inventory ./cmd/inventory \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /rebuild-projections ./cmd/rebuild-projections

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder /inventory /app/inventory
COPY --from=builder /rebuild-projections /app/rebuild-projections
COPY --from=builder /src/migrations /app/migrations
USER app
EXPOSE 50052 9090
ENTRYPOINT ["/app/inventory"]
