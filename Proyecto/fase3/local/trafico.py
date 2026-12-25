"""Genera consultas constantes a Inventario a traves de Envoy. Detener con Ctrl+C."""
import json
import os
import struct
import sys
import time
import urllib.parse
import urllib.request

PASSWORD = os.environ.get("DEMO_PASSWORD") or sys.exit("Defina DEMO_PASSWORD")
EVENT = os.environ.get("EVENT_ID", "11111111-1111-4111-8111-111111111111").encode()


def token():
    data = urllib.parse.urlencode({"grant_type": "password", "client_id": "ticketera-client",
                                   "username": "comprador1", "password": PASSWORD}).encode()
    url = "http://localhost:8080/realms/ticketera/protocol/openid-connect/token"
    return json.load(urllib.request.urlopen(url, data, timeout=10))["access_token"]


message = b"\x0a" + bytes([len(EVENT)]) + EVENT
frame = b"\x00" + struct.pack(">I", len(message)) + message
access, issued, count = token(), time.time(), 0
while True:
    try:
        if time.time() - issued > 200:
            access, issued = token(), time.time()
        request = urllib.request.Request(
            "http://localhost:8000/ticketera.TicketeraService/ObtenerDisponibilidad", frame,
            {"content-type": "application/grpc-web+proto", "x-grpc-web": "1", "authorization": "Bearer " + access})
        with urllib.request.urlopen(request, timeout=10) as response:
            status = response.headers.get("grpc-status")
            response.read()
        if status not in (None, "0"):
            print("grpc-status", status)
        count += 1
        if count % 100 == 0:
            print(count, "solicitudes")
    except Exception as error:
        print("error:", error)
    time.sleep(0.2)
