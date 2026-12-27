"""Lee o cambia las URLs de redirección del cliente ticketera-web con el API de administración de Keycloak.
   python keycloak.py ver                    python keycloak.py fijar https://host [https://otro-host]
Necesita PUBLIC_HOST y KC_PASSWORD en el entorno (lib.sh los carga)."""
import json, os, sys, urllib.parse, urllib.request

BASE = f"https://{os.environ['PUBLIC_HOST']}/auth"


def pedir(ruta, datos=None, metodo=None, token=None):
    cab = {"Authorization": "Bearer " + token, "Content-Type": "application/json"} if token else {}
    r = urllib.request.urlopen(urllib.request.Request(BASE + ruta, datos, cab, method=metodo), timeout=20).read()
    return json.loads(r) if r else None


token = pedir("/realms/master/protocol/openid-connect/token", urllib.parse.urlencode(
    {"grant_type": "password", "client_id": "admin-cli", "username": "admin", "password": os.environ["KC_PASSWORD"]}).encode())["access_token"]
c = pedir("/admin/realms/ticketera/clients?clientId=ticketera-web", token=token)[0]
if sys.argv[1] == "fijar":
    c["redirectUris"], c["webOrigins"] = [u + "/*" for u in sys.argv[2:]], sys.argv[2:]
    pedir(f"/admin/realms/ticketera/clients/{c['id']}", json.dumps(c).encode(), "PUT", token)
print("Valid redirect URIs:", *c["redirectUris"])
print("Web origins:        ", *c["webOrigins"])
