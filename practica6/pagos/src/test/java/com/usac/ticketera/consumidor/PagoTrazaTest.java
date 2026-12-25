package com.usac.ticketera.consumidor;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.nio.charset.StandardCharsets;
import java.util.List;

import io.micrometer.core.instrument.simple.SimpleMeterRegistry;
import io.opentelemetry.api.trace.StatusCode;
import io.opentelemetry.api.trace.propagation.W3CTraceContextPropagator;
import io.opentelemetry.context.propagation.ContextPropagators;
import io.opentelemetry.sdk.OpenTelemetrySdk;
import io.opentelemetry.sdk.testing.exporter.InMemorySpanExporter;
import io.opentelemetry.sdk.trace.SdkTracerProvider;
import io.opentelemetry.sdk.trace.data.SpanData;
import io.opentelemetry.sdk.trace.export.SimpleSpanProcessor;
import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericRecord;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.test.util.ReflectionTestUtils;

/** Contrato de observabilidad de Pagos: continúa la traza de Órdenes y los rechazos se ven en métricas y spans. */
class PagoTrazaTest {

    private static final String TRACE = "3151334067a6d616cb55656436462be0";
    private static final String PADRE = "02a7cc7c437c1616";
    private static final Schema ORDEN = AvroCodec.parse("""
            {"type":"record","name":"OrdenCreada","fields":[
             {"name":"ordenId","type":"string"},{"name":"eventoId","type":"string"},{"name":"asiento","type":"string"},
             {"name":"monto","type":"double"},{"name":"moneda","type":"string"},
             {"name":"idempotencyKey","type":"string"},{"name":"fecha","type":"string"}]}""");
    private static final Schema PAGO = AvroCodec.parse("""
            {"type":"record","name":"PagoProcesado","fields":[
             {"name":"ordenId","type":"string"},{"name":"eventoId","type":"string"},{"name":"estado","type":"string"},
             {"name":"monto","type":"double"},{"name":"moneda","type":"string"},
             {"name":"fechaProcesamiento","type":"string"}]}""");

    private final InMemorySpanExporter spans = InMemorySpanExporter.create();
    private final OpenTelemetrySdk otel = OpenTelemetrySdk.builder()
            .setTracerProvider(SdkTracerProvider.builder().addSpanProcessor(SimpleSpanProcessor.create(spans)).build())
            .setPropagators(ContextPropagators.create(W3CTraceContextPropagator.getInstance()))
            .build();
    private final SimpleMeterRegistry registry = new SimpleMeterRegistry();
    private final ObservabilityMetrics metrics = new ObservabilityMetrics(registry);
    private final IdempotencyStore store = mock(IdempotencyStore.class);
    private final KafkaPublisher publisher = mock(KafkaPublisher.class);

    @BeforeEach
    void reservaDisponible() {
        when(store.reservar(anyString())).thenReturn(IdempotencyStore.Reserva.ADQUIRIDA);
    }

    private PagoConsumer consumidor(boolean fault, double errorRate) {
        AppProperties props = new AppProperties("k:9092", "http://r", "redis", 6379, "ordenes.creadas",
                "pagos.procesados", "ordenes.dlq", "pagos", "/", 2, fault, 0, errorRate, 30000, 86400);
        PagoProcessor processor = new PagoProcessor(props, new AvroCodec(ORDEN, id -> ORDEN), store,
                new CobroService(props), publisher, mock(SchemaRegistryClient.class), metrics, otel);
        ReflectionTestUtils.setField(processor, "pagoSchema", PAGO);
        return new PagoConsumer(props, processor, otel, metrics);
    }

    private static ConsumerRecord<byte[], byte[]> mensaje(String asiento) throws Exception {
        GenericRecord r = new GenericData.Record(ORDEN);
        r.put("ordenId", "o-1");
        r.put("eventoId", "e-1");
        r.put("asiento", asiento);
        r.put("monto", 100.0);
        r.put("moneda", "GTQ");
        r.put("idempotencyKey", "orden:o-1");
        r.put("fecha", "2026-12-24T00:00:00Z");
        ConsumerRecord<byte[], byte[]> record =
                new ConsumerRecord<>("ordenes.creadas", 0, 0, new byte[0], AvroCodec.encode(ORDEN, 1, r));
        record.headers().add("traceparent", ("00-" + TRACE + "-" + PADRE + "-01").getBytes(StandardCharsets.UTF_8));
        return record;
    }

    private double contador(String nombre, String code) {
        return registry.get(nombre).tag("code", code).counter().count();
    }

    private List<SpanData> porNombre(String nombre) {
        return spans.getFinishedSpanItems().stream().filter(s -> s.getName().equals(nombre)).toList();
    }

    @Test
    void continuaLaTrazaRecibidaPorKafka() throws Exception {
        consumidor(false, 0).procesarConTraza(mensaje("A-1"));

        SpanData consumo = porNombre("pagos.consume.ordenes_creadas").get(0);
        SpanData cobro = porNombre("pagos.cobrar").get(0);
        assertEquals(TRACE, consumo.getTraceId());
        assertEquals(PADRE, consumo.getParentSpanId());
        assertEquals(TRACE, cobro.getTraceId());
        assertEquals(consumo.getSpanId(), cobro.getParentSpanId());
        assertEquals(1, contador("ticketera.requests", "OK"));
        verify(store).completar("orden:o-1");
    }

    @Test
    void unRechazoCuentaComoErrorYMarcaElSpan() throws Exception {
        consumidor(false, 0).procesarConTraza(mensaje("FAIL-1"));

        assertEquals(2, porNombre("pagos.cobrar").size());
        assertEquals(StatusCode.ERROR, porNombre("pagos.consume.ordenes_creadas").get(0).getStatus().getStatusCode());
        assertEquals(1, contador("ticketera.request.errors", "REJECTED"));
        assertEquals(0, contador("ticketera.requests", "OK"));
        assertEquals(1, registry.get("ticketera.pagos.rechazados").counter().count());
        verify(publisher).send(eq("ordenes.dlq"), any(), any(), any());
    }

    @Test
    void laFallaControladaSoloActuaSiEstaHabilitada() throws Exception {
        consumidor(false, 1).procesarConTraza(mensaje("A-1"));
        assertEquals(1, contador("ticketera.requests", "OK"));

        consumidor(true, 1).procesarConTraza(mensaje("A-1"));
        assertEquals(1, contador("ticketera.requests", "REJECTED"));
    }

    @Test
    void unFalloDeInfraestructuraSePropagaYLiberaLaReserva() throws Exception {
        doThrow(new IllegalStateException("kafka caído")).when(publisher).send(anyString(), any(), any(), any());

        PagoConsumer consumidor = consumidor(false, 0);
        ConsumerRecord<byte[], byte[]> record = mensaje("A-1");
        assertThrows(IllegalStateException.class, () -> consumidor.procesarConTraza(record));
        assertEquals(1, contador("ticketera.request.errors", "ERROR"));
        verify(store).liberar("orden:o-1");
        verify(store, never()).completar(anyString());
    }
}
