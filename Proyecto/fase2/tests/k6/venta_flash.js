import grpc from 'k6/net/grpc';
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';

const GRPC_ADDR = __ENV.GRPC_ADDR || '127.0.0.1:50051';
const PROTO_DIR = __ENV.PROTO_DIR || '../../monolito/proto';
const EVENTO_ID = __ENV.EVENTO_ID || '22222222-2222-4222-8222-222222222222';
const DO_ORDER = (__ENV.DO_ORDER || 'true') === 'true';
const PLAINTEXT = (__ENV.PLAINTEXT || 'true') === 'true';

const reservarDuration = new Trend('reservar_asiento_duration', true);
const technicalErrorRate = new Rate('technical_error_rate');
const seatConflicts = new Counter('seat_conflicts');
const reservasOk = new Counter('reservas_ok');
const ordenesOk = new Counter('ordenes_ok');

const client = new grpc.Client();
client.load([PROTO_DIR], 'ticketera.proto');

export const options = {
  scenarios: {
    venta_flash: {
      executor: 'constant-vus',
      vus: Number(__ENV.VUS || 500),
      duration: __ENV.DURATION || '2m',
    },
  },
  thresholds: {
    // Objetivo definido previamente en ADR-08
    reservar_asiento_duration: ['p(95)<=300'],
    technical_error_rate: ['rate<0.01'],
  },
};

function resolveToken() {
  if (__ENV.JWT_TOKEN) {
    return __ENV.JWT_TOKEN;
  }
  if (__ENV.KEYCLOAK_TOKEN_URL && __ENV.KC_USER && __ENV.KC_PASS) {
    const res = http.post(__ENV.KEYCLOAK_TOKEN_URL, {
      grant_type: 'password',
      client_id: __ENV.KC_CLIENT_ID || 'ticketera-cli',
      username: __ENV.KC_USER,
      password: __ENV.KC_PASS,
    });
    if (res.status === 200) {
      return res.json('access_token');
    }
    throw new Error(`No se pudo obtener JWT de Keycloak: HTTP ${res.status} ${res.body}`);
  }
  throw new Error('Define JWT_TOKEN o (KEYCLOAK_TOKEN_URL, KC_USER, KC_PASS)');
}

function isBusinessConflict(status) {
  return (
    status === grpc.StatusFailedPrecondition ||
    status === grpc.StatusAlreadyExists ||
    status === grpc.StatusAborted
  );
}

export function setup() {
  const token = resolveToken();
  client.connect(GRPC_ADDR, { plaintext: PLAINTEXT, timeout: '10s' });
  const res = client.invoke(
    'ticketera.TicketeraService/ObtenerDisponibilidad',
    { eventoId: EVENTO_ID, soloLibres: true },
    { metadata: { authorization: `Bearer ${token}` }, timeout: '10s' }
  );
  client.close();

  if (!res || res.status !== grpc.StatusOK) {
    throw new Error(`ObtenerDisponibilidad falló: status=${res && res.status} error=${JSON.stringify(res && res.error)}`);
  }
  const seats = ((res.message && res.message.asientos) || []).map((a) => a.asientoId || a.asiento_id);
  if (seats.length === 0) {
    throw new Error(`No hay asientos LIBRE para el evento ${EVENTO_ID}`);
  }
  console.log(`Cargados ${seats.length} asientos libres para evento ${EVENTO_ID}`);
  return { token, seats };
}

let connected = false;

export default function (data) {
  if (!connected) {
    client.connect(GRPC_ADDR, { plaintext: PLAINTEXT, timeout: '5s' });
    connected = true;
  }

  // 40% sobre primeros 50 asientos (alta contención), 60% distribuido en los 1,000 asientos
  const seats = data.seats;
  const seatId = Math.random() < 0.4
    ? seats[Math.floor(Math.random() * Math.min(50, seats.length))]
    : seats[Math.floor(Math.random() * seats.length)];

  const params = {
    metadata: { authorization: `Bearer ${data.token}` },
    timeout: '3s',
  };

  const t0 = Date.now();
  const res = client.invoke(
    'ticketera.TicketeraService/ReservarAsiento',
    {
      eventoId: EVENTO_ID,
      asientoId: seatId,
      idempotencyKey: `flash-${__VU}-${__ITER}`,
    },
    params
  );
  reservarDuration.add(Date.now() - t0);

  // Un cliente real reconecta si la conexión HTTP/2 se cae (p. ej. el pod de la fachada fue drenado/reemplazado).
  if (res && res.status === grpc.StatusUnavailable) {
    try { client.close(); } catch (e) { /* ya cerrado */ }
    connected = false;
  }

  const ok = res && res.status === grpc.StatusOK;
  const conflict = res && isBusinessConflict(res.status);
  technicalErrorRate.add(!(ok || conflict));

  if (conflict) {
    seatConflicts.add(1);
  } else if (ok) {
    reservasOk.add(1);
    const reservaId = (res.message && (res.message.reservaId || res.message.reserva_id)) || '';
    if (DO_ORDER && reservaId) {
      const r = Math.random();
      const metodo = r < 0.8 ? 'TARJETA_OK' : (r < 0.9 ? 'FONDOS_INSUFICIENTES' : 'TARJETA_RECHAZADA');
      const ordRes = client.invoke(
        'ticketera.TicketeraService/CrearOrden',
        {
          reservaId,
          metodoPago: metodo,
          idempotencyKey: `ord-${__VU}-${__ITER}`,
        },
        params
      );
      if (ordRes && ordRes.status === grpc.StatusUnavailable) {
        try { client.close(); } catch (e) { /* ya cerrado */ }
        connected = false;
      }
      if (ordRes && ordRes.status === grpc.StatusOK) {
        ordenesOk.add(1);
      }
      check(ordRes, { 'CrearOrden OK o conflicto': (x) => x && (x.status === grpc.StatusOK || isBusinessConflict(x.status)) });
    }
  }

  check(res, { 'ReservarAsiento OK o conflicto de negocio': () => ok || conflict });
  sleep(0.1);
}
