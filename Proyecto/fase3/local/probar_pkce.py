"""Prueba Authorization Code + PKCE (S256) contra Keycloak. Solo biblioteca estandar."""
import base64
import hashlib
import html
import json
import os
import re
import secrets
import sys
import urllib.error
import urllib.parse
import urllib.request

KEYCLOAK = os.environ.get("KEYCLOAK_PUBLIC_URL", "http://localhost:8080")
APP_URL = os.environ.get("APP_URL", "http://localhost:5173")
PASSWORD = os.environ.get("DEMO_PASSWORD")
OIDC = KEYCLOAK + "/realms/ticketera/protocol/openid-connect"
CLIENT_ID = "ticketera-web"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


OPENER = urllib.request.build_opener(NoRedirect)


def call(url, data=None, cookies=None):
    body = urllib.parse.urlencode(data).encode() if data else None
    request = urllib.request.Request(url, data=body)
    if cookies:
        request.add_header("Cookie", cookies)
    try:
        response = OPENER.open(request, timeout=20)
    except urllib.error.HTTPError as error:
        response = error
    return response.code, response.headers, response.read().decode()


def b64url(raw):
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def authorization_code(username, challenge):
    query = urllib.parse.urlencode({
        "client_id": CLIENT_ID,
        "redirect_uri": APP_URL + "/callback",
        "response_type": "code",
        "scope": "openid",
        "state": secrets.token_urlsafe(16),
        "code_challenge": challenge,
        "code_challenge_method": "S256",
    })
    status, headers, page = call(OIDC + "/auth?" + query)
    form = re.search(r'action="([^"]+)"', page)
    if status != 200 or not form:
        sys.exit(f"No se obtuvo el formulario de login (HTTP {status}). Revise APP_URL y el realm.")
    cookies = "; ".join(c.split(";")[0] for c in headers.get_all("Set-Cookie", []))
    status, headers, _ = call(html.unescape(form.group(1)),
                              {"username": username, "password": PASSWORD}, cookies)
    location = headers.get("Location", "")
    code = urllib.parse.parse_qs(urllib.parse.urlparse(location).query).get("code")
    if not code:
        sys.exit(f"Login rechazado para {username} (HTTP {status}). Revise DEMO_PASSWORD.")
    return code[0]


def exchange(code, verifier):
    data = {
        "grant_type": "authorization_code",
        "client_id": CLIENT_ID,
        "redirect_uri": APP_URL + "/callback",
        "code": code,
    }
    if verifier:
        data["code_verifier"] = verifier
    status, _, body = call(OIDC + "/token", data)
    return status, json.loads(body)


def main():
    if not PASSWORD:
        sys.exit("Defina la variable de entorno DEMO_PASSWORD")
    for username in ("comprador1", "staff1"):
        verifier = b64url(secrets.token_bytes(48))
        challenge = b64url(hashlib.sha256(verifier.encode()).digest())

        status, _ = exchange(authorization_code(username, challenge), None)
        if status == 200:
            sys.exit("FALLO: Keycloak entrego un token sin code_verifier")

        status, token = exchange(authorization_code(username, challenge), verifier)
        if status != 200:
            sys.exit(f"FALLO: canje con PKCE devolvio HTTP {status}: {token}")

        payload = token["access_token"].split(".")[1]
        claims = json.loads(base64.urlsafe_b64decode(payload + "=" * (-len(payload) % 4)))
        roles = claims.get("realm_access", {}).get("roles", [])
        print(f"OK {username}: sin verifier rechazado, con verifier token emitido")
        print(f"   issuer={claims['iss']}")
        print(f"   roles={roles}")


if __name__ == "__main__":
    main()
