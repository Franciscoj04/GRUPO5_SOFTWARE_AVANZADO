FROM rust:1.85-bookworm AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends protobuf-compiler ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY proto /src/proto
COPY services/rust/Cargo.toml services/rust/build.rs /src/services/rust/
COPY services/rust/src /src/services/rust/src
RUN cargo build --manifest-path /src/services/rust/Cargo.toml --release
RUN curl -fsSL \
    -o /out-grpc-health-probe \
    https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.27/grpc_health_probe-linux-amd64 \
    && chmod +x /out-grpc-health-probe

FROM gcr.io/distroless/cc-debian12:nonroot

ARG APP_VERSION=1.0.0
LABEL org.opencontainers.image.title="ticketera-eventos-rust" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.description="Servicio gRPC de eventos implementado en Rust"

COPY --from=build /src/services/rust/target/release/eventos-rust /app/eventos-server
COPY --from=build /out-grpc-health-probe /bin/grpc-health-probe
COPY data /app/data

ENV EVENTOS_DATA=/app/data/eventos.json
EXPOSE 50052
USER nonroot:nonroot

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/bin/grpc-health-probe", "-addr=:50052"]

ENTRYPOINT ["/app/eventos-server"]
