package com.usac.ticketera.consumidor;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.apache.avro.Schema;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

/** Cliente de la API compatible con Confluent de Apicurio (/apis/ccompat/v7). */
@Component
public class SchemaRegistryClient implements AvroCodec.SchemaResolver {

    private static final Logger log = LoggerFactory.getLogger(SchemaRegistryClient.class);

    private final String baseUrl;
    private final HttpClient http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(5)).build();
    private final ObjectMapper mapper = new ObjectMapper();
    private final Map<Integer, Schema> cache = new ConcurrentHashMap<>();

    public SchemaRegistryClient(AppProperties props) {
        String url = props.registryUrl().trim();
        this.baseUrl = url.endsWith("/") ? url.substring(0, url.length() - 1) : url;
    }

    @Override
    public Schema writerSchema(int id) throws IOException {
        Schema cached = cache.get(id);
        if (cached != null) {
            return cached;
        }
        HttpResponse<String> response = send(HttpRequest.newBuilder(URI.create(baseUrl + "/schemas/ids/" + id))
                .timeout(Duration.ofSeconds(10)).GET().build());
        if (response.statusCode() != 200) {
            throw new IOException("registry no conoce el schema id " + id + " (HTTP " + response.statusCode() + ")");
        }
        Schema schema = new Schema.Parser().parse(mapper.readTree(response.body()).get("schema").asText());
        cache.put(id, schema);
        log.info("[SCHEMA] schema id={} descargado del registry ({} campos)", id, schema.getFields().size());
        return schema;
    }

    /** Registra (o recupera) el schema bajo el subject y devuelve su id. Reintenta mientras arranca el registry. */
    public int registerWithRetry(String subject, String schemaText) throws IOException, InterruptedException {
        String body = mapper.writeValueAsString(Map.of("schema", schemaText));
        IOException last = null;
        for (int attempt = 1; attempt <= 30; attempt++) {
            try {
                HttpResponse<String> response = send(HttpRequest.newBuilder(URI.create(baseUrl + "/subjects/" + subject + "/versions"))
                        .timeout(Duration.ofSeconds(10))
                        .header("Content-Type", "application/vnd.schemaregistry.v1+json")
                        .POST(HttpRequest.BodyPublishers.ofString(body)).build());
                if (response.statusCode() / 100 == 2) {
                    JsonNode json = mapper.readTree(response.body());
                    return json.get("id").asInt();
                }
                last = new IOException("registry rechazó " + subject + " (HTTP " + response.statusCode() + "): " + response.body());
            } catch (IOException e) {
                last = e;
            }
            log.warn("[SCHEMA] registro de {} falló (intento {}/30): {}", subject, attempt, last.getMessage());
            Thread.sleep(Math.min(8000, 1000L * attempt));
        }
        throw last;
    }

    private HttpResponse<String> send(HttpRequest request) throws IOException {
        try {
            return http.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IOException("interrumpido", e);
        }
    }
}
