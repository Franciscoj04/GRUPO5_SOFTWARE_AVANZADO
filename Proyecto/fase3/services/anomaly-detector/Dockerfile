FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pom.xml .
COPY src ./src
RUN mvn -B -q package dependency:copy-dependencies -DoutputDirectory=target/lib

FROM eclipse-temurin:21-jre-alpine
RUN addgroup -S -g 10001 app && adduser -S -u 10001 -G app app && mkdir /data && chown 10001:10001 /data
COPY --from=build /src/target/anomaly-detector-3.0.0.jar /app/detector.jar
COPY --from=build /src/target/lib /app/lib
COPY calibracion.csv /app/calibracion.csv
COPY entrypoint.sh /app/entrypoint.sh
RUN chmod 0555 /app/entrypoint.sh
USER app
ENTRYPOINT ["/app/entrypoint.sh"]
