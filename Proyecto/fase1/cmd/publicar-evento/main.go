// Publica UN evento Avro en Kafka (como lo haría Pagos o Notificaciones). Sirve para pruebas manuales y
// de Saga mientras esos módulos no existan.
//
//	publicar-evento <Topico> <clave> '<json>'
//
// Completa event_id, correlation_id y occurred_at si faltan. Variables: KAFKA_BROKERS, SCHEMA_REGISTRY_URL.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	kg "github.com/segmentio/kafka-go"

	"ticketera/internal/platform/avro"
	"ticketera/internal/shared/kernel"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "uso: publicar-evento <Topico> <clave> '<json>'")
		os.Exit(2)
	}
	topic, clave, doc := os.Args[1], os.Args[2], os.Args[3]

	var m map[string]any
	if err := json.Unmarshal([]byte(doc), &m); err != nil {
		fmt.Fprintln(os.Stderr, "JSON inválido:", err)
		os.Exit(2)
	}
	if _, ok := m["event_id"]; !ok {
		m["event_id"] = kernel.NuevoID()
	}
	if _, ok := m["correlation_id"]; !ok {
		m["correlation_id"] = "publicar-evento"
	}
	if _, ok := m["occurred_at"]; !ok {
		m["occurred_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	completo, _ := json.Marshal(m)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	codec := avro.New(envOr("SCHEMA_REGISTRY_URL", "http://schema-registry:8081"))
	if err := codec.Registrar(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "registro de esquemas:", err)
		os.Exit(1)
	}
	valor, err := codec.Codificar(topic, completo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se puede codificar:", err)
		os.Exit(1)
	}
	w := &kg.Writer{Addr: kg.TCP(envOr("KAFKA_BROKERS", "kafka:9092")), Balancer: &kg.Hash{}, RequiredAcks: kg.RequireAll}
	defer w.Close()
	err = w.WriteMessages(ctx, kg.Message{
		Topic: topic, Key: []byte(clave), Value: valor,
		Headers: []kg.Header{{Key: "correlation_id", Value: []byte(m["correlation_id"].(string))}},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo publicar:", err)
		os.Exit(1)
	}
	fmt.Printf("publicado %s clave=%s (%d bytes Avro)\n", topic, clave, len(valor))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
