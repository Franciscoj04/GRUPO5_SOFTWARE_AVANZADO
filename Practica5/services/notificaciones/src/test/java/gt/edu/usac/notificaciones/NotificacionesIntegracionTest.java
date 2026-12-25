package gt.edu.usac.notificaciones;

import static org.junit.jupiter.api.Assertions.assertEquals;

import gt.edu.usac.notificaciones.grpc.EnviarNotificacionRequest;
import gt.edu.usac.notificaciones.grpc.NotificacionServiceGrpc;
import io.grpc.Grpc;
import io.grpc.InsecureChannelCredentials;
import io.grpc.ManagedChannel;
import io.grpc.health.v1.HealthCheckRequest;
import io.grpc.health.v1.HealthCheckResponse.ServingStatus;
import io.grpc.health.v1.HealthGrpc;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;

@Tag("integracion")
class NotificacionesIntegracionTest {

    private ServingStatus salud(ManagedChannel canal, String servicio) {
        return HealthGrpc.newBlockingStub(canal)
                .check(HealthCheckRequest.newBuilder().setService(servicio).build())
                .getStatus();
    }

    private ManagedChannel conectar(GrpcServer server) {
        return Grpc.newChannelBuilderForAddress("127.0.0.1", server.getPort(),
                InsecureChannelCredentials.create()).build();
    }

    @Test
    void rpcYHealth() {
        GrpcServer server = new GrpcServer(new NotificacionServiceImpl(), 0, false);
        server.start();
        ManagedChannel canal = conectar(server);
        try {
            assertEquals(ServingStatus.SERVING, salud(canal, ""));
            assertEquals(ServingStatus.SERVING, salud(canal, NotificacionServiceGrpc.SERVICE_NAME));
            assertEquals("ENVIADA", NotificacionServiceGrpc.newBlockingStub(canal)
                    .enviarNotificacion(EnviarNotificacionRequest.newBuilder()
                            .setDestinatario("ana@correo.com").setMensaje("hola").build())
                    .getEstado());
        } finally {
            canal.shutdownNow();
            server.stop();
        }
    }

    @Test
    void forceUnhealthy() {
        GrpcServer server = new GrpcServer(new NotificacionServiceImpl(), 0, true);
        server.start();
        ManagedChannel canal = conectar(server);
        try {
            assertEquals(ServingStatus.NOT_SERVING, salud(canal, ""));
        } finally {
            canal.shutdownNow();
            server.stop();
        }
    }
}
