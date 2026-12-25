FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/catalogo .

FROM alpine:3.23
RUN addgroup -S -g 10001 app && adduser -S -u 10001 -G app app
COPY --from=build /out/catalogo /usr/local/bin/catalogo
USER 10001:10001
ENV GRPC_PORT=50051
EXPOSE 50051
ENTRYPOINT ["/usr/local/bin/catalogo"]
