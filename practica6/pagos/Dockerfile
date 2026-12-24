# Build context: carpeta practica6.
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pagos/pom.xml ./pom.xml
COPY pagos/src ./src
RUN mvn -B -q package -DskipTests

FROM eclipse-temurin:21-jre
WORKDIR /app
COPY --from=build /src/target/consumidor.jar /app/pagos.jar
COPY schemas/ /app/schemas/
USER 65532:65532
EXPOSE 8083
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=70", "-jar", "/app/pagos.jar"]
