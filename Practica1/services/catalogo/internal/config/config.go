// Package config lee la configuracion del servicio desde variables de entorno.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	GRPCPort string // CATALOGO_GRPC_PORT
	DBURL    string // CATALOGO_DB_URL
	Issuer   string // OIDC_ISSUER   (debe coincidir con el "iss" de los tokens)
	JWKSURL  string // OIDC_JWKS_URL (se consulta por la red interna de Docker)
	Audience string // CATALOGO_AUDIENCE
}

func Load() (Config, error) {
	c := Config{
		GRPCPort: getenv("CATALOGO_GRPC_PORT", "50051"),
		DBURL:    os.Getenv("CATALOGO_DB_URL"),
		Issuer:   os.Getenv("OIDC_ISSUER"),
		JWKSURL:  os.Getenv("OIDC_JWKS_URL"),
		Audience: getenv("CATALOGO_AUDIENCE", "catalogo-service"),
	}
	for name, v := range map[string]string{
		"CATALOGO_DB_URL": c.DBURL, "OIDC_ISSUER": c.Issuer, "OIDC_JWKS_URL": c.JWKSURL,
	} {
		if v == "" {
			return c, fmt.Errorf("falta la variable de entorno %s", name)
		}
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
