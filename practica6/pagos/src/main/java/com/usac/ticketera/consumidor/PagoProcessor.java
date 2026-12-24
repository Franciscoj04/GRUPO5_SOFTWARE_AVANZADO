package com.usac.ticketera.consumidor;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;

import io.opentelemetry.api.OpenTelemetry;
import io.opentelemetry.api.trace.Span;
import org.apache.avro.AvroRuntimeException;
import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericRecord;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

/**
 * Procesa un mensaje: decodifica -> reserva idempotencia -> cobra (3 intentos) -> publica PagoProcesado
 * -> marca COMPLETADO. Si algo de infraestructura falla lanza excepción y NO se confirma el offset.
 */
@Component
public class PagoProcessor {

    private static final Logger log = LoggerFactory.getLogger(PagoProcessor.class);

    private final AppProperties props;
    private final AvroCodec codec;
    private final IdempotencyStore store;
    private final CobroService cobro;
    private final KafkaPublisher publisher;
    private final SchemaRegistryClient registry;
    private final ObservabilityMetrics observabilityMetrics;
    private final OpenTelemetry telemetry;

    private Schema pagoSchema;
    private int pagoSchemaId;

    public PagoProcessor(AppProperties props, AvroCodec codec, IdempotencyStore store, CobroService cobro,
                         KafkaPublisher publisher, SchemaRegistryClient registry,
                         ObservabilityMetrics observabilityMetrics, OpenTelemetry telemetry) {
        this.props = props;
        this.codec = codec;
        this.store = store;
        this.cobro = cobro;
        this.publisher = publisher;
        this.registry = registry;
        this.observabilityMetrics = observabilityMetrics;
        this.telemetry = telemetry;
    }

    /** Registra PagoProcesado en el registry; se llama antes de empezar a consumir. */
    public void init() throws Exception {
        String text = Files.readString(Path.of(props.schemaDir(), "PagoProcesado.avsc"));
        pagoSchema = AvroCodec.parse(text);
        pagoSchemaId = registry.registerWithRetry("PagoProcesado-value", text);
        log.info("[SCHEMA] PagoProcesado registrado con id={}", pagoSchemaId);
    }

    public Resultado procesar(ConsumerRecord<byte[], byte[]> record) throws Exception {
        AvroCodec.Decoded decoded;
        try {
            decoded = codec.decode(record.value());
        } catch (AvroRuntimeException | IOException e) {
            if (e.getMessage() != null && e.getMessage().startsWith("registry")) {
                throw e; // el registry no responde: infraestructura, no poison pill
            }
            if (e instanceof java.net.ConnectException || e instanceof java.net.http.HttpTimeoutException) {
                throw e;
            }
            log.error("[DLQ] mensaje ilegible en {}-{}@{}: {}", record.topic(), record.partition(), record.offset(), e.getMessage());
            enviarDlq(record, "mensaje no decodificable: " + e.getMessage(), 0);
            return Resultado.INVALID;
        }
        Orden orden = Orden.from(decoded.record());
        boolean escritoConV2 = decoded.writerSchema().getField("metodoPago") != null;
        log.info("[RECIBIDO] orden={} idem={} particion={} offset={} schemaId={}{}", orden.ordenId(), orden.idempotencyKey(),
                record.partition(), record.offset(), decoded.writerId(),
                escritoConV2 ? " (escrito con esquema v2, leido con lector v1)" : "");

        if (orden.idempotencyKey() == null || orden.idempotencyKey().isBlank()) {
            enviarDlq(record, "idempotencyKey vacia", 0);
            return Resultado.INVALID;
        }

        IdempotencyStore.Reserva reserva;
        while ((reserva = store.reservar(orden.idempotencyKey())) == IdempotencyStore.Reserva.EN_CURSO) {
            Thread.sleep(500);
        }
        if (reserva == IdempotencyStore.Reserva.DUPLICADO) {
            log.info("[IDEMPOTENCIA] duplicado ignorado idem={} (offset {} se confirma sin cobrar)", orden.idempotencyKey(), record.offset());
            return Resultado.DUPLICATE;
        }

        CobroService.CobroException ultimo = null;
        boolean fallaInyectada = cobro.sortearFalla();
        try {
            for (int intento = 1; intento <= props.maxIntentos(); intento++) {
                try {
                    cobrarConTraza(orden, intento, fallaInyectada);
                    publicarPago(orden);
                    store.completar(orden.idempotencyKey());
                    log.info("[COBRO] orden={} idem={} cobrada y PagoProcesado publicado (intento {})", orden.ordenId(), orden.idempotencyKey(), intento);
                    return Resultado.OK;
                } catch (CobroService.CobroException e) {
                    ultimo = e;
                    log.warn("[COBRO] intento {}/{} fallo para orden={}: {}", intento, props.maxIntentos(), orden.ordenId(), e.getMessage());
                    if (intento < props.maxIntentos()) {
                        Thread.sleep(300L * intento);
                    }
                }
            }
            enviarDlq(record, ultimo.getMessage(), props.maxIntentos());
            observabilityMetrics.rejected();
            store.fallar(orden.idempotencyKey());
            log.error("[DLQ] orden={} enviada a {} tras {} intentos", orden.ordenId(), props.topicDlq(), props.maxIntentos());
            return Resultado.REJECTED;
        } catch (Exception e) {
            store.liberar(orden.idempotencyKey());
            throw e;
        }
    }

    /** Span manual de negocio: un span por intento de cobro, hijo del span consumidor. */
    private void cobrarConTraza(Orden orden, int intento, boolean fallaInyectada) throws Exception {
        Span span = telemetry.getTracer("pagos").spanBuilder("pagos.cobrar")
                .setAttribute("pago.intento", (long) intento)
                .setAttribute("pago.monto", orden.monto())
                .setAttribute("pago.moneda", String.valueOf(orden.moneda()))
                .startSpan();
        Trazas.enSpan(span, () -> {
            cobro.cobrar(orden, fallaInyectada);
            return null;
        });
    }

    private void publicarPago(Orden orden) throws Exception {
        GenericRecord pago = new GenericData.Record(pagoSchema);
        pago.put("ordenId", orden.ordenId());
        pago.put("eventoId", orden.eventoId());
        pago.put("estado", "PROCESADO");
        pago.put("monto", orden.monto());
        pago.put("moneda", orden.moneda());
        pago.put("fechaProcesamiento", Instant.now().toString());
        publisher.send(props.topicSalida(), orden.ordenId().getBytes(StandardCharsets.UTF_8),
                AvroCodec.encode(pagoSchema, pagoSchemaId, pago), Map.of());
    }

    private void enviarDlq(ConsumerRecord<byte[], byte[]> record, String error, int intentos) throws Exception {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("x-error", String.valueOf(error));
        headers.put("x-intentos", String.valueOf(intentos));
        headers.put("x-origen-topico", record.topic());
        headers.put("x-origen-particion", String.valueOf(record.partition()));
        headers.put("x-origen-offset", String.valueOf(record.offset()));
        // Se reenvian los bytes originales (ya son Avro con wire format): no se introduce JSON sin esquema.
        publisher.send(props.topicDlq(), record.key(), record.value(), headers);
    }
}
