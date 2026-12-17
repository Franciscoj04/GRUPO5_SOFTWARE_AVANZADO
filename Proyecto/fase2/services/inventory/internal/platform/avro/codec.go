// Package avro serializa eventos de dominio a Avro con el formato de Confluent Schema Registry
// (byte mágico 0 + id de esquema de 4 bytes big-endian + Avro binario) y los decodifica de vuelta.
//
// La API trabaja con JSON como formato intermedio: los módulos producen/consumen structs con tags JSON y
// este paquete convierte JSON <-> Avro según el esquema registrado. Así el dominio no conoce Avro.
package avro

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/linkedin/goavro/v2"

	"ticketera/schemas"
)

type campo struct {
	nombre string
	tipo   any
}

type entrada struct {
	id     int32
	codec  *goavro.Codec
	campos []campo
}

type Codec struct {
	url    string
	http   *http.Client
	mu     sync.RWMutex
	topico map[string]*entrada // tópico -> esquema registrado
	porID  map[int32]*entrada  // id de esquema -> esquema (para decodificar)
}

func New(registryURL string) *Codec {
	return &Codec{
		url:    strings.TrimRight(registryURL, "/"),
		http:   &http.Client{Timeout: 10 * time.Second},
		topico: map[string]*entrada{},
		porID:  map[int32]*entrada{},
	}
}

// Registrar sube todos los esquemas embebidos al Schema Registry (subject "<Tópico>-value") y guarda sus ids.
// Reintenta mientras el registry arranca. Una vez registrados, Codificar funciona aunque el registry caiga.
func (c *Codec) Registrar(ctx context.Context) error {
	archivos, err := fs.Glob(schemas.FS, "*.avsc")
	if err != nil {
		return err
	}
	for _, nombre := range archivos {
		raw, _ := schemas.FS.ReadFile(nombre)
		topic := strings.TrimSuffix(nombre, ".avsc")
		var id int32
		for intento := 1; ; intento++ {
			id, err = c.registrar(ctx, topic+"-value", string(raw))
			if err == nil {
				break
			}
			if intento >= 30 || ctx.Err() != nil {
				return fmt.Errorf("registrando %s: %w", nombre, err)
			}
			slog.Warn("Schema Registry no disponible, reintentando", "esquema", topic, "error", err)
			time.Sleep(2 * time.Second)
		}
		e, err := nuevaEntrada(id, string(raw))
		if err != nil {
			return fmt.Errorf("esquema %s inválido: %w", nombre, err)
		}
		c.guardar(topic, e)
		slog.Info("esquema Avro registrado", "subject", topic+"-value", "id", id)
	}
	return nil
}

func (c *Codec) guardar(topic string, e *entrada) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if topic != "" {
		c.topico[topic] = e
	}
	c.porID[e.id] = e
}

