package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"ticketera/internal/catalog/domain"
)

type Repo struct{ db *sql.DB }

func NewRepo(db *sql.DB) *Repo { return &Repo{db: db} }

func (r *Repo) ListarEventos(ctx context.Context, incluirCancelados bool) ([]domain.Evento, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, nombre, descripcion, lugar, fecha, estado, moneda
		FROM catalog.eventos
		WHERE ($1 OR estado = 'PROGRAMADO')
		ORDER BY fecha, nombre`, incluirCancelados)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var eventos []domain.Evento
	var ids []string
	for rows.Next() {
		e, err := scanEvento(rows)
		if err != nil {
			return nil, err
		}
		eventos = append(eventos, e)
		ids = append(ids, e.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(eventos) == 0 {
		return eventos, nil
	}
	zonas, err := r.zonas(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range eventos {
		eventos[i].Zonas = zonas[eventos[i].ID]
	}
	return eventos, nil
}

func (r *Repo) ObtenerEvento(ctx context.Context, id string) (domain.Evento, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, nombre, descripcion, lugar, fecha, estado, moneda
		FROM catalog.eventos WHERE id = $1`, id)
	e, err := scanEvento(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Evento{}, domain.ErrEventoNoEncontrado
	}
	if err != nil {
		return domain.Evento{}, err
	}
	zonas, err := r.zonas(ctx, []string{id})
	if err != nil {
		return domain.Evento{}, err
	}
	e.Zonas = zonas[id]
	return e, nil
}

type scanner interface{ Scan(dest ...any) error }

func scanEvento(s scanner) (domain.Evento, error) {
	var e domain.Evento
	var fecha time.Time
	var estado string
	if err := s.Scan(&e.ID, &e.Nombre, &e.Descripcion, &e.Lugar, &fecha, &estado, &e.Moneda); err != nil {
		return domain.Evento{}, err
	}
	e.Fecha = fecha.UTC().Format(time.RFC3339)
	e.Estado = domain.EstadoEvento(estado)
	return e, nil
}

func (r *Repo) zonas(ctx context.Context, eventoIDs []string) (map[string][]domain.Zona, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT evento_id, id, nombre, precio_centavos, capacidad
		FROM catalog.zonas WHERE evento_id = ANY($1::uuid[])
		ORDER BY precio_centavos DESC, id`, pq.Array(eventoIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]domain.Zona{}
	for rows.Next() {
		var eventoID string
		var z domain.Zona
		if err := rows.Scan(&eventoID, &z.ID, &z.Nombre, &z.PrecioCentavos, &z.Capacidad); err != nil {
			return nil, err
		}
		out[eventoID] = append(out[eventoID], z)
	}
	return out, rows.Err()
}
