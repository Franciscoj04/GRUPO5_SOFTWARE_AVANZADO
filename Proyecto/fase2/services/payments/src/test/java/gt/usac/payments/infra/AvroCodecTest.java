package gt.usac.payments.infra;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.PermanentException;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

/** Verifica el formato de cable Confluent contra un Schema Registry falso (id fijo = 7). */
class AvroCodecTest {

    private HttpServer registry;
    private final AtomicReference<String> lastPostPath = new AtomicReference<>();
    private final ObjectMapper mapper = new ObjectMapper();

    @BeforeEach
    void startRegistry() throws IOException {
        registry = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        registry.createContext("/subjects/", ex -> {
            lastPostPath.set(ex.getRequestURI().getPath());
            reply(ex, "{\"id\":7}");
        });
        registry.createContext("/schemas/ids/7", ex -> {
            String avsc = new String(AvroCodecTest.class.getResourceAsStream("/schemas/OrdenCreada.avsc").readAllBytes(),
                    StandardCharsets.UTF_8);
            reply(ex, mapper.writeValueAsString(Map.of("schema", avsc)));
        });
        registry.start();
    }

    @AfterEach
    void stopRegistry() {
        registry.stop(0);
    }

    private static void reply(HttpExchange ex, String body) throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        ex.sendResponseHeaders(200, bytes.length);
        try (OutputStream os = ex.getResponseBody()) {
            os.write(bytes);
        }
    }

    private AvroCodec codec() throws IOException {
        return new AvroCodec("http://127.0.0.1:" + registry.getAddress().getPort());
    }

    @Test
    void ordenCreada_ida_y_vuelta_con_cabecera_confluent() throws Exception {
        Map<String, Object> doc = new LinkedHashMap<>();
        doc.put("event_id", "evt-1");
        doc.put("correlation_id", "corr-1");
        doc.put("occurred_at", 1_766_052_000_000L);
        doc.put("orden_id", "ord-1");
        doc.put("reserva_id", "res-1");
        doc.put("evento_id", "evento-1");
        doc.put("asiento_id", "VIP-A-001");
        doc.put("comprador_id", "comprador-1");
        doc.put("monto_centavos", 15000L);
        doc.put("moneda", "GTQ");
        doc.put("metodo_pago", "TARJETA_OK");

        AvroCodec codec = codec();
        byte[] bytes = codec.encode("OrdenCreada", doc);

        assertEquals(0, bytes[0]);
        assertEquals(7, ByteBuffer.wrap(bytes, 1, 4).getInt());
        assertEquals("/subjects/OrdenCreada-value/versions", lastPostPath.get());

        OrdenCreada back = codec.decodeOrdenCreada(bytes);
        assertEquals("ord-1", back.ordenId());
        assertEquals("VIP-A-001", back.asientoId());
        assertEquals(15000L, back.montoCentavos());
        assertEquals("TARJETA_OK", back.metodoPago());
        assertEquals(1_766_052_000_000L, back.occurredAtMillis());
    }

    @Test
    void pagoRechazado_acepta_enum_y_detalle_nulo() throws Exception {
        Map<String, Object> doc = new LinkedHashMap<>();
        doc.put("event_id", "e");
        doc.put("correlation_id", "c");
        doc.put("occurred_at", 1L);
        doc.put("pago_id", "p");
        doc.put("orden_id", "o");
        doc.put("motivo", "ERROR_TECNICO");
        doc.put("detalle", null);

        byte[] bytes = codec().encode("PagoRechazado", doc);

        assertEquals(0, bytes[0]);
        assertEquals("/subjects/PagoRechazado-value/versions", lastPostPath.get());
    }

    @Test
    void acepta_json_plano_y_rechaza_basura() throws Exception {
        String json = "{\"event_id\":\"e1\",\"correlation_id\":\"c1\",\"occurred_at\":\"2026-12-18T10:00:00Z\","
                + "\"orden_id\":\"o1\",\"monto_centavos\":100,\"moneda\":\"GTQ\",\"metodo_pago\":\"TARJETA_OK\"}";
        AvroCodec codec = codec();

        OrdenCreada e = codec.decodeOrdenCreada(json.getBytes(StandardCharsets.UTF_8));
        assertEquals("o1", e.ordenId());
        assertEquals(100L, e.montoCentavos());

        assertThrows(PermanentException.class, () -> codec.decodeOrdenCreada(new byte[]{9, 9, 9}));
        assertThrows(PermanentException.class, () -> codec.decodeOrdenCreada(new byte[0]));
    }
}
