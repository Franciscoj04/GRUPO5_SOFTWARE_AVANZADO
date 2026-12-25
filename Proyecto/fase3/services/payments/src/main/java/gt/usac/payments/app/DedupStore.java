package gt.usac.payments.app;

/** Primera barrera de idempotencia (Redis). La segunda son los UNIQUE de payments.pagos. */
public interface DedupStore {

    enum Claim { ACQUIRED, DONE, IN_PROGRESS }

    Claim claim(String eventId);

    void markDone(String eventId);

    void release(String eventId);
}
