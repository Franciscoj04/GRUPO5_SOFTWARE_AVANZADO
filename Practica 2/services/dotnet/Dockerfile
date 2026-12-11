FROM mcr.microsoft.com/dotnet/sdk:8.0 AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends curl ca-certificates \
    && ARCH=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/') \
    && curl -fsSL -o /out-grpc-health-probe \
       "https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.27/grpc_health_probe-linux-${ARCH}" \
    && chmod +x /out-grpc-health-probe \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY proto /src/proto
COPY services/dotnet /src/services/dotnet

RUN dotnet publish /src/services/dotnet/Ticketera.DotnetService/Ticketera.DotnetService.csproj \
    -c Release \
    -o /app/publish

FROM mcr.microsoft.com/dotnet/aspnet:8.0

ARG APP_VERSION=1.0.0
LABEL org.opencontainers.image.title="ticketera-eventos-dotnet" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.description="Servicio gRPC de eventos implementado en .NET Aspire 8"

WORKDIR /app
COPY --from=build /app/publish /app
COPY --from=build /out-grpc-health-probe /bin/grpc-health-probe
COPY data /app/data

ENV PORT=50053
ENV EVENTOS_DATA=/app/data/eventos.json
ENV DOTNET_EnableDiagnostics=0

EXPOSE 50053
USER app

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/bin/grpc-health-probe", "-addr=:50053"]

ENTRYPOINT ["dotnet", "/app/Ticketera.DotnetService.dll"]
