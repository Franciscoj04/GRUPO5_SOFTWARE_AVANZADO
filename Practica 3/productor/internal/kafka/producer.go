package kafka

import (
	"context"
	"fmt"

	ckafka "github.com/confluentinc/confluent-kafka-go/v2/kafka"
)

type Metadata struct {
	Partition int32
	Offset    int64
}

type Producer struct {
	client *ckafka.Producer
	topic  string
}

func New(brokers, topic string) (*Producer, error) {
	client, err := ckafka.NewProducer(&ckafka.ConfigMap{
		"bootstrap.servers":                     brokers,
		"client.id":                             "ticketera-productor",
		"enable.idempotence":                    true,
		"acks":                                  "all",
		"retries":                               10,
		"max.in.flight.requests.per.connection": 5,
	})
	if err != nil {
		return nil, fmt.Errorf("creando productor Kafka: %w", err)
	}
	return &Producer{client: client, topic: topic}, nil
}

func (p *Producer) Publish(ctx context.Context, key, value []byte) (Metadata, error) {
	delivery := make(chan ckafka.Event, 1)

	if err := p.client.Produce(&ckafka.Message{
		TopicPartition: ckafka.TopicPartition{Topic: &p.topic, Partition: ckafka.PartitionAny},
		Key:            key,
		Value:          value,
	}, delivery); err != nil {
		return Metadata{}, fmt.Errorf("publicando en Kafka: %w", err)
	}

	select {
	case <-ctx.Done():
		return Metadata{}, ctx.Err()
	case event := <-delivery:
		message, ok := event.(*ckafka.Message)
		if !ok {
			return Metadata{}, fmt.Errorf("Kafka devolvió un evento de entrega inesperado: %T", event)
		}
		if message.TopicPartition.Error != nil {
			return Metadata{}, fmt.Errorf("entrega Kafka fallida: %w", message.TopicPartition.Error)
		}
		return Metadata{
			Partition: message.TopicPartition.Partition,
			Offset:    int64(message.TopicPartition.Offset),
		}, nil
	}
}

func (p *Producer) Close() {
	if p == nil || p.client == nil {
		return
	}
	p.client.Flush(10_000)
	p.client.Close()
}
