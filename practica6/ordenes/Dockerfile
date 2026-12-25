# Contexto de build: carpeta practica6
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY ordenes/ ./
RUN go mod tidy && CGO_ENABLED=1 go build -trimpath -ldflags='-s -w' -o /out/ordenes .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ordenes /usr/local/bin/ordenes
COPY schemas/ /app/schemas/
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/ordenes"]
