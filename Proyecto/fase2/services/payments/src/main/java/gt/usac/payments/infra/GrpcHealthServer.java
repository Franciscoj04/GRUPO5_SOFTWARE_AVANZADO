package gt.usac.payments.infra;

import io.grpc.Server;
import io.grpc.ServerBuilder;
import io.grpc.health.v1.HealthCheckResponse.ServingStatus;
import io.grpc.protobuf.services.HealthStatusManager;
import jakarta.annotation.PostConstruct;
import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.util.concurrent.TimeUnit;

/** Solo gRPC Health Check (Pagos no tiene RPCs de negocio): para los probes gRPC de Kubernetes. */
@Component
public class GrpcHealthServer {

    private static final Logger log = LoggerFactory.getLogger(GrpcHealthServer.class);
    private static final String SERVICE = "ticketera.PaymentsService";

    private final HealthStatusManager health = new HealthStatusManager();
    private final int port;
    private Server server;

    public GrpcHealthServer(@Value("${payments.grpc.port:50054}") int port) {
        this.port = port;
    }

    @PostConstruct
    void start() throws IOException {
        health.setStatus("", ServingStatus.NOT_SERVING);
        health.setStatus(SERVICE, ServingStatus.NOT_SERVING);
        server = ServerBuilder.forPort(port).addService(health.getHealthService()).build().start();
        log.info("gRPC health escuchando en :{}", port);
    }

    @EventListener(ApplicationReadyEvent.class)
    void ready() {
        health.setStatus("", ServingStatus.SERVING);
        health.setStatus(SERVICE, ServingStatus.SERVING);
    }

    @PreDestroy
    void stop() throws InterruptedException {
        health.setStatus("", ServingStatus.NOT_SERVING);
        health.setStatus(SERVICE, ServingStatus.NOT_SERVING);
        if (server != null) {
            server.shutdown();
            server.awaitTermination(5, TimeUnit.SECONDS);
        }
    }
}
