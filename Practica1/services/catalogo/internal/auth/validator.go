package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims son los datos del token que usa el servicio.
type Claims struct {
	jwt.RegisteredClaims
	PreferredUsername string `json:"preferred_username"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

// Usuario devuelve un nombre legible para guardar en "creado_por".
func (c *Claims) Usuario() string {
	if c.PreferredUsername != "" {
		return c.PreferredUsername
	}
	return c.Subject
}

func (c *Claims) TieneAlgunRol(permitidos []string) bool {
	for _, r := range c.RealmAccess.Roles {
		for _, p := range permitidos {
			if r == p {
				return true
			}
		}
	}
	return false
}

// Validator verifica firma (RS256 con JWKS), iss, aud y exp.
type Validator struct {
	jwks     *JWKS
	issuer   string
	audience string
}

func NewValidator(jwks *JWKS, issuer, audience string) *Validator {
	return &Validator{jwks: jwks, issuer: issuer, audience: audience}
}

func (v *Validator) Validate(ctx context.Context, raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims,
		func(t *jwt.Token) (any, error) {
			kid, _ := t.Header["kid"].(string)
			if kid == "" {
				return nil, errors.New("el token no trae kid")
			}
			return v.jwks.Key(ctx, kid)
		},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(5*time.Second),
	)
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// motivo traduce el error a una etiqueta corta para los logs (y para el troubleshooting).
func motivo(err error) string {
	switch {
	case errors.Is(err, jwt.ErrTokenExpired):
		return "token_vencido"
	case errors.Is(err, jwt.ErrTokenInvalidAudience):
		return "audiencia_incorrecta"
	case errors.Is(err, jwt.ErrTokenRequiredClaimMissing):
		return fmt.Sprintf("claim_requerido_ausente (%v)", err) // p. ej. el token no trae aud
	case errors.Is(err, jwt.ErrTokenInvalidIssuer):
		return "emisor_incorrecto"
	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		return "firma_invalida"
	case errors.Is(err, jwt.ErrTokenMalformed):
		return "token_malformado"
	default:
		return fmt.Sprintf("token_invalido (%v)", err)
	}
}
