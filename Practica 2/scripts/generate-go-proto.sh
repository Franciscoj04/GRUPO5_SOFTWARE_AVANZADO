#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
PROTO_DIR="$ROOT_DIR/proto"
GO_GEN_DIR="$ROOT_DIR/services/go/internal/gen/eventospb"

command -v protoc >/dev/null 2>&1 || {
  echo "Error: protoc no está instalado" >&2
  exit 1
}
command -v protoc-gen-go >/dev/null 2>&1 || {
  echo "Error: instala protoc-gen-go y asegúrate de que esté en PATH" >&2
  exit 1
}
command -v protoc-gen-go-grpc >/dev/null 2>&1 || {
  echo "Error: instala protoc-gen-go-grpc y asegúrate de que esté en PATH" >&2
  exit 1
}

mkdir -p "$GO_GEN_DIR"
protoc \
  -I "$PROTO_DIR" \
  --go_out=paths=source_relative:"$GO_GEN_DIR" \
  --go-grpc_out=paths=source_relative:"$GO_GEN_DIR" \
  "$PROTO_DIR/evento.proto"

echo "Código Go generado en $GO_GEN_DIR"
