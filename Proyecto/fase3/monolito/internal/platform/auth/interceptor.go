package auth

import (
	"context"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"ticketera/internal/shared/kernel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Mapa de permisos por método gRPC
var rolesPermitidos = map[string][]string{
	"/ticketera.TicketeraService/ListarEventos":         {"comprador", "organizador-staff", "administrador"},
	"/ticketera.TicketeraService/ObtenerDisponibilidad": {"comprador", "organizador-staff", "administrador"},
	"/ticketera.TicketeraService/ReservarAsiento":       {"comprador", "administrador"},
	"/ticketera.TicketeraService/CrearOrden":            {"comprador", "administrador"},
	"/ticketera.TicketeraService/ConsultarOrden":        {"comprador", "organizador-staff", "administrador"},
	"/ticketera.TicketeraService/ValidarBoleto":         {"organizador-staff", "administrador"},
}

func UnaryAuthInterceptor(verifier *oidc.IDTokenVerifier) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// Permitir Health Check sin token
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}

		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "metadata requerida")
		}

		// 1. Extraer o generar correlation_id
		corrID := uuid.NewString()
		if vals := md.Get("correlation_id"); len(vals) > 0 {
			corrID = vals[0]
		}
		ctx = context.WithValue(ctx, "correlation_id", corrID)

		// 2. Validar Bearer Token contra Keycloak
		authHeader := md.Get("authorization")
		if len(authHeader) == 0 || !strings.HasPrefix(authHeader[0], "Bearer ") {
			return nil, status.Error(codes.Unauthenticated, "token Bearer faltante")
		}
		rawToken := strings.TrimPrefix(authHeader[0], "Bearer ")

		idToken, err := verifier.Verify(ctx, rawToken)
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "token inválido o expirado")
		}

		// 3. Extraer roles del JWT y validar permiso
		var claims struct {
			RealmAccess struct {
				Roles []string `json:"roles"`
			} `json:"realm_access"`
		}
		_ = idToken.Claims(&claims)

		if !tienePermiso(claims.RealmAccess.Roles, rolesPermitidos[info.FullMethod]) {
			return nil, status.Error(codes.PermissionDenied, "rol sin permiso para este endpoint")
		}

		// Identidad disponible para los módulos (comprador = claim sub)
		ctx = kernel.ConIdentidad(ctx, idToken.Subject, claims.RealmAccess.Roles)

		return handler(ctx, req)
	}
}

func tienePermiso(userRoles, allowed []string) bool {
	for _, ur := range userRoles {
		for _, ar := range allowed {
			if ur == ar {
				return true
			}
		}
	}
	return false
}
