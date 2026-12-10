// Package job contiene el adaptador de entrada "temporizador": barre reservas vencidas.
package job

import (
	"context"
	"log/slog"
	"time"

	"ticketera/internal/inventory/app"
)

// Expirador ejecuta ExpirarReservas periódicamente hasta que ctx se cancele.
func Expirador(ctx context.Context, svc *app.Service, cada time.Duration) {
	t := time.NewTicker(cada)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := svc.ExpirarReservas(ctx, 100)
			if err != nil {
				slog.Error("fallo al expirar reservas", "error", err)
				continue
			}
			if n > 0 {
				slog.Info("reservas expiradas", "cantidad", n)
			}
		}
	}
}
