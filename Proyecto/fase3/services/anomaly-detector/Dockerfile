FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pom.xml .
COPY src ./src
RUN mvn -B -q package dependency:copy-dependencies -DoutputDirectory=target/lib

FROM eclipse-temurin:21-jre-alpine
RUN addgroup -S app && adduser -S -G app app && mkdir /data && chown app:app /data
COPY --from=build /src/target/anomaly-detector-3.0.0.jar /app/detector.jar
COPY --from=build /src/target/lib /app/lib
USER app
ENTRYPOINT ["java", "-cp", "/app/detector.jar:/app/lib/*", "Detector"]
