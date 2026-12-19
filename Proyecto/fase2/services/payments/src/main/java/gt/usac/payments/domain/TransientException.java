package gt.usac.payments.domain;

/** Error temporal (BD, Schema Registry, evento en proceso): se reintenta con backoff y NO se hace ack. */
public class TransientException extends RuntimeException {
    public TransientException(String message) {
        super(message);
    }

    public TransientException(String message, Throwable cause) {
        super(message, cause);
    }
}
