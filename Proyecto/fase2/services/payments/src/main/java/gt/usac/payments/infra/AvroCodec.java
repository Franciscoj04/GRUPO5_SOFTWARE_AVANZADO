package gt.usac.payments.infra;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import gt.usac.payments.app.EventCodec;
import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.PermanentException;
import gt.usac.payments.domain.TransientException;
import org.apache.avro.AvroRuntimeException;
import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericDatumReader;
import org.apache.avro.generic.GenericDatumWriter;
import org.apache.avro.generic.GenericRecord;
import org.apache.avro.io.BinaryDecoder;
import org.apache.avro.io.BinaryEncoder;
import org.apache.avro.io.DecoderFactory;
import org.apache.avro.io.EncoderFactory;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/**
 * Formato de cable idéntico al monolito de Fase 1: 0x00 + schemaId (4 bytes, big-endian) + Avro binario.
 * Subject = "&lt;Tópico&gt;-value"; el tópico se llama como el evento. Los esquemas son los .avsc de Fase 1.
 * Acepta además JSON plano (mensaje que empieza por '{'), igual que el codec de Go.
 */
@Component
public class AvroCodec implements EventCodec {

    private static final Logger log = LoggerFactory.getLogger(AvroCodec.class);
    private static final List<String> TOPICS = List.of("OrdenCreada", "PagoAprobado", "PagoRechazado");

