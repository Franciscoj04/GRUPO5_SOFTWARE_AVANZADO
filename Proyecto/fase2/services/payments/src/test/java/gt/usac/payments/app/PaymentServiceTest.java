package gt.usac.payments.app;

import gt.usac.payments.domain.EstadoPago;
import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.Pago;
import gt.usac.payments.domain.PermanentException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.Map;
import java.util.Optional;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

class PaymentServiceTest {

    private final PagoRepository pagos = mock(PagoRepository.class);
    private final OutboxRepository outbox = mock(OutboxRepository.class);
    private final EventCodec codec = mock(EventCodec.class);
    private final Clock clock = Clock.fixed(Instant.parse("2026-12-18T10:00:00Z"), ZoneOffset.UTC);
    private PaymentService service;

    @BeforeEach
    void setUp() {
        when(pagos.findByOrdenForUpdate(anyString())).thenReturn(Optional.empty());
        when(pagos.insertIfAbsent(any())).thenReturn(true);
        when(codec.encode(anyString(), anyMap())).thenReturn(new byte[]{0, 1});
        service = new PaymentService(pagos, outbox, codec, clock);
    }

    private OrdenCreada orden(String metodo, long monto) {
        return new OrdenCreada("evt-1", "corr-1", 0L, "ord-1", "res-1", "evento-1", "asiento-1",
                "comprador-1", monto, "GTQ", metodo);
    }

    @SuppressWarnings("unchecked")
    private Map<String, Object> capturedDoc(String topic) {
        ArgumentCaptor<Map<String, Object>> captor = ArgumentCaptor.forClass(Map.class);
        verify(codec).encode(eq(topic), captor.capture());
        return captor.getValue();
    }

    @Test
    void tarjetaOkAprueba_yPublicaPagoAprobado() {
        Optional<Pago> r = service.process(orden("TARJETA_OK", 15000));

        assertTrue(r.isPresent());
        assertEquals(EstadoPago.APROBADO, r.get().estado());
        assertEquals("", r.get().motivo());
        Map<String, Object> doc = capturedDoc("PagoAprobado");
        assertEquals("ord-1", doc.get("orden_id"));
        assertEquals(15000L, doc.get("monto_centavos"));
        assertEquals("GTQ", doc.get("moneda"));
        assertEquals("corr-1", doc.get("correlation_id"));
        verify(outbox).save(eq("PagoAprobado"), eq("ord-1"), eq("corr-1"), any());
    }

    @Test
    void metodoVacioTambienAprueba() {
        Optional<Pago> r = service.process(orden("", 100));
        assertEquals(EstadoPago.APROBADO, r.orElseThrow().estado());
    }

    @Test
    void fondosInsuficientesRechaza_yPublicaPagoRechazado() {
        Optional<Pago> r = service.process(orden("FONDOS_INSUFICIENTES", 15000));

        assertEquals(EstadoPago.RECHAZADO, r.orElseThrow().estado());
        assertEquals("FONDOS_INSUFICIENTES", r.get().motivo());
        Map<String, Object> doc = capturedDoc("PagoRechazado");
        assertEquals("FONDOS_INSUFICIENTES", doc.get("motivo"));
        assertEquals("fondos insuficientes para completar el cobro", doc.get("detalle"));
        verify(outbox).save(eq("PagoRechazado"), eq("ord-1"), eq("corr-1"), any());
    }

    @Test
    void tarjetaRechazadaRechaza() {
        Pago p = service.process(orden("TARJETA_RECHAZADA", 500)).orElseThrow();
        assertEquals(EstadoPago.RECHAZADO, p.estado());
        assertEquals("TARJETA_RECHAZADA", p.motivo());
        assertEquals("la tarjeta fue rechazada por el emisor", p.detalle());
    }

    @Test
    void metodoDesconocidoEsErrorTecnico() {
        Pago p = service.process(orden("BITCOIN", 500)).orElseThrow();
        assertEquals(EstadoPago.RECHAZADO, p.estado());
        assertEquals("ERROR_TECNICO", p.motivo());
        assertEquals("método de pago no soportado", p.detalle());
    }

    @Test
    void ordenDuplicada_noInsertaNiPublica() {
        Pago existente = new Pago("p-0", "evt-0", "ord-1", 15000, "GTQ", EstadoPago.APROBADO, "", "",
                "corr-0", Instant.parse("2026-12-18T09:00:00Z"));
        when(pagos.findByOrdenForUpdate("ord-1")).thenReturn(Optional.of(existente));

        Optional<Pago> r = service.process(orden("TARJETA_OK", 15000));

        assertTrue(r.isEmpty());
        verify(pagos, never()).insertIfAbsent(any());
        verifyNoInteractions(outbox);
    }

    @Test
    void conflictoDeInsercion_noPublica() {
        when(pagos.insertIfAbsent(any())).thenReturn(false);

        Optional<Pago> r = service.process(orden("TARJETA_OK", 15000));

        assertTrue(r.isEmpty());
        verifyNoInteractions(outbox);
    }

    @Test
    void montoInvalido_esErrorPermanente() {
        assertThrows(PermanentException.class, () -> service.process(orden("TARJETA_OK", 0)));
        assertThrows(PermanentException.class, () -> service.process(orden("TARJETA_OK", -5)));
        verifyNoInteractions(outbox);
    }

    @Test
    void ordenIdOMonedaVacios_sonErrorPermanente() {
        OrdenCreada sinOrden = new OrdenCreada("e", "c", 0L, "", "r", "ev", "a", "u", 100, "GTQ", "TARJETA_OK");
        OrdenCreada sinMoneda = new OrdenCreada("e", "c", 0L, "o", "r", "ev", "a", "u", 100, "", "TARJETA_OK");
        assertThrows(PermanentException.class, () -> service.process(sinOrden));
        assertThrows(PermanentException.class, () -> service.process(sinMoneda));
    }
}
