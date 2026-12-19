package gt.usac.payments.app;

import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.Pago;
import gt.usac.payments.domain.PermanentException;
import gt.usac.payments.domain.TransientException;
import org.springframework.stereotype.Component;

import java.util.Optional;

/** Orquesta: decodificar → dedup Redis → PaymentService (transacción) → marcar hecho + métricas. */
@Component
public class OrdenCreadaHandler {

    private final EventCodec codec;
    private final DedupStore dedup;
    private final PaymentService service;
    private final PaymentMetrics metrics;

    public OrdenCreadaHandler(EventCodec codec, DedupStore dedup, PaymentService service, PaymentMetrics metrics) {
        this.codec = codec;
        this.dedup = dedup;
        this.service = service;
        this.metrics = metrics;
    }

    /**
     * Retorna normalmente cuando se puede hacer ack.
     * Lanza PermanentException (descartar + ack) o cualquier otra excepción (reintentar, sin ack).
     */
    public void handle(byte[] message) {
        long start = System.nanoTime();
        metrics.enter();
        try {
            OrdenCreada e = codec.decodeOrdenCreada(message);
            process(e);
        } catch (PermanentException ex) {
            metrics.error("permanent");
            throw ex;
        } catch (RuntimeException ex) {
            metrics.error("transient");
            throw ex;
        } finally {
            metrics.record(System.nanoTime() - start);
            metrics.exit();
        }
    }

    private void process(OrdenCreada e) {
        String id = e.eventId();
        boolean hasId = id != null && !id.isBlank();
        DedupStore.Claim claim = hasId ? dedup.claim(id) : DedupStore.Claim.ACQUIRED;
        if (claim == DedupStore.Claim.DONE) {
            metrics.dedupHit();
            return;
        }
        if (claim == DedupStore.Claim.IN_PROGRESS) {
            throw new TransientException("evento " + id + " en proceso por otra instancia");
        }
        try {
            Optional<Pago> pago = service.process(e);
            if (pago.isPresent()) {
                metrics.processed(pago.get().estado(), pago.get().motivo());
            } else {
                metrics.dedupHit(); // reentrega con Redis vacío: la BD lo detectó
            }
            if (hasId) {
                dedup.markDone(id);
            }
        } catch (RuntimeException ex) {
            if (hasId) {
                dedup.release(id);
            }
            throw ex;
        }
    }
}