    private final Map<String, String> rawByTopic = new ConcurrentHashMap<>();
    private final Map<String, Schema> schemaByTopic = new ConcurrentHashMap<>();
    private final Map<String, Integer> idByTopic = new ConcurrentHashMap<>();
    private final Map<Integer, Schema> writerById = new ConcurrentHashMap<>();
    private final ObjectMapper mapper = new ObjectMapper();
    private final HttpClient http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3)).build();
    private final String registryUrl;

    public AvroCodec(@Value("${payments.schema-registry-url}") String registryUrl) throws IOException {
        this.registryUrl = registryUrl.endsWith("/") ? registryUrl.substring(0, registryUrl.length() - 1) : registryUrl;
        for (String topic : TOPICS) {
            try (var in = AvroCodec.class.getResourceAsStream("/schemas/" + topic + ".avsc")) {
                if (in == null) {
                    throw new IOException("falta el esquema /schemas/" + topic + ".avsc");
                }
                String raw = new String(in.readAllBytes(), StandardCharsets.UTF_8);
                rawByTopic.put(topic, raw);
                schemaByTopic.put(topic, new Schema.Parser().parse(raw));
            }
        }
    }

    /** Intenta registrar los esquemas al arrancar; si el registry aún no está, se reintenta de forma perezosa. */
    @EventListener(ApplicationReadyEvent.class)
    public void warmUp() {
        for (String topic : TOPICS) {
            try {
                schemaId(topic);
            } catch (RuntimeException ex) {
                log.warn("Schema Registry no disponible todavía para {}: {}", topic, ex.getMessage());
            }
        }
    }

    // ------------------------------------------------------------------ encode

    @Override
    public byte[] encode(String topic, Map<String, Object> fields) {
        Schema schema = schemaByTopic.get(topic);
        if (schema == null) {
            throw new IllegalArgumentException("tópico sin esquema: " + topic);
        }
        int id = schemaId(topic);
        GenericRecord record = new GenericData.Record(schema);
        for (Schema.Field f : schema.getFields()) {
            record.put(f.name(), convert(f.schema(), fields.get(f.name())));
        }
        try {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            out.write(0);
            out.write(ByteBuffer.allocate(4).putInt(id).array());
            BinaryEncoder enc = EncoderFactory.get().binaryEncoder(out, null);
            new GenericDatumWriter<GenericRecord>(schema).write(record, enc);
            enc.flush();
            return out.toByteArray();
        } catch (IOException | AvroRuntimeException ex) {
            throw new IllegalStateException("el evento " + topic + " no cumple su esquema Avro: " + ex.getMessage(), ex);
        }
    }

    private static Object convert(Schema schema, Object value) {
        switch (schema.getType()) {
            case ENUM:
                return new GenericData.EnumSymbol(schema, String.valueOf(value));
            case UNION:
                if (value == null) {
                    return null;
                }
                for (Schema branch : schema.getTypes()) {
                    if (branch.getType() != Schema.Type.NULL) {
                        return convert(branch, value);
                    }
                }
                return value;
            default:
                return value;
        }
    }

    private int schemaId(String topic) {
        Integer cached = idByTopic.get(topic);
        if (cached != null) {
            return cached;
        }
        try {
            String body = mapper.writeValueAsString(Map.of("schema", rawByTopic.get(topic)));
            HttpRequest req = HttpRequest.newBuilder(URI.create(registryUrl + "/subjects/" + topic + "-value/versions"))
                    .timeout(Duration.ofSeconds(3))
                    .header("Content-Type", "application/vnd.schemaregistry.v1+json")
                    .POST(HttpRequest.BodyPublishers.ofString(body))
                    .build();
            HttpResponse<String> resp = http.send(req, HttpResponse.BodyHandlers.ofString());
            if (resp.statusCode() != 200) {
                throw new TransientException("Schema Registry respondió HTTP " + resp.statusCode() + ": " + resp.body());
            }
            int id = mapper.readTree(resp.body()).get("id").asInt();
            idByTopic.put(topic, id);
            log.info("esquema Avro registrado: subject={}-value id={}", topic, id);
            return id;
        } catch (IOException ex) {
            throw new TransientException("Schema Registry no disponible: " + ex.getMessage(), ex);
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new TransientException("interrumpido registrando esquema", ex);
        }
    }

    // ------------------------------------------------------------------ decode

    @Override
    public OrdenCreada decodeOrdenCreada(byte[] msg) {
        if (msg == null || msg.length == 0) {
            throw new PermanentException("mensaje vacío");
        }
        if (msg[0] == '{') {
            return decodeJson(msg);
        }
        if (msg[0] != 0 || msg.length < 6) {
            throw new PermanentException("formato de mensaje desconocido (se esperaba Avro Confluent o JSON)");
        }
        int id = ByteBuffer.wrap(msg, 1, 4).getInt();
        Schema writer = writerSchema(id);
        Schema reader = schemaByTopic.get("OrdenCreada");
        try {
            BinaryDecoder dec = DecoderFactory.get().binaryDecoder(msg, 5, msg.length - 5, null);
            GenericRecord r = new GenericDatumReader<GenericRecord>(writer, reader).read(null, dec);
            return new OrdenCreada(
                    str(r, "event_id"), str(r, "correlation_id"), ((Number) r.get("occurred_at")).longValue(),
                    str(r, "orden_id"), str(r, "reserva_id"), str(r, "evento_id"), str(r, "asiento_id"),
                    str(r, "comprador_id"), ((Number) r.get("monto_centavos")).longValue(),
                    str(r, "moneda"), str(r, "metodo_pago"));
        } catch (IOException | AvroRuntimeException ex) {
            throw new PermanentException("Avro inválido: " + ex.getMessage(), ex);
        }
    }

    private Schema writerSchema(int id) {
        Schema cached = writerById.get(id);
        if (cached != null) {
            return cached;
        }
        try {
            HttpRequest req = HttpRequest.newBuilder(URI.create(registryUrl + "/schemas/ids/" + id))
                    .timeout(Duration.ofSeconds(3)).GET().build();
            HttpResponse<String> resp = http.send(req, HttpResponse.BodyHandlers.ofString());
            if (resp.statusCode() == 404) {
                throw new PermanentException("esquema " + id + " no existe en el Schema Registry");
            }
            if (resp.statusCode() != 200) {
                throw new TransientException("Schema Registry respondió HTTP " + resp.statusCode());
            }
            Schema schema = new Schema.Parser().parse(mapper.readTree(resp.body()).get("schema").asText());
            writerById.put(id, schema);
            return schema;
        } catch (IOException ex) {
            throw new TransientException("Schema Registry no disponible: " + ex.getMessage(), ex);
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new TransientException("interrumpido consultando esquema", ex);
        }
    }

    private OrdenCreada decodeJson(byte[] msg) {
        try {
            JsonNode n = mapper.readTree(msg);
            JsonNode at = n.path("occurred_at");
            long millis = at.isNumber() ? at.asLong() : (at.isTextual() ? Instant.parse(at.asText()).toEpochMilli() : 0L);
            return new OrdenCreada(
                    n.path("event_id").asText(""), n.path("correlation_id").asText(""), millis,
                    n.path("orden_id").asText(""), n.path("reserva_id").asText(""), n.path("evento_id").asText(""),
                    n.path("asiento_id").asText(""), n.path("comprador_id").asText(""),
                    n.path("monto_centavos").asLong(0), n.path("moneda").asText(""), n.path("metodo_pago").asText(""));
        } catch (IOException | RuntimeException ex) {
            throw new PermanentException("JSON inválido: " + ex.getMessage(), ex);
        }
    }

    private static String str(GenericRecord r, String field) {
        Object v = r.get(field);
        return v == null ? "" : v.toString();
    }
}
