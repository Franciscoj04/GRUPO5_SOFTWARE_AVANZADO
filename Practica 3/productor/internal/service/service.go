package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"ticketera-productor/internal/avro"
	producerkafka "ticketera-productor/internal/kafka"
)

type CreateOrderInput struct {
	OrderID        string
	Seat           string
	Amount         float64
	Currency       string
	IdempotencyKey string
	Date           string
	PaymentMethod  string
}

type CreatedOrder struct {
	OrderID        string
	EventID        string
	IdempotencyKey string
	Topic          string
	Partition      int32
	Offset         int64
	SchemaVersion  string
}

type Service struct {
	encoder  *avro.Encoder
	producer *producerkafka.Producer
	topic    string
	now      func() time.Time
}

func New(encoder *avro.Encoder, producer *producerkafka.Producer, topic string) *Service {
	return &Service{encoder: encoder, producer: producer, topic: topic, now: time.Now}
}

func (s *Service) CrearOrden(ctx context.Context, input CreateOrderInput) (CreatedOrder, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OrderID = strings.TrimSpace(input.OrderID)
	input.Seat = strings.TrimSpace(input.Seat)
	if err := validate(input); err != nil {
		return CreatedOrder{}, err
	}
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = "orden:" + input.OrderID
	}
	now := s.now().UTC()
	if input.Date == "" {
		input.Date = now.Format(time.RFC3339Nano)
	}
	eventID := uuid.NewString()
	document := map[string]any{
		"ordenId":        input.OrderID,
		"eventoId":       eventID,
		"asiento":        input.Seat,
		"monto":          input.Amount,
		"moneda":         input.Currency,
		"idempotencyKey": input.IdempotencyKey,
		"fecha":          input.Date,
		"metodoPago":     input.PaymentMethod,
	}
	if err := avro.ValidateDocument(document); err != nil {
		return CreatedOrder{}, err
	}
	payload, err := s.encoder.Encode(document)
	if err != nil {
		return CreatedOrder{}, err
	}
	metadata, err := s.producer.Publish(ctx, []byte(input.OrderID), payload)
	if err != nil {
		return CreatedOrder{}, err
	}
	return CreatedOrder{
		OrderID:        input.OrderID,
		EventID:        eventID,
		IdempotencyKey: input.IdempotencyKey,
		Topic:          s.topic,
		Partition:      metadata.Partition,
		Offset:         metadata.Offset,
		SchemaVersion:  s.encoder.Version(),
	}, nil
}

func validate(input CreateOrderInput) error {
	if input.OrderID == "" {
		return fmt.Errorf("orden_id es obligatorio")
	}
	if input.Seat == "" {
		return fmt.Errorf("asiento es obligatorio")
	}
	if input.Amount <= 0 || math.IsNaN(input.Amount) || math.IsInf(input.Amount, 0) {
		return fmt.Errorf("monto debe ser un número mayor que cero")
	}
	if len(input.Currency) != 3 {
		return fmt.Errorf("moneda debe usar un código ISO de 3 letras")
	}
	return nil
}
