package gt.edu.usac.notificaciones;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;

import gt.edu.usac.notificaciones.grpc.EnviarNotificacionRequest;
import gt.edu.usac.notificaciones.grpc.EnviarNotificacionResponse;
import io.grpc.Status;
import io.grpc.stub.StreamObserver;
import org.junit.jupiter.api.Test;

class NotificacionServiceTest {

    private static final class Captura implements StreamObserver<EnviarNotificacionResponse> {
        EnviarNotificacionResponse valor;
        Throwable error;

        @Override
        public void onNext(EnviarNotificacionResponse v) {
            valor = v;
        }

        @Override
        public void onError(Throwable t) {
            error = t;
        }

        @Override
        public void onCompleted() {
        }
    }

    private Captura enviar(String destinatario, String mensaje) {
        Captura captura = new Captura();
        new NotificacionServiceImpl().enviarNotificacion(EnviarNotificacionRequest.newBuilder()
                .setDestinatario(destinatario).setMensaje(mensaje).build(), captura);
        return captura;
    }

    @Test
    void enviaNotificacion() {
        Captura c = enviar("ana@correo.com", "Tu boleto esta listo");
        assertNotNull(c.valor);
        assertEquals("ENVIADA", c.valor.getEstado());
    }

    @Test
    void rechazaDestinatarioVacio() {
        Captura c = enviar("", "hola");
        assertEquals(Status.Code.INVALID_ARGUMENT, Status.fromThrowable(c.error).getCode());
    }

    @Test
    void rechazaMensajeVacio() {
        Captura c = enviar("ana@correo.com", " ");
        assertEquals(Status.Code.INVALID_ARGUMENT, Status.fromThrowable(c.error).getCode());
    }
}
