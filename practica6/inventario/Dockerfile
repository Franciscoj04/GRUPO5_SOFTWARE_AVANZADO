# Build context: carpeta practica6.
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY ordenes/go.mod ./ordenes/go.mod
COPY ordenes/gen ./ordenes/gen
COPY inventario/ ./inventario/
WORKDIR /src/inventario
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/inventario .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/inventario /usr/local/bin/inventario
USER 65532:65532
EXPOSE 50051 8082
ENTRYPOINT ["/usr/local/bin/inventario"]
