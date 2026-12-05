import { CatalogoClient, CatalogoError, Evento } from "./catalogo-client.js";
import { TokenCache } from "./token-cache.js";

export interface ResumenPorFecha {
  fecha: string;
  total: number;
  activos: number;
  cancelados: number;
}

export interface ReporteRespuesta {
  fechaSolicitada: string | null;
  totalEventos: number;
  resumenes: ResumenPorFecha[];
}

const ESTADO_CANCELADO = 2;
const YYYY_MM_DD = /^\d{4}-\d{2}-\d{2}$/;

export function validarFecha(fecha: string): boolean {
  if (!YYYY_MM_DD.test(fecha)) return false;
  const date = new Date(`${fecha}T00:00:00Z`);
  return !Number.isNaN(date.valueOf()) && date.toISOString().startsWith(fecha);
}

export function resumirEventosPorFecha(eventos: Evento[], fechaSolicitada?: string): ReporteRespuesta {
  const seleccionados = fechaSolicitada
    ? eventos.filter((evento) => evento.fecha === fechaSolicitada)
    : eventos;
  const porFecha = new Map<string, ResumenPorFecha>();

  for (const evento of seleccionados) {
    const resumen = porFecha.get(evento.fecha) || {
      fecha: evento.fecha,
      total: 0,
      activos: 0,
      cancelados: 0,
    };
    resumen.total += 1;
    if (evento.estado === ESTADO_CANCELADO || evento.estado === "ESTADO_EVENTO_CANCELADO") {
      resumen.cancelados += 1;
    } else {
      resumen.activos += 1;
    }
    porFecha.set(evento.fecha, resumen);
  }

  if (fechaSolicitada && !porFecha.has(fechaSolicitada)) {
    porFecha.set(fechaSolicitada, {
      fecha: fechaSolicitada,
      total: 0,
      activos: 0,
      cancelados: 0,
    });
  }

  const resumenes = [...porFecha.values()].sort((a, b) => a.fecha.localeCompare(b.fecha));
  return {
    fechaSolicitada: fechaSolicitada || null,
    totalEventos: seleccionados.length,
    resumenes,
  };
}

export class ReportesService {
  constructor(
    private readonly tokens: TokenCache,
    private readonly catalogo: CatalogoClient,
  ) {}

  async resumen(fechaSolicitada?: string): Promise<ReporteRespuesta> {
    if (fechaSolicitada && !validarFecha(fechaSolicitada)) {
      throw new Error("fecha debe tener formato YYYY-MM-DD y ser una fecha valida");
    }

    let token = await this.tokens.getToken();
    try {
      const eventos = await this.catalogo.listarEventos(token);
      return resumirEventosPorFecha(eventos, fechaSolicitada);
    } catch (error) {
      // Si el token vencio entre la lectura de cache y la llamada, se renueva una
      // sola vez. Un cambio de audiencia/rol seguira fallando y quedara en logs.
      if (!(error instanceof CatalogoError) ||
          (error.code !== 16 && error.code !== 7)) {
        throw error;
      }
      console.warn("Catalogo rechazo el token; se invalida la cache y se reintenta una vez", {
        codigoGrpc: error.code,
        detalle: error.details,
      });
      this.tokens.invalidate(token);
      token = await this.tokens.getToken(true);
      const eventos = await this.catalogo.listarEventos(token);
      return resumirEventosPorFecha(eventos, fechaSolicitada);
    }
  }
}
