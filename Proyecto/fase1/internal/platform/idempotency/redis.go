// Package idempotency contiene el adaptador Redis reutilizable por todos los consumidores Kafka.
//
// Se usa SET NX con una marca temporal de "processing" y luego una marca "done". Si el proceso
// muere antes de terminar, la marca temporal expira y Kafka puede volver a entregar el evento.
// La persistencia de cada módulo sigue siendo la segunda barrera: vaciar Redis no duplica pagos ni
// boletos porque sus tablas tienen claves únicas y sus servicios son idempotentes.
package idempotency

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

type ClaimState uint8

const (
	ClaimAcquired ClaimState = iota
	ClaimCompleted
	ClaimInProgress
)

// Store es un cliente Redis pequeño, sin acoplar el dominio a un cliente específico.
// Una conexión por comando mantiene la implementación simple y evita compartir conexiones entre
// goroutines; los consumidores tienen poca frecuencia y Redis sigue siendo muy rápido para este uso.
type Store struct {
	addr   string
	prefix string
	ttl    time.Duration
	lease  time.Duration
}

func New(addr, prefix string, ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Store{addr: addr, prefix: strings.Trim(prefix, ":"), ttl: ttl, lease: 2 * time.Minute}
}

func (s *Store) key(eventID string) string {
	if s.prefix == "" {
		return "idempotency:" + eventID
	}
	return "idempotency:" + s.prefix + ":" + eventID
}

// Claim intenta reservar eventID para una ejecución. ClaimInProgress no significa que el evento
// esté terminado: el consumidor debe esperar y volver a reclamarlo, porque otra instancia podría
// estar procesándolo o haber muerto antes de liberar la marca temporal.
func (s *Store) Claim(ctx context.Context, eventID string) (ClaimState, error) {
	if eventID == "" {
		return ClaimAcquired, nil
	}
	seconds := int64(s.lease / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	reply, err := s.command(ctx, "SET", s.key(eventID), "processing", "NX", "EX", strconv.FormatInt(seconds, 10))
	if err != nil {
		return ClaimAcquired, err
	}
	if reply != nil {
		return ClaimAcquired, nil
	}

	value, err := s.command(ctx, "GET", s.key(eventID))
	if err != nil {
		return ClaimAcquired, err
	}
	if stringValue(value) == "done" {
		return ClaimCompleted, nil
	}
	return ClaimInProgress, nil
}

func (s *Store) Mark(ctx context.Context, eventID string) error {
	if eventID == "" {
		return nil
	}
	seconds := int64(s.ttl / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	_, err := s.command(ctx, "SET", s.key(eventID), "done", "EX", strconv.FormatInt(seconds, 10))
	return err
}

func (s *Store) Release(ctx context.Context, eventID string) error {
	if eventID == "" {
		return nil
	}
	_, err := s.command(ctx, "DEL", s.key(eventID))
	return err
}

// YaProcesado y Marcar mantienen compatibilidad con el puerto usado por el consumidor de Órdenes.
// Ese consumidor además valida las transiciones en PostgreSQL, por lo que la semántica "processing"
// no causa pérdida de mensajes durante una reentrega.
func (s *Store) YaProcesado(ctx context.Context, eventID string) (bool, error) {
	if eventID == "" {
		return false, nil
	}
	reply, err := s.command(ctx, "GET", s.key(eventID))
	return stringValue(reply) == "done", err
}

func (s *Store) Marcar(ctx context.Context, eventID string) error { return s.Mark(ctx, eventID) }

func (s *Store) command(ctx context.Context, args ...string) (any, error) {
	if s.addr == "" {
		return nil, errors.New("REDIS_ADDR vacío")
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	deadline := time.Now().Add(5 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)

	if err := writeCommand(conn, args...); err != nil {
		return nil, err
	}
	return readReply(bufio.NewReader(conn))
}

func writeCommand(w io.Writer, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func readReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return nil, errors.New("respuesta Redis vacía")
	}
	switch line[0] {
	case '+':
		return strings.TrimPrefix(line, "+"), nil
	case '-':
		return nil, errors.New(strings.TrimPrefix(line, "-"))
	case ':':
		return strconv.ParseInt(strings.TrimPrefix(line, ":"), 10, 64)
	case '$':
		n, err := strconv.Atoi(strings.TrimPrefix(line, "$"))
		if err != nil {
			return nil, err
		}
		if n == -1 {
			return nil, nil
		}
		value := make([]byte, n+2)
		if _, err := io.ReadFull(r, value); err != nil {
			return nil, err
		}
		return string(value[:n]), nil
	default:
		return nil, fmt.Errorf("tipo de respuesta Redis no soportado: %q", line)
	}
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}
