using Microsoft.AspNetCore.Server.Kestrel.Core;
using Microsoft.Extensions.Diagnostics.HealthChecks;
using Ticketera.DotnetService.Services;

var builder = WebApplication.CreateBuilder(args);

var portStr = Environment.GetEnvironmentVariable("PORT") ?? "50053";
if (!int.TryParse(portStr, out var port) || port is < 1 or > 65535)
{
    throw new InvalidOperationException("PORT debe ser un número entre 1 y 65535");
}

var dataPath = Environment.GetEnvironmentVariable("EVENTOS_DATA") ?? "/app/data/eventos.json";

var store = EventoStore.Load(dataPath);

builder.WebHost.ConfigureKestrel(options =>
{
    options.ListenAnyIP(port, listenOptions =>
    {
        listenOptions.Protocols = HttpProtocols.Http2;
    });
});

builder.AddServiceDefaults();
builder.Services.AddSingleton(store);
builder.Services.AddGrpc();
builder.Services.AddGrpcHealthChecks()
    .AddCheck("eventos_store", () => store.IsLoaded
        ? HealthCheckResult.Healthy("Catálogo cargado en memoria")
        : HealthCheckResult.Unhealthy("Catálogo no disponible"));

var app = builder.Build();

app.MapGrpcService<EventoGrpcService>();
app.MapGrpcHealthChecksService();

Console.WriteLine($"servicio de eventos (.NET Aspire 8) escuchando en 0.0.0.0:{port} con {store.Count} eventos");

app.Run();
