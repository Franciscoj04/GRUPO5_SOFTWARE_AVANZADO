package gt.edu.usac.notificaciones;

import gt.edu.usac.notificaciones.grpc.EnviarNotificacionRequest;
import gt.edu.usac.notificaciones.grpc.EnviarNotificacionResponse;
import gt.edu.usac.notificaciones.grpc.NotificacionServiceGrpc;
import io.grpc.Status;
import io.grpc.stub.StreamObserver;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

@Component
public class NotificacionServiceImpl extends NotificacionServiceGrpc.NotificacionServiceImplBase {

    private static final Logger log = LoggerFactory.getLogger(NotificacionServiceImpl.class);

    @Override
    public void enviarNotificacion(EnviarNotificacionRequest request,
                                   StreamObserver<EnviarNotificacionResponse> observer) {
        if (request.getDestinatario().isBlank() || request.getMensaje().isBlank()) {
            observer.onError(Status.INVALID_ARGUMENT
                    .withDescription("destinatario y mensaje son obligatorios")
                    .asRuntimeException());
            return;
        }
        String id = UUID.randomUUID().toString();
        log.info("notificacion enviada id={}", id);
        observer.onNext(EnviarNotificacionResponse.newBuilder().setId(id).setEstado("ENVIADA").build());
        observer.onCompleted();
    }
}
