package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type ctxKey struct{}

// FromContext devuelve los claims del usuario autenticado.
func FromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(ctxKey{}).(*Claims)
	return c, ok
}

// NewInterceptor crea el interceptor unario que autentica y autoriza cada llamada.
//   - sin token / vencido / invalido -> UNAUTHENTICATED
//   - rol insuficiente               -> PERMISSION_DENIED
func NewInterceptor(v *Validator, perms Permissions) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		if PublicMethods[info.FullMethod] {
			return next(ctx, req)
		}

		raw, reason := bearerToken(ctx)
		if reason != "" {
			slog.Warn("acceso denegado", "metodo", info.FullMethod, "motivo", reason)
			return nil, status.Error(codes.Unauthenticated, "token ausente o con formato invalido")
		}

		claims, err := v.Validate(ctx, raw)
		if err != nil {
			slog.Warn("acceso denegado", "metodo", info.FullMethod, "motivo", motivo(err))
			if errors.Is(err, jwt.ErrTokenExpired) {
				return nil, status.Error(codes.Unauthenticated, "token vencido")
			}
			return nil, status.Error(codes.Unauthenticated, "token invalido")
		}

		roles, configurado := perms[info.FullMethod]
		if !configurado || !claims.TieneAlgunRol(roles) {
			slog.Warn("acceso denegado", "metodo", info.FullMethod, "motivo", "rol_insuficiente",
				"usuario", claims.Usuario(), "roles_token", claims.RealmAccess.Roles, "roles_requeridos", roles)
			return nil, status.Error(codes.PermissionDenied, "rol insuficiente para este metodo")
		}

		slog.Info("acceso permitido", "metodo", info.FullMethod, "usuario", claims.Usuario())
		return next(context.WithValue(ctx, ctxKey{}, claims), req)
	}
}

// bearerToken lee "authorization: Bearer <token>" de la metadata.
// Devuelve el token, o un motivo si falta o esta mal formado.
func bearerToken(ctx context.Context) (string, string) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", "sin_metadata"
	}
	vals := md.Get("authorization")
	if len(vals) == 0 {
		return "", "token_ausente"
	}
	scheme, token, found := strings.Cut(vals[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", "formato_authorization_invalido"
	}
	return strings.TrimSpace(token), ""
}
