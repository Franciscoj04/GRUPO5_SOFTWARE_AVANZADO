package com.ticketera.eventos.grpc;

import com.ticketera.eventos.store.EventoStore;
import eventos.v1.EventoOuterClass.Evento;
import eventos.v1.EventoOuterClass.ListarEventosRequest;
import eventos.v1.EventoOuterClass.ListarEventosResponse;
import eventos.v1.EventoOuterClass.ObtenerEventoRequest;
import eventos.v1.EventoServiceGrpc;
import io.grpc.Status;
import io.grpc.stub.StreamObserver;
import net.devh.boot.grpc.server.service.GrpcService;

@GrpcService
public class EventoGrpcService extends EventoServiceGrpc.EventoServiceImplBase {

    private final EventoStore store;

    public EventoGrpcService(EventoStore store) {
        this.store = store;
    }

    @Override
    public void obtenerEvento(ObtenerEventoRequest request, StreamObserver<Evento> responseObserver) {
        String id = request.getId().trim();
        if (id.isEmpty()) {
            responseObserver.onError(Status.INVALID_ARGUMENT
                    .withDescription("id es obligatorio")
                    .asRuntimeException());
            return;
        }

        Evento evento = store.findById(id);
        if (evento == null) {
            responseObserver.onError(Status.NOT_FOUND
                    .withDescription("evento \"" + id + "\" no encontrado")
                    .asRuntimeException());
            return;
        }

        responseObserver.onNext(evento);
        responseObserver.onCompleted();
    }

    @Override
    public void listarEventos(ListarEventosRequest request, StreamObserver<ListarEventosResponse> responseObserver) {
        if (store.size() < EventoStore.LIST_SIZE) {
            responseObserver.onError(Status.FAILED_PRECONDITION
                    .withDescription("el catálogo debe contener al menos " + EventoStore.LIST_SIZE + " eventos")
                    .asRuntimeException());
            return;
        }

        ListarEventosResponse response = ListarEventosResponse.newBuilder()
                .addAllEventos(store.getFirst50())
                .setTotal(EventoStore.LIST_SIZE)
                .build();

        responseObserver.onNext(response);
        responseObserver.onCompleted();
    }
}
