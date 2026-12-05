// Package store guarda y lee eventos en PostgreSQL.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound         = errors.New("evento no encontrado")
	ErrYaCancelado      = errors.New("el evento ya esta cancelado")
)

type Evento struct {
	ID          int64
	Nombre      string
	Descripcion string
	Fecha       time.Time
	Lugar       string
	Precio      float64
	Capacidad   int32
	Estado      string // ACTIVO | CANCELADO
	CreadoPor   string
}

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const cols = `id, nombre, descripcion, fecha, lugar, precio::float8, capacidad, estado, creado_por`

func scan(row pgx.Row) (*Evento, error) {
	var e Evento
	err := row.Scan(&e.ID, &e.Nombre, &e.Descripcion, &e.Fecha, &e.Lugar, &e.Precio, &e.Capacidad, &e.Estado, &e.CreadoPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &e, err
}

// Todas las consultas reciben ctx: si vence el deadline del cliente, la consulta se cancela.

func (s *Store) Listar(ctx context.Context, incluirCancelados bool) ([]*Evento, error) {
	q := `SELECT ` + cols + ` FROM eventos`
	if !incluirCancelados {
		q += ` WHERE estado = 'ACTIVO'`
	}
	q += ` ORDER BY fecha, id`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Evento
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) Obtener(ctx context.Context, id int64) (*Evento, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM eventos WHERE id = $1`, id))
}

func (s *Store) Crear(ctx context.Context, e *Evento) (*Evento, error) {
	return scan(s.pool.QueryRow(ctx,
		`INSERT INTO eventos (nombre, descripcion, fecha, lugar, precio, capacidad, creado_por)
		 VALUES ($1, $2, $3, $4, $5::float8, $6, $7)
		 RETURNING `+cols,
		e.Nombre, e.Descripcion, e.Fecha, e.Lugar, e.Precio, e.Capacidad, e.CreadoPor))
}

func (s *Store) Cancelar(ctx context.Context, id int64) (*Evento, error) {
	e, err := scan(s.pool.QueryRow(ctx,
		`UPDATE eventos SET estado = 'CANCELADO' WHERE id = $1 AND estado = 'ACTIVO' RETURNING `+cols, id))
	if errors.Is(err, ErrNotFound) {
		// No se actualizo nada: o no existe, o ya estaba cancelado.
		if _, err2 := s.Obtener(ctx, id); err2 == nil {
			return nil, ErrYaCancelado
		}
	}
	return e, err
}

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }
