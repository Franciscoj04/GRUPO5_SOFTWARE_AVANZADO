import http from 'k6/http';
import { sleep } from 'k6';

export const options = { vus: 5, duration: __ENV.DURACION || '15m' };
const URL = __ENV.BASE_URL || 'http://localhost:8081';
const RUN_ID = __ENV.RUN_ID || Date.now().toString(36);

export default function () {
  http.post(`${URL}/api/compras`,
    JSON.stringify({ asiento: `A-${RUN_ID}-${__VU}-${__ITER}`, monto: 100, moneda: 'GTQ' }),
    { headers: { 'Content-Type': 'application/json' } });
  sleep(0.5);
}
