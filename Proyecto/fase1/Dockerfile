FROM golang:alpine AS builder
ENV GOTOOLCHAIN=auto
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /monolito ./cmd/server

# Imagen final ligera
FROM alpine:3.20
WORKDIR /app
COPY --from=builder /monolito /app/monolito
EXPOSE 50051
CMD ["/app/monolito"]