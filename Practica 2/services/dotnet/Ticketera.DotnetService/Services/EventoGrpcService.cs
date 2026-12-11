using Eventos.V1;
using Grpc.Core;

namespace Ticketera.DotnetService.Services;

public sealed class EventoGrpcService : EventoService.EventoServiceBase
{
    private readonly EventoStore _store;

    public EventoGrpcService(EventoStore store)
    {
        _store = store;
    }

    public override Task<Evento> ObtenerEvento(ObtenerEventoRequest request, ServerCallContext context)
    {
        var id = (request.Id ?? string.Empty).Trim();
        if (string.IsNullOrEmpty(id))
        {
            throw new RpcException(new Status(StatusCode.InvalidArgument, "id es obligatorio"));
        }

        if (!_store.TryGetById(id, out var evento) || evento is null)
        {
            throw new RpcException(new Status(StatusCode.NotFound, $"evento \"{id}\" no encontrado"));
        }

        return Task.FromResult(evento);
    }

    public override Task<ListarEventosResponse> ListarEventos(ListarEventosRequest request, ServerCallContext context)
    {
        if (_store.Count < EventoStore.ListSize)
        {
            throw new RpcException(new Status(
                StatusCode.FailedPrecondition,
                $"el catálogo debe contener al menos {EventoStore.ListSize} eventos"));
        }

        var response = new ListarEventosResponse
        {
            Total = EventoStore.ListSize
        };
        response.Eventos.AddRange(_store.GetFirst50());

        return Task.FromResult(response);
    }
}
