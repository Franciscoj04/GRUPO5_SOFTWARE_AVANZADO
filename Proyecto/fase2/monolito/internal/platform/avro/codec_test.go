package avro

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// registryFalso simula Schema Registry: asigna ids incrementales por subject y sirve /schemas/ids/{id}.
func registryFalso(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	ids := map[string]int{}
	porID := map[int]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/subjects/"):
			var body struct{ Schema string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			subject := strings.Split(r.URL.Path, "/")[2]
			if _, ok := ids[subject]; !ok {
				ids[subject] = len(ids) + 1
				porID[ids[subject]] = body.Schema
			}
			fmt.Fprintf(w, `{"id":%d}`, ids[subject])
		case strings.HasPrefix(r.URL.Path, "/schemas/ids/"):
			var id int
			fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/schemas/ids/"), "%d", &id)
			s, ok := porID[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"schema": s})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func codecListo(t *testing.T) (*Codec, *httptest.Server) {
	t.Helper()
	srv := registryFalso(t)
	c := New(srv.URL)
	if err := c.Registrar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c, srv
}

func TestRegistraLosSeisEsquemas(t *testing.T) {
	c, _ := codecListo(t)
	for _, topic := range []string{"ReservaCreada", "ReservaExpirada", "OrdenCreada", "PagoAprobado", "PagoRechazado", "BoletoEmitido"} {
		if c.topico[topic] == nil {
			t.Errorf("falta el esquema de %s", topic)
		}
	}
}

func TestIdaYVueltaOrdenCreada(t *testing.T) {
	c, _ := codecListo(t)
	doc := `{"event_id":"e1","correlation_id":"c1","occurred_at":"2027-01-01T10:00:00.123Z","orden_id":"o1",
		"reserva_id":"r1","evento_id":"ev","asiento_id":"a1","comprador_id":"u1","monto_centavos":25000,
		"moneda":"GTQ","metodo_pago":"TARJETA_OK"}`
	bin, err := c.Codificar("OrdenCreada", []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if bin[0] != 0 || binary.BigEndian.Uint32(bin[1:5]) != uint32(c.topico["OrdenCreada"].id) {
		t.Fatal("cabecera Confluent incorrecta")
	}
	out, err := c.Decodificar(context.Background(), bin)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if m["orden_id"] != "o1" || m["monto_centavos"] != float64(25000) || m["metodo_pago"] != "TARJETA_OK" {
		t.Fatalf("datos alterados: %v", m)
	}
	if m["occurred_at"] != "2027-01-01T10:00:00.123Z" {
		t.Errorf("la fecha debe conservar milisegundos: %v", m["occurred_at"])
	}
}

func TestEnumYUnionNula(t *testing.T) {
	c, _ := codecListo(t)
	base := `"event_id":"e","correlation_id":"c","occurred_at":1798797600000,"pago_id":"p","orden_id":"o","motivo":"FONDOS_INSUFICIENTES"`
	for _, extra := range []string{``, `,"detalle":null`, `,"detalle":"saldo 0"`} {
		bin, err := c.Codificar("PagoRechazado", []byte("{"+base+extra+"}"))
		if err != nil {
			t.Fatalf("%q: %v", extra, err)
		}
		out, err := c.Decodificar(context.Background(), bin)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(out, &m)
		if m["motivo"] != "FONDOS_INSUFICIENTES" {
			t.Errorf("motivo: %v", m["motivo"])
		}
		if strings.Contains(extra, "saldo") && m["detalle"] != "saldo 0" {
			t.Errorf("detalle: %v", m["detalle"])
		}
	}
}

func TestRechazaEventosInvalidos(t *testing.T) {
	c, _ := codecListo(t)
	casos := map[string]string{
		"falta campo":   `{"event_id":"e"}`,
		"enum inválido": `{"event_id":"e","correlation_id":"c","occurred_at":1,"pago_id":"p","orden_id":"o","motivo":"MAGIA"}`,
		"tipo erróneo":  `{"event_id":"e","correlation_id":"c","occurred_at":1,"pago_id":"p","orden_id":"o","monto_centavos":"mucho"}`,
		"no es JSON":    `esto no es json`,
	}
	for nombre, doc := range casos {
		if _, err := c.Codificar("PagoRechazado", []byte(doc)); err == nil {
			t.Errorf("%s: debía fallar", nombre)
		}
	}
	if _, err := c.Codificar("TopicoInexistente", []byte(`{}`)); err == nil {
		t.Error("un tópico sin esquema debe fallar")
	}
}

func TestDecodificarConOtraInstanciaConsultaElRegistry(t *testing.T) {
	prod, srv := codecListo(t)
	bin, err := prod.Codificar("BoletoEmitido", []byte(`{"event_id":"e","correlation_id":"c","occurred_at":1798797600000,
		"boleto_id":"b","orden_id":"o","evento_id":"ev","asiento_id":"a","comprador_id":"u","codigo_qr":"QR-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	consumidor := New(srv.URL) // no registró nada: debe pedir el esquema por id
	out, err := consumidor.Decodificar(context.Background(), bin)
	if err != nil || !strings.Contains(string(out), `"codigo_qr":"QR-1"`) {
		t.Fatalf("out=%s err=%v", out, err)
	}
}

func TestDecodificarToleraJSONYRechazaBasura(t *testing.T) {
	c, _ := codecListo(t)
	if out, err := c.Decodificar(context.Background(), []byte(`{"a":1}`)); err != nil || string(out) != `{"a":1}` {
		t.Fatalf("JSON plano debe pasar: %s %v", out, err)
	}
	if _, err := c.Decodificar(context.Background(), []byte{1, 2, 3}); err == nil {
		t.Error("basura debe fallar")
	}
	if _, err := c.Decodificar(context.Background(), []byte{0, 0, 0, 0, 99, 1}); err == nil {
		t.Error("esquema desconocido debe fallar")
	}
}
