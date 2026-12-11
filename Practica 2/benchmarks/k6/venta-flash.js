// C02 - Escenario k6 gRPC de venta flash: rampa de 0 a 500 usuarios virtuales.
// Uso (desde Practica 2/): k6 run -e TARGET=localhost:50051 benchmarks/k6/venta-flash.js
// Variables: TARGET, VUS (500), RAMP (60s), HOLD (30s), DOWN (10s),
//            WARMUP=1 (WARMUP_DUR=30s constantes a 100 VUs, para calentar), THINK_MS (0)
// Mezcla: 80 % ObtenerEvento (id aleatorio) y 20 % ListarEventos.
import grpc from 'k6/net/grpc';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';

const TARGET = __ENV.TARGET || 'localhost:50051';
const VUS = parseInt(__ENV.VUS || '500');
const THINK_MS = parseInt(__ENV.THINK_MS || '0');
const errores = new Rate('tasa_errores');

const stages = __ENV.WARMUP === '1'
  ? [{ duration: __ENV.WARMUP_DUR || '30s', target: 100 }]
  : [
      { duration: __ENV.RAMP || '60s', target: VUS },
      { duration: __ENV.HOLD || '30s', target: VUS },
      { duration: __ENV.DOWN || '10s', target: 0 },
    ];

export const options = {
  scenarios: { venta_flash: { executor: 'ramping-vus', startVUs: 0, stages, gracefulRampDown: '5s' } },
  summaryTrendStats: ['min', 'avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

const client = new grpc.Client();
client.load(['../../proto'], 'evento.proto');

let conectado = false;

export default function () {
  // Conexion por VU; si falla se reintenta en la siguiente iteracion y cuenta como error.
  if (!conectado) {
    try {
      client.connect(TARGET, { plaintext: true });
      conectado = true;
    } catch (e) {
      errores.add(true);
      sleep(0.1);
      return;
    }
  }

  try {
    if (Math.random() < 0.8) {
      const n = 1 + Math.floor(Math.random() * 1000);
      const res = client.invoke('eventos.v1.EventoService/ObtenerEvento',
        { id: 'evt-' + String(n).padStart(4, '0') });
      errores.add(!check(res, { 'status OK': (r) => r && r.status === grpc.StatusOK }));
    } else {
      const res = client.invoke('eventos.v1.EventoService/ListarEventos', {});
      errores.add(!check(res, {
        'status OK': (r) => r && r.status === grpc.StatusOK,
        '50 eventos': (r) => r && r.message && r.message.total === 50,
      }));
    }
  } catch (e) {
    errores.add(true);
  }
  if (THINK_MS > 0) sleep(THINK_MS / 1000);
}
