package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	iss = "http://localhost:8080/realms/ticketera"
	aud = "catalogo-service"
	m   = catalogo // prefijo de metodos
)

type keyset struct {
	mu   sync.Mutex
	keys map[string]*rsa.PrivateKey
}

func (k *keyset) set(kid string) *rsa.PrivateKey {
	k.mu.Lock()
	defer k.mu.Unlock()
	pk, _ := rsa.GenerateKey(rand.Reader, 2048)
	k.keys = map[string]*rsa.PrivateKey{kid: pk} // reemplaza: simula rotacion
	return pk
}

func (k *keyset) handler(w http.ResponseWriter, _ *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []map[string]string
	for kid, pk := range k.keys {
		out = append(out, map[string]string{
			"kid": kid, "kty": "RSA", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(pk.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pk.E)).Bytes()),
		})
	}
	json.NewEncoder(w).Encode(map[string]any{"keys": out})
}

func token(t *testing.T, pk *rsa.PrivateKey, kid, issuer, audience string, exp time.Duration, roles ...string) string {
	t.Helper()
	c := jwt.MapClaims{
		"iss": issuer, "aud": audience, "sub": "u1", "preferred_username": "tester",
		"exp": time.Now().Add(exp).Unix(), "realm_access": map[string]any{"roles": roles},
	}
	tk := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tk.Header["kid"] = kid
	s, err := tk.SignedString(pk)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func call(t *testing.T, ic grpc.UnaryServerInterceptor, method, authz string) codes.Code {
	t.Helper()
	ctx := context.Background()
	if authz != "" {
		ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", authz))
	}
	_, err := ic(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method},
		func(context.Context, any) (any, error) { return "ok", nil })
	return status.Code(err)
}

func TestInterceptor(t *testing.T) {
	ks := &keyset{}
	pk := ks.set("k1")
	srv := httptest.NewServer(http.HandlerFunc(ks.handler))
	defer srv.Close()
	jwks := NewJWKS(srv.URL)
	jwks.minRefresh = 0
	ic := NewInterceptor(NewValidator(jwks, iss, aud), DefaultPermissions())

	tests := []struct {
		name, method, authz string
		want                codes.Code
	}{
		{"sin token", m + "ListarEventos", "", codes.Unauthenticated},
		{"formato sin Bearer", m + "ListarEventos", token(t, pk, "k1", iss, aud, time.Minute, "comprador"), codes.Unauthenticated},
		{"basura", m + "ListarEventos", "Bearer abc.def.ghi", codes.Unauthenticated},
		{"vencido", m + "ListarEventos", "Bearer " + token(t, pk, "k1", iss, aud, -time.Hour, "comprador"), codes.Unauthenticated},
		{"audiencia incorrecta", m + "ListarEventos", "Bearer " + token(t, pk, "k1", iss, "otro", time.Minute, "comprador"), codes.Unauthenticated},
		{"emisor incorrecto", m + "ListarEventos", "Bearer " + token(t, pk, "k1", "http://x", aud, time.Minute, "comprador"), codes.Unauthenticated},
		{"firmado con otra llave", m + "ListarEventos", "Bearer " + token(t, mustKey(), "k1", iss, aud, time.Minute, "comprador"), codes.Unauthenticated},
		{"comprador lista", m + "ListarEventos", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "comprador"), codes.OK},
		{"comprador no crea", m + "CrearEvento", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "comprador"), codes.PermissionDenied},
		{"organizador crea", m + "CrearEvento", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "organizador"), codes.OK},
		{"organizador no cancela", m + "CancelarEvento", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "organizador"), codes.PermissionDenied},
		{"admin cancela", m + "CancelarEvento", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "administrador"), codes.OK},
		{"sin roles", m + "ListarEventos", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute), codes.PermissionDenied},
		{"metodo fuera de la matriz", m + "Otro", "Bearer " + token(t, pk, "k1", iss, aud, time.Minute, "administrador"), codes.PermissionDenied},
		{"health publico", "/grpc.health.v1.Health/Check", "", codes.OK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := call(t, ic, tc.method, tc.authz); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	// Rotacion de llave: el realm genera una llave nueva (kid2); el servicio debe recargar el JWKS.
	pk2 := ks.set("k2")
	if got := call(t, ic, m+"ListarEventos", "Bearer "+token(t, pk2, "k2", iss, aud, time.Minute, "comprador")); got != codes.OK {
		t.Fatalf("tras rotar la llave: got %v, want OK", got)
	}
	if got := call(t, ic, m+"ListarEventos", "Bearer "+token(t, pk, "k1", iss, aud, time.Minute, "comprador")); got != codes.Unauthenticated {
		t.Fatalf("token con llave vieja: got %v, want Unauthenticated", got)
	}
}

func mustKey() *rsa.PrivateKey {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	return k
}