func (c *Codec) registrar(ctx context.Context, subject, schema string) (int32, error) {
	body, _ := json.Marshal(map[string]string{"schema": schema})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/subjects/"+subject+"/versions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/vnd.schemaregistry.v1+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var r struct {
		ID int32 `json:"id"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return 0, err
	}
	return r.ID, nil
}

func (c *Codec) esquemaPorID(ctx context.Context, id int32) (*entrada, error) {
	c.mu.RLock()
	e := c.porID[id]
	c.mu.RUnlock()
	if e != nil {
		return e, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/schemas/ids/%d", c.url, id), nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("consultando esquema %d: %w", id, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("esquema %d no encontrado (HTTP %d)", id, resp.StatusCode)
	}
	var r struct {
		Schema string `json:"schema"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	e, err = nuevaEntrada(id, r.Schema)
	if err != nil {
		return nil, err
	}
	c.guardar("", e)
	return e, nil
}

func nuevaEntrada(id int32, schema string) (*entrada, error) {
	codec, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, err
	}
	var def struct {
		Fields []struct {
			Name string `json:"name"`
			Type any    `json:"type"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(schema), &def); err != nil {
		return nil, err
	}
	e := &entrada{id: id, codec: codec}
	for _, f := range def.Fields {
		e.campos = append(e.campos, campo{nombre: f.Name, tipo: f.Type})
	}
	return e, nil
}

// Codificar convierte el documento JSON de un evento a Avro (formato Confluent) con el esquema del tópico.
func (c *Codec) Codificar(topic string, doc []byte) ([]byte, error) {
	c.mu.RLock()
	e := c.topico[topic]
	c.mu.RUnlock()
	if e == nil {
		return nil, fmt.Errorf("no hay esquema Avro registrado para el tópico %q", topic)
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("JSON inválido: %w", err)
	}
	native := make(map[string]any, len(e.campos))
	for _, f := range e.campos {
		v, ok := m[f.nombre]
		if !ok && !admiteNulo(f.tipo) {
			return nil, fmt.Errorf("evento %s: falta el campo obligatorio %q", topic, f.nombre)
		}
		nv, err := aNativo(f.tipo, v)
		if err != nil {
			return nil, fmt.Errorf("evento %s, campo %q: %w", topic, f.nombre, err)
		}
		native[f.nombre] = nv
	}
	bin, err := e.codec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("evento %s no cumple su esquema: %w", topic, err)
	}
	out := make([]byte, 5, 5+len(bin))
	binary.BigEndian.PutUint32(out[1:], uint32(e.id))
	return append(out, bin...), nil
}

// Decodificar convierte un mensaje Avro (formato Confluent) a JSON. Si el mensaje ya es JSON plano
// (empieza por '{') lo devuelve tal cual: tolera productores de prueba y mensajes previos a Avro.
func (c *Codec) Decodificar(ctx context.Context, msg []byte) ([]byte, error) {
	if len(msg) > 0 && msg[0] == '{' {
		return msg, nil
	}
	if len(msg) < 5 || msg[0] != 0 {
		return nil, errors.New("mensaje sin formato Confluent (falta el byte mágico)")
	}
	e, err := c.esquemaPorID(ctx, int32(binary.BigEndian.Uint32(msg[1:5])))
	if err != nil {
		return nil, err
	}
	native, _, err := e.codec.NativeFromBinary(msg[5:])
	if err != nil {
		return nil, fmt.Errorf("Avro corrupto: %w", err)
	}
	return json.Marshal(deNativo(native))
}

func admiteNulo(tipo any) bool {
	u, ok := tipo.([]any)
	if !ok {
		return false
	}
	for _, r := range u {
		if r == "null" {
			return true
		}
	}
	return false
}

func aNativo(tipo, v any) (any, error) {
	switch t := tipo.(type) {
	case string:
		switch t {
		case "string":
			s, ok := v.(string)
			if !ok {
				return nil, errors.New("se esperaba string")
			}
			return s, nil
		case "long", "int":
			n, ok := v.(json.Number)
			if !ok {
				return nil, errors.New("se esperaba número")
			}
			i, err := n.Int64()
			return i, err
		case "boolean":
			b, ok := v.(bool)
			if !ok {
				return nil, errors.New("se esperaba booleano")
			}
			return b, nil
		}
	case map[string]any:
		if t["logicalType"] == "timestamp-millis" {
			switch x := v.(type) {
			case string:
				return time.Parse(time.RFC3339Nano, x)
			case json.Number:
				ms, err := x.Int64()
				return time.UnixMilli(ms).UTC(), err
			}
			return nil, errors.New("se esperaba fecha RFC 3339 o milisegundos")
		}
		if t["type"] == "enum" {
			s, ok := v.(string)
			if !ok {
				return nil, errors.New("se esperaba un símbolo del enum")
			}
			return s, nil
		}
	case []any: // unión, p. ej. ["null","string"]
		if v == nil {
			return nil, nil
		}
		for _, rama := range t {
			if rama == "null" {
				continue
			}
			n, err := aNativo(rama, v)
			if err != nil {
				return nil, err
			}
			nombre, _ := rama.(string)
			return map[string]any{nombre: n}, nil
		}
	}
	return nil, fmt.Errorf("tipo Avro no soportado: %v", tipo)
}

func deNativo(v any) any {
	switch x := v.(type) {
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	case map[string]any:
		if len(x) == 1 { // rama de una unión: {"string": "valor"}
			for k, val := range x {
				if k == "string" || k == "long" || k == "int" || k == "boolean" {
					return deNativo(val)
				}
			}
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = deNativo(val)
		}
		return out
	}
	return v
}
