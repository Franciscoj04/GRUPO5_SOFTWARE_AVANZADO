package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// JWKS guarda en cache las llaves publicas de Keycloak.
// Se recarga (a) cuando llega un token con un "kid" desconocido (rotacion de
// llave) y (b) cuando la cache supera su TTL. Entre recargas hay un minimo de
// minRefresh para que un "kid" falso no pueda saturar a Keycloak.
type JWKS struct {
	url        string
	client     *http.Client
	ttl        time.Duration
	minRefresh time.Duration

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time

	refreshMu   sync.Mutex
	lastAttempt time.Time
}

func NewJWKS(url string) *JWKS {
	return &JWKS{
		url:        url,
		client:     &http.Client{Timeout: 5 * time.Second},
		ttl:        10 * time.Minute,
		minRefresh: 5 * time.Second,
		keys:       map[string]*rsa.PublicKey{},
	}
}

// Key devuelve la llave publica del kid indicado.
func (j *JWKS) Key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	j.mu.RLock()
	k, ok := j.keys[kid]
	fresh := time.Since(j.fetchedAt) < j.ttl
	j.mu.RUnlock()
	if ok && fresh {
		return k, nil
	}

	err := j.refresh(ctx)
	if err != nil && ok {
		// Keycloak no responde pero la llave ya la conociamos: seguimos con ella.
		slog.Warn("no se pudo recargar JWKS, se usa la cache", "error", err)
		return k, nil
	}

	j.mu.RLock()
	k, ok = j.keys[kid]
	j.mu.RUnlock()
	if ok {
		return k, nil
	}
	if err != nil {
		return nil, fmt.Errorf("jwks no disponible: %w", err)
	}
	return nil, fmt.Errorf("kid %q no existe en el JWKS", kid)
}

func (j *JWKS) refresh(ctx context.Context) error {
	j.refreshMu.Lock()
	defer j.refreshMu.Unlock()
	if time.Since(j.lastAttempt) < j.minRefresh {
		return nil // otra peticion acaba de recargar
	}
	j.lastAttempt = time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.url, nil)
	if err != nil {
		return err
	}
	resp, err := j.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks respondio %d", resp.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Use == "enc" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return fmt.Errorf("el JWKS no contiene llaves RSA")
	}
	j.mu.Lock()
	j.keys, j.fetchedAt = keys, time.Now()
	j.mu.Unlock()
	slog.Info("JWKS recargado", "llaves", len(keys))
	return nil
}
