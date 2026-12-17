package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client usa la API compatible con Confluent que expone Apicurio Registry.
// La URL esperada termina en /apis/ccompat/v7.
type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.Contains(baseURL, "/apis/") {
		baseURL += "/apis/ccompat/v7"
	}
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

type response struct {
	ID int32 `json:"id"`
}

// Register registra una versión bajo el subject indicado y devuelve su schema id.
func (c *Client) Register(ctx context.Context, subject string, schema []byte) (int32, error) {
	payload, err := json.Marshal(struct {
		Schema string `json:"schema"`
	}{Schema: string(schema)})
	if err != nil {
		return 0, fmt.Errorf("serializando solicitud al registry: %w", err)
	}

	url := c.baseURL + "/subjects/" + subject + "/versions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, fmt.Errorf("creando solicitud al registry: %w", err)
	}
	req.Header.Set("Content-Type", "application/vnd.schemaregistry.v1+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("conectando con Apicurio: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, fmt.Errorf("leyendo respuesta del registry: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return 0, fmt.Errorf("Apicurio rechazó el schema (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var result response
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, fmt.Errorf("respuesta inválida de Apicurio: %w", err)
	}
	if result.ID <= 0 {
		return 0, fmt.Errorf("Apicurio devolvió un schema id inválido: %d", result.ID)
	}
	return result.ID, nil
}

// RegisterWithRetry permite que el productor arranque junto con Apicurio.
func (c *Client) RegisterWithRetry(ctx context.Context, subject string, schema []byte) (int32, error) {
	var lastErr error
	backoff := time.Second
	for attempt := 1; attempt <= 30; attempt++ {
		id, err := c.Register(ctx, subject, schema)
		if err == nil {
			return id, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return 0, ctx.Err()
		case <-timer.C:
		}
		if backoff < 8*time.Second {
			backoff *= 2
		}
	}
	return 0, fmt.Errorf("no se pudo registrar el schema después de varios intentos: %w", lastErr)
}
