FROM maven:3.9.9-eclipse-temurin-21 AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends curl ca-certificates \
    && ARCH=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/') \
    && curl -fsSL -o /out-grpc-health-probe \
       "https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.27/grpc_health_probe-linux-${ARCH}" \
    && chmod +x /out-grpc-health-probe \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY proto /src/proto
COPY services/spring/pom.xml /src/services/spring/pom.xml
COPY services/spring/src /src/services/spring/src

RUN mvn -f /src/services/spring/pom.xml clean package -DskipTests

FROM eclipse-temurin:21-jre-alpine

ARG APP_VERSION=1.0.0
LABEL org.opencontainers.image.title="ticketera-eventos-spring" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.description="Servicio gRPC de eventos implementado en Spring Boot"

RUN addgroup -S nonroot && adduser -S nonroot -G nonroot

WORKDIR /app
COPY --from=build /src/services/spring/target/eventos-spring.jar /app/app.jar
COPY --from=build /out-grpc-health-probe /bin/grpc-health-probe
COPY data /app/data

ENV PORT=50054
ENV EVENTOS_DATA=/app/data/eventos.json

EXPOSE 50054
USER nonroot:nonroot

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/bin/grpc-health-probe", "-addr=:50054"]

ENTRYPOINT ["java", "-XX:+UseContainerSupport", "-XX:MaxRAMPercentage=70.0", "-XX:+UseG1GC", "-jar", "/app/app.jar"]
