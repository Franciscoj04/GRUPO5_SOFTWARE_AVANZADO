package gt.usac.payments.app;

import gt.usac.payments.domain.EstadoPago;
import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.Pago;
import gt.usac.payments.domain.PermanentException;
import gt.usac.payments.domain.TransientException;
import io.micrometer.core.instrument.simple.SimpleMeterRegistry;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.Optional;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class OrdenCreadaHandlerTest {

    private final EventCodec codec = mock(EventCodec.class);
    private final DedupStore dedup = mock(DedupStore.class);
    private final PaymentService service = mock(PaymentService.class);
    private final SimpleMeterRegistry registry = new SimpleMeterRegistry();
    private OrdenCreadaHandler handler;

    private final OrdenCreada evento = new OrdenCreada("evt-1", "corr-1", 0L, "ord-1", "res-1", "evento-1",
            "asiento-1", "comprador-1", 15000, "GTQ", "TARJETA_OK");
    private final byte[] mensaje = new byte[]{0, 0, 0, 0, 1};

    @BeforeEach
    void setUp() {
        when(codec.decodeOrdenCreada(any())).thenReturn(evento);
        handler = new OrdenCreadaHandler(codec, dedup, service, new PaymentMetrics(registry));
    }

    @Test
    void eventoNuevo_seProcesaYSeMarcaHecho() {
        when(dedup.claim("evt-1")).thenReturn(DedupStore.Claim.ACQUIRED);
        when(service.process(evento)).thenReturn(Optional.of(new Pago("p", "evt-1", "ord-1", 15000, "GTQ",
                EstadoPago.APROBADO, "", "", "corr-1", Instant.now())));

        handler.handle(mensaje);

        verify(dedup).markDone("evt-1");
        assertEquals(1.0, registry.counter("payments.processed", "status", "APROBADO", "motivo", "none").count());
    }

    @Test
    void eventoYaHecho_seSaltaYCuentaDedup() {
        when(dedup.claim("evt-1")).thenReturn(DedupStore.Claim.DONE);

        handler.handle(mensaje);

        verify(service, never()).process(any());
        assertEquals(1.0, registry.counter("payments.dedup.hits").count());
    }

    @Test
    void eventoEnProceso_lanzaErrorTemporal() {
        when(dedup.claim("evt-1")).thenReturn(DedupStore.Claim.IN_PROGRESS);

        assertThrows(TransientException.class, () -> handler.handle(mensaje));
        verify(service, never()).process(any());
    }

    @Test
    void fallaTemporal_liberaLaClaveYRelanza() {
        when(dedup.claim("evt-1")).thenReturn(DedupStore.Claim.ACQUIRED);
        when(service.process(evento)).thenThrow(new TransientException("bd caída"));

        assertThrows(TransientException.class, () -> handler.handle(mensaje));

        verify(dedup).release("evt-1");
        verify(dedup, never()).markDone("evt-1");
        assertEquals(1.0, registry.counter("payments.errors", "type", "transient").count());
    }

    @Test
    void errorPermanente_seCuentaYSePropaga() {
        when(dedup.claim("evt-1")).thenReturn(DedupStore.Claim.ACQUIRED);
        when(service.process(evento)).thenThrow(new PermanentException("datos inválidos"));

        assertThrows(PermanentException.class, () -> handler.handle(mensaje));

        assertEquals(1.0, registry.counter("payments.errors", "type", "permanent").count());
    }
}
