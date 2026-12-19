package gt.usac.payments.app;

import gt.usac.payments.domain.EstadoPago;
import gt.usac.payments.domain.Pago;

import java.util.Map;
import java.util.Optional;

public interface PagoRepository {

    /** SELECT ... FOR UPDATE: debe llamarse dentro de una transacción. */
    Optional<Pago> findByOrdenForUpdate(String ordenId);

    /** INSERT ... ON CONFLICT DO NOTHING. Devuelve false si la orden o el evento ya existían. */
    boolean insertIfAbsent(Pago pago);

    Map<EstadoPago, Long> countByEstado();
}
