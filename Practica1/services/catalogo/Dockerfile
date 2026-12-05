# Contexto de build: carpeta Practica1 (ver docker-compose.yml)
FROM golang:1.26-alpine AS build
RUN apk add --no-cache protobuf protobuf-dev
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6 \
 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
WORKDIR /src

COPY services/catalogo/go.mod services/catalogo/go.sum ./
RUN go mod download

COPY proto/catalogo.proto /proto/catalogo.proto
COPY services/catalogo/ ./
# Genera gen/catalogov1/*.pb.go desde el .proto compartido
RUN mkdir -p gen && protoc -I /proto --go_out=gen --go_opt=module=ticketera/catalogo/gen \
      --go-grpc_out=gen --go-grpc_opt=module=ticketera/catalogo/gen /proto/catalogo.proto
RUN CGO_ENABLED=0 go build -o /out/catalogo ./cmd/catalogo

FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
COPY --from=build /out/catalogo /usr/local/bin/catalogo
EXPOSE 50051
ENTRYPOINT ["catalogo"]
