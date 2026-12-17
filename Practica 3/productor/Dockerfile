FROM golang:1.23-bookworm AS build

ENV PATH="/usr/local/go/bin:/go/bin:${PATH}"

RUN apt-get update \
    && apt-get install -y --no-install-recommends librdkafka-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY productor/go.mod productor/go.sum ./productor/
WORKDIR /src/productor
RUN go mod download
COPY productor/ ./
COPY schemas/ /app/schemas/
RUN CGO_ENABLED=1 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/productor ./cmd/productor

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates librdkafka1 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/productor /usr/local/bin/productor
COPY --from=build /app/schemas /app/schemas
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/productor"]
