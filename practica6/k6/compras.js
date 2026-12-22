import http from 'k6/http';
import { sleep } from 'k6';

export const options = { vus: 5, duration: __ENV.DURACION || '15m' };
const URL = __ENV.BASE_URL || 'http://localhost:8081';

export default function () {
  http.post(`${URL}/api/compras`,
    JSON.stringify({ asiento: `A-${__VU}-${__ITER}`, monto: 100, moneda: 'GTQ' }),
    { headers: { 'Content-Type': 'application/json' } });
  sleep(0.5);
}
