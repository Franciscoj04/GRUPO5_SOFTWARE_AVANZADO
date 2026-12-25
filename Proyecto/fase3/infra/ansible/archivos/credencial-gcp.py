#!/usr/bin/env python3
"""Credential provider de kubelet: usa la identidad de la VM para leer Artifact Registry (sin llaves guardadas)."""
import json
import sys
import urllib.request

peticion = json.load(sys.stdin)
req = urllib.request.Request(
    "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token",
    headers={"Metadata-Flavor": "Google"},
)
with urllib.request.urlopen(req, timeout=5) as r:
    token = json.load(r)["access_token"]
host = peticion["image"].split("/")[0]
json.dump({
    "apiVersion": "credentialprovider.kubelet.k8s.io/v1",
    "kind": "CredentialProviderResponse",
    "cacheKeyType": "Registry",
    "cacheDuration": "5m",
    "auth": {host: {"username": "oauth2accesstoken", "password": token}},
}, sys.stdout)
