# ---- build: compila y corre las pruebas unitarias ----
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pom.xml .
RUN mvn -B -q dependency:go-offline || true
COPY src ./src
ARG SKIP_TESTS=false
RUN mvn -B package -DskipTests=${SKIP_TESTS}

# ---- runtime: JRE mínimo, usuario no root ----
FROM eclipse-temurin:21-jre-alpine
RUN addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=build /src/target/payments-service.jar /app/payments-service.jar
ADD --chown=app:app https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/download/v2.20.1/opentelemetry-javaagent.jar /app/otel.jar
ENV JAVA_TOOL_OPTIONS="-XX:+UseContainerSupport -XX:MaxRAMPercentage=75.0 -javaagent:/app/otel.jar"
# Activar con OTEL_JAVAAGENT_ENABLED=true junto al endpoint del colector
ENV OTEL_JAVAAGENT_ENABLED=false OTEL_SERVICE_NAME=payments OTEL_EXPORTER_OTLP_PROTOCOL=grpc OTEL_METRICS_EXPORTER=none OTEL_LOGS_EXPORTER=none
USER app
EXPOSE 8081 50054
ENTRYPOINT ["java", "-jar", "/app/payments-service.jar"]
