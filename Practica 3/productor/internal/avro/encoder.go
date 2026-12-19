package avro

import (
	"encoding/binary"
	"encoding/json"
	"fmt"

	"github.com/linkedin/goavro/v2"
)

// Encoder genera el wire format compatible con Apicurio/Confluent:
// byte mágico 0, schema id de 4 bytes y el payload Avro binario.
type Encoder struct {
	codec    *goavro.Codec
	schemaID int32
	version  string
}

func New(schema []byte, schemaID int32, version string) (*Encoder, error) {
	codec, err := goavro.NewCodec(string(schema))
	if err != nil {
		return nil, fmt.Errorf("schema Avro inválido: %w", err)
	}
	return &Encoder{codec: codec, schemaID: schemaID, version: version}, nil
}

func (e *Encoder) Version() string { return e.version }

func (e *Encoder) Encode(document map[string]any) ([]byte, error) {
	native := make(map[string]any, len(document))
	for key, value := range document {
		native[key] = value
	}
	if e.version == "2" {
		// goavro representa una unión ["null", "string"] con el nombre de la rama.
		if value, ok := native["metodoPago"].(string); ok && value != "" {
			native["metodoPago"] = map[string]any{"string": value}
		} else {
			native["metodoPago"] = nil
		}
	}

	payload, err := e.codec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("evento no cumple el schema Avro: %w", err)
	}
	wire := make([]byte, 5, 5+len(payload))
	wire[0] = 0
	binary.BigEndian.PutUint32(wire[1:], uint32(e.schemaID))
	return append(wire, payload...), nil
}

// ValidateDocument comprueba que el mapa se pueda convertir a JSON antes de Avro.
func ValidateDocument(document map[string]any) error {
	encoded, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("documento inválido: %w", err)
	}
	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return err
	}
	return nil
}
