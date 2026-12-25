// Tráfico continuo de compras. Variables: BASE_URL, DURACION, VUS, PAUSA, PORC_RECHAZO, RUN_ID.
// k6 run k6/compras.js                         tráfico normal
// k6 run -e PORC_RECHAZO=20 k6/compras.js      20 % de pagos rechazados (dispara TasaDeErroresAlta en pagos)
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  vus: Number(__ENV.VUS || 5),
  duration: __ENV.DURACION || '2h',
  thresholds: { http_req_failed: ['rate<0.05'] },
};

const URL = __ENV.BASE_URL || 'http://localhost:8081';
const RUN_ID = __ENV.RUN_ID || Date.now().toString(36);
const PAUSA = Number(__ENV.PAUSA || 0.5);
// 2 % por defecto: el panel de rechazos tiene datos sin llegar al umbral de 5 % de la alerta.
const PORC_RECHAZO = Number(__ENV.PORC_RECHAZO || 2);

export default function () {
  // Pagos rechaza siempre los asientos que empiezan con FAIL; Órdenes e Inventario los tratan como normales.
  const prefijo = Math.random() * 100 < PORC_RECHAZO ? 'FAIL' : 'A';
  const res = http.post(`${URL}/api/compras`,
    JSON.stringify({ asiento: `${prefijo}-${RUN_ID}-${__VU}-${__ITER}`, monto: 100, moneda: 'GTQ' }),
    { headers: { 'Content-Type': 'application/json' } });
  check(res, { 'orden creada (201)': (r) => r.status === 201 });
  sleep(PAUSA);
}
