package gt.usac.payments.domain;

/** Error que no se arregla reintentando (datos inválidos, mensaje corrupto): se descarta y se hace ack. */
public class PermanentException extends RuntimeException {
    public PermanentException(String message) {
        super(message);
    }

    public PermanentException(String message, Throwable cause) {
        super(message, cause);
    }
}
