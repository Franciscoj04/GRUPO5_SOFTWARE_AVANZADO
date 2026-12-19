# Contexto de build: carpeta "Practica 3"
#   docker build -f "Practica 3/consumidor/Dockerfile" -t ticketera-consumidor:latest "Practica 3"
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY consumidor/pom.xml .
RUN mvn -q -B dependency:go-offline
COPY consumidor/src ./src
RUN mvn -q -B package

FROM eclipse-temurin:21-jre
WORKDIR /app
COPY --from=build /src/target/consumidor.jar /app/consumidor.jar
COPY schemas /app/schemas
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=70", "-jar", "/app/consumidor.jar"]
