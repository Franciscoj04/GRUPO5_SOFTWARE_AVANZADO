package gt.edu.usac.notificaciones;

import gt.edu.usac.notificaciones.grpc.NotificacionServiceGrpc;
import io.grpc.Grpc;
import io.grpc.InsecureServerCredentials;
import io.grpc.Server;
import io.grpc.health.v1.HealthCheckResponse.ServingStatus;
import io.grpc.protobuf.services.HealthStatusManager;
import io.grpc.protobuf.services.ProtoReflectionServiceV1;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.util.concurrent.TimeUnit;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.SmartLifecycle;
import org.springframework.stereotype.Component;

@Component
public class GrpcServer implements SmartLifecycle {

    private static final Logger log = LoggerFactory.getLogger(GrpcServer.class);

    private final NotificacionServiceImpl service;
    private final int port;
    private final boolean forceUnhealthy;
    private HealthStatusManager health;
    private Server server;

    public GrpcServer(NotificacionServiceImpl service,
                      @Value("${grpc.port}") int port,
                      @Value("${app.force-unhealthy}") boolean forceUnhealthy) {
        this.service = service;
        this.port = port;
        this.forceUnhealthy = forceUnhealthy;
    }

    @Override
    public void start() {
        health = new HealthStatusManager();
        ServingStatus status = forceUnhealthy ? ServingStatus.NOT_SERVING : ServingStatus.SERVING;
        health.setStatus("", status);
        health.setStatus(NotificacionServiceGrpc.SERVICE_NAME, status);
        try {
            server = Grpc.newServerBuilderForPort(port, InsecureServerCredentials.create())
                    .addService(service)
                    .addService(health.getHealthService())
                    .addService(ProtoReflectionServiceV1.newInstance())
                    .build()
                    .start();
        } catch (IOException e) {
            throw new UncheckedIOException("no se pudo abrir el puerto " + port, e);
        }
        log.info("notificaciones iniciado puerto={} force_unhealthy={}", server.getPort(), forceUnhealthy);
    }

    @Override
    public void stop() {
        if (server == null) {
            return;
        }
        health.enterTerminalState();
        server.shutdown();
        try {
            if (!server.awaitTermination(10, TimeUnit.SECONDS)) {
                server.shutdownNow();
            }
        } catch (InterruptedException e) {
            server.shutdownNow();
            Thread.currentThread().interrupt();
        }
    }

    @Override
    public boolean isRunning() {
        return server != null && !server.isShutdown();
    }

    public int getPort() {
        return server.getPort();
    }
}
