package avro

import (
	"encoding/binary"
	"testing"

	"github.com/linkedin/goavro/v2"
)

const schemaV2 = "{\"type\":\"record\",\"name\":\"OrdenCreada\",\"namespace\":\"com.usac.ticketera.eventos\",\"fields\":[{\"name\":\"ordenId\",\"type\":\"string\"},{\"name\":\"eventoId\",\"type\":\"string\"},{\"name\":\"asiento\",\"type\":\"string\"},{\"name\":\"monto\",\"type\":\"double\"},{\"name\":\"moneda\",\"type\":\"string\"},{\"name\":\"idempotencyKey\",\"type\":\"string\"},{\"name\":\"fecha\",\"type\":\"string\"},{\"name\":\"metodoPago\",\"type\":[\"null\",\"string\"],\"default\":null}]}"

func TestEncodeV2UsesConfluentWireFormatAndOptionalField(t *testing.T) {
	encoder, err := New([]byte(schemaV2), 42, "2")
	if err != nil {
		t.Fatal(err)
	}
	wire, err := encoder.Encode(map[string]any{
		"ordenId":        "orden-1",
		"eventoId":       "evento-1",
		"asiento":        "A-1",
		"monto":          125.5,
		"moneda":         "GTQ",
		"idempotencyKey": "idem-1",
		"fecha":          "2026-12-16T00:00:00Z",
		"metodoPago":     "VISA",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) <= 5 || wire[0] != 0 {
		t.Fatalf("wire format inválido: %v", wire)
	}
	if got := binary.BigEndian.Uint32(wire[1:5]); got != 42 {
		t.Fatalf("schema id = %d, se esperaba 42", got)
	}

	codec, err := goavro.NewCodec(schemaV2)
	if err != nil {
		t.Fatal(err)
	}
	native, _, err := codec.NativeFromBinary(wire[5:])
	if err != nil {
		t.Fatal(err)
	}
	union, ok := native.(map[string]any)["metodoPago"].(map[string]any)
	if !ok || union["string"] != "VISA" {
		t.Fatalf("metodoPago no fue codificado como unión Avro: %#v", native)
	}
}

func TestEncodeV2DefaultsOptionalFieldToNull(t *testing.T) {
	encoder, err := New([]byte(schemaV2), 7, "2")
	if err != nil {
		t.Fatal(err)
	}
	_, err = encoder.Encode(map[string]any{
		"ordenId":        "orden-1",
		"eventoId":       "evento-1",
		"asiento":        "A-1",
		"monto":          10.0,
		"moneda":         "GTQ",
		"idempotencyKey": "idem-1",
		"fecha":          "2026-12-16T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("el campo opcional debería usar null por defecto: %v", err)
	}
}
