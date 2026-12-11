using System.Globalization;
using System.Text.Json;
using System.Text.Json.Serialization;
using Eventos.V1;

namespace Ticketera.DotnetService.Services;

public sealed class EventoStore
{
    public const int ExpectedEventCount = 1000;
    public const int ListSize = 50;

    private readonly Dictionary<string, Evento> _byId;
    private readonly IReadOnlyList<Evento> _ordered;
    private readonly IReadOnlyList<Evento> _firstPage;

    public bool IsLoaded => _ordered.Count == ExpectedEventCount;
    public int Count => _ordered.Count;

    private EventoStore(Dictionary<string, Evento> byId, List<Evento> ordered)
    {
        _byId = byId;
        _ordered = ordered;
        _firstPage = ordered.Take(ListSize).ToArray();
    }

    public static EventoStore Load(string path)
    {
        if (!File.Exists(path))
        {
            throw new FileNotFoundException($"No se pudo leer el archivo de eventos: {path}", path);
        }

        var json = File.ReadAllText(path);
        var records = JsonSerializer.Deserialize<List<EventRecord>>(json)
            ?? throw new InvalidDataException($"No se pudo decodificar {path}");

        if (records.Count != ExpectedEventCount)
        {
            throw new InvalidDataException(
                $"Se esperaban {ExpectedEventCount} eventos y se recibieron {records.Count}");
        }

        var byId = new Dictionary<string, Evento>(records.Count, StringComparer.Ordinal);
        var ordered = new List<Evento>(records.Count);

        for (int i = 0; i < records.Count; i++)
        {
            var r = records[i];
            ValidateRecord(r, i);

            if (byId.ContainsKey(r.Id))
            {
                throw new InvalidDataException($"Evento \"{r.Id}\" repetido en posición {i}");
            }

            var evento = new Evento
            {
                Id = r.Id,
                Nombre = r.Nombre,
                Artista = r.Artista,
                Lugar = r.Lugar,
                Ciudad = r.Ciudad,
                Fecha = r.Fecha,
                Categoria = r.Categoria,
                Precio = r.Precio,
                Capacidad = r.Capacidad,
                Disponible = r.Disponible
            };

            byId.Add(r.Id, evento);
            ordered.Add(evento);
        }

        return new EventoStore(byId, ordered);
    }

    private static void ValidateRecord(EventRecord r, int index)
    {
        if (string.IsNullOrEmpty(r.Id) ||
            string.IsNullOrEmpty(r.Nombre) ||
            string.IsNullOrEmpty(r.Artista) ||
            string.IsNullOrEmpty(r.Lugar) ||
            string.IsNullOrEmpty(r.Ciudad) ||
            string.IsNullOrEmpty(r.Categoria))
        {
            throw new InvalidDataException(
                $"Evento en posición {index}: los campos de identidad y descripción son obligatorios");
        }

        if (!DateTimeOffset.TryParse(
                r.Fecha,
                CultureInfo.InvariantCulture,
                DateTimeStyles.RoundtripKind,
                out _))
        {
            throw new InvalidDataException(
                $"Evento en posición {index}: fecha \"{r.Fecha}\" no está en RFC3339");
        }

        if (double.IsNaN(r.Precio) || double.IsInfinity(r.Precio) || r.Precio < 0.0)
        {
            throw new InvalidDataException(
                $"Evento en posición {index}: el precio no puede ser negativo");
        }

        if (r.Capacidad <= 0)
        {
            throw new InvalidDataException(
                $"Evento en posición {index}: la capacidad debe ser positiva");
        }
    }

    public bool TryGetById(string id, out Evento? evento) => _byId.TryGetValue(id, out evento);

    public IReadOnlyList<Evento> GetFirst50() => _firstPage;

    private sealed class EventRecord
    {
        [JsonPropertyName("id")] public string Id { get; set; } = string.Empty;
        [JsonPropertyName("nombre")] public string Nombre { get; set; } = string.Empty;
        [JsonPropertyName("artista")] public string Artista { get; set; } = string.Empty;
        [JsonPropertyName("lugar")] public string Lugar { get; set; } = string.Empty;
        [JsonPropertyName("ciudad")] public string Ciudad { get; set; } = string.Empty;
        [JsonPropertyName("fecha")] public string Fecha { get; set; } = string.Empty;
        [JsonPropertyName("categoria")] public string Categoria { get; set; } = string.Empty;
        [JsonPropertyName("precio")] public double Precio { get; set; }
        [JsonPropertyName("capacidad")] public int Capacidad { get; set; }
        [JsonPropertyName("disponible")] public bool Disponible { get; set; }
    }
}
