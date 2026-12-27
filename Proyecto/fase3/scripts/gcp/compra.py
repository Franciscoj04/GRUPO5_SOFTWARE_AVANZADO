"""Compra de punta a punta por el dominio público, con el mismo flujo que el celular (PKCE + gRPC-Web).

Una compra:         PUBLIC_HOST=... DEMO_PASSWORD=... python compra.py
Tráfico continuo:   python compra.py --segundos 300 [--por-segundo 2] [--compra-cada 10]
Validar un QR:      python compra.py --validar 'TKT1.xxx.yyy'      (usuario staff1)
Solo biblioteca estándar.
"""
import argparse
import collections
import concurrent.futures
import base64
import hashlib
import html
import json
import os
import re
import secrets
import struct
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

sys.stdout.reconfigure(encoding="utf-8"); sys.stderr.reconfigure(encoding="utf-8")
BASE = "https://" + (os.environ.get("PUBLIC_HOST") or sys.exit("Defina PUBLIC_HOST"))
CLAVE = os.environ.get("DEMO_PASSWORD") or sys.exit("Defina DEMO_PASSWORD")
OIDC = BASE + "/auth/realms/ticketera/protocol/openid-connect"


class SinRedireccion(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


ABRIR = urllib.request.build_opener(SinRedireccion)


def http(url, datos=None, cookies=""):
    req = urllib.request.Request(url, urllib.parse.urlencode(datos).encode() if datos else None, {"Cookie": cookies})
    try:
        r = ABRIR.open(req, timeout=20)
    except urllib.error.HTTPError as e:
        r = e
    return r.code, r.headers, r.read().decode()


def iniciar_sesion(usuario):
    b64 = lambda b: base64.urlsafe_b64encode(b).rstrip(b"=").decode()
    verificador = b64(secrets.token_bytes(48))
    q = urllib.parse.urlencode({
        "client_id": "ticketera-web", "redirect_uri": BASE + "/", "response_type": "code", "scope": "openid",
        "code_challenge": b64(hashlib.sha256(verificador.encode()).digest()), "code_challenge_method": "S256"})
    estado, cab, pagina = http(OIDC + "/auth?" + q)
    form = re.search(r'action="([^"]+)"', pagina)
    if not form:
        sys.exit(f"Keycloak no mostró el login (HTTP {estado}): revise la URL de redirección del cliente")
    cookies = "; ".join(c.split(";")[0] for c in cab.get_all("Set-Cookie", []))
    estado, cab, _ = http(html.unescape(form.group(1)), {"username": usuario, "password": CLAVE}, cookies)
    codigo = urllib.parse.parse_qs(urllib.parse.urlparse(cab.get("Location", "")).query).get("code")
    if not codigo:
        sys.exit(f"Login rechazado para {usuario} (HTTP {estado})")
    _, _, cuerpo = http(OIDC + "/token", {"grant_type": "authorization_code", "client_id": "ticketera-web",
                                         "redirect_uri": BASE + "/", "code": codigo[0], "code_verifier": verificador})
    return json.loads(cuerpo)["access_token"]


def varint(n):
    s = b""
    while n > 127:
        s += bytes([n & 127 | 128])
        n >>= 7
    return s + bytes([n])


def codificar(campos):
    """{numero: texto o bool} -> mensaje protobuf"""
    s = b""
    for n, v in campos.items():
        if isinstance(v, bool):
            s += varint(n << 3) + varint(int(v))
        else:
            s += varint(n << 3 | 2) + varint(len(v.encode())) + v.encode()
    return s


def decodificar(b):
    """mensaje protobuf -> {numero: [valores]} (los campos de longitud quedan como bytes)"""
    i, out = 0, {}

    def leer():
        nonlocal i
        n = d = 0
        while True:
            c = b[i]
            i += 1
            n |= (c & 127) << d
            d += 7
            if c < 128:
                return n
    while i < len(b):
        k = leer()
        v = leer()
        if k & 7 == 2:
            v, i = b[i:i + v], i + v
        out.setdefault(k >> 3, []).append(v)
    return out


class ErrorGrpc(Exception):
    pass


def rpc(token, metodo, campos, corr):
    msg = codificar(campos)
    req = urllib.request.Request(f"{BASE}/ticketera.TicketeraService/{metodo}", b"\0" + struct.pack(">I", len(msg)) + msg, {
        "content-type": "application/grpc-web+proto", "x-grpc-web": "1", "authorization": "Bearer " + token,
        "correlation_id": corr, "traceparent": f"00-{uuid.UUID(corr).hex}-{secrets.token_hex(8)}-01"})
    with urllib.request.urlopen(req, timeout=20) as r:
        datos, estado, detalle = r.read(), r.headers.get("grpc-status"), r.headers.get("grpc-message", "")
    cuerpo, i = b"", 0
    while i < len(datos):
        n = struct.unpack(">I", datos[i + 1:i + 5])[0]
        parte = datos[i + 5:i + 5 + n]
        if datos[i] & 128:
            t = parte.decode()
            estado = re.search(r"grpc-status:\s*(\d+)", t).group(1)
            detalle = (re.search(r"grpc-message:\s*([^\r\n]*)", t) or [0, ""])[1]
        else:
            cuerpo = parte
        i += 5 + n
    if estado not in (None, "0"):
        raise ErrorGrpc(f"{metodo}: gRPC {estado} {urllib.parse.unquote(detalle)}")
    return decodificar(cuerpo)


def comprar(token, corr, detalle=True):
    """corr sirve de correlation_id y de trace_id, para buscar la compra en Loki y en Jaeger con un solo valor."""
    eventos = rpc(token, "ListarEventos", {}, corr).get(1, [])
    for e in eventos:
        ev = decodificar(e)
        asientos = rpc(token, "ObtenerDisponibilidad", {1: ev[1][0].decode(), 3: True}, corr).get(3, [])
        if asientos:
            break
    else:
        sys.exit("No hay asientos libres en ningún evento")
    asiento = decodificar(secrets.choice(asientos))[1][0].decode()
    reserva = rpc(token, "ReservarAsiento", {1: ev[1][0].decode(), 2: asiento, 3: corr}, corr)[1][0].decode()
    orden = decodificar(rpc(token, "CrearOrden", {1: reserva, 2: "TARJETA_OK", 3: reserva}, corr)[1][0])[1][0].decode()
    inicio = time.time()
    while time.time() - inicio < 40:
        o = decodificar(rpc(token, "ConsultarOrden", {1: orden}, corr)[1][0])
        if 10 in o:
            if detalle:
                print(f"OK boleto emitido en {time.time() - inicio:.1f} s | evento: {ev[2][0].decode()}")
                print(f"   orden={orden}\n   correlation_id={corr}\n   trace_id={uuid.UUID(corr).hex}")
            return orden
        if o[6][0] == b"CANCELADA":
            raise ErrorGrpc("orden cancelada: " + o.get(9, [b""])[0].decode())
        time.sleep(1)
    raise ErrorGrpc(f"la orden {orden} no se completó en 40 s")


def disputar(n):
    """n solicitudes simultáneas por el mismo asiento: solo una debe ganarlo."""
    token, corr = iniciar_sesion("comprador1"), str(uuid.uuid4())
    for e in rpc(token, "ListarEventos", {}, corr).get(1, []):
        ev = decodificar(e)[1][0].decode()
        asientos = rpc(token, "ObtenerDisponibilidad", {1: ev, 3: True}, corr).get(3, [])
        if asientos:
            break
    else:
        sys.exit("No hay asientos libres en ningún evento")
    asiento = decodificar(secrets.choice(asientos))[1][0].decode()

    def intento(_):
        try:
            rpc(token, "ReservarAsiento", {1: ev, 2: asiento, 3: str(uuid.uuid4())}, str(uuid.uuid4()))
            return "GANÓ el asiento"
        except (ErrorGrpc, OSError) as e:
            return str(e)
    with concurrent.futures.ThreadPoolExecutor(n) as ex:
        r = collections.Counter(ex.map(intento, range(n)))
    print(f"asiento={asiento}")
    for k, v in r.items():
        print(f"{v:4}  {k}")
    sys.exit(0 if r["GANÓ el asiento"] == 1 else "Se esperaba exactamente 1 ganador")


def main():
    a = argparse.ArgumentParser()
    a.add_argument("--segundos", type=int, default=0)
    a.add_argument("--por-segundo", type=float, default=2)
    a.add_argument("--compra-cada", type=int, default=10, help="una compra completa por cada N consultas")
    a.add_argument("--validar")
    a.add_argument("--mismo-asiento", type=int, default=0, help="cuántas solicitudes simultáneas por un asiento")
    a = a.parse_args()
    if a.validar is not None:
        r = rpc(iniciar_sesion("staff1"), "ValidarBoleto", {1: a.validar}, str(uuid.uuid4()))
        print("ADMITIDO orden", r[2][0].decode())
        return
    if a.mismo_asiento:
        disputar(a.mismo_asiento)
    token, emitido = iniciar_sesion("comprador1"), time.time()
    if not a.segundos:
        comprar(token, str(uuid.uuid4()))
        return
    fin, n, errores, evento = time.time() + a.segundos, 0, 0, None
    while time.time() < fin:
        t = time.time()
        try:
            if t - emitido > 200:
                token, emitido = iniciar_sesion("comprador1"), t
            corr = str(uuid.uuid4())
            if evento is None:
                evento = decodificar(rpc(token, "ListarEventos", {}, corr)[1][0])[1][0].decode()
            if n % a.compra_cada == a.compra_cada - 1:
                comprar(token, corr, False)
            else:
                rpc(token, "ObtenerDisponibilidad", {1: evento, 3: True}, corr)
        except (ErrorGrpc, OSError) as e:
            errores += 1
            print(time.strftime("%H:%M:%S"), e, flush=True)
        n += 1
        time.sleep(max(0, 1 / a.por_segundo - (time.time() - t)))
    print(f"{n} operaciones, {errores} errores")


if __name__ == "__main__":
    try:
        main()
    except ErrorGrpc as e:
        sys.exit(f"RECHAZADO {e}")
