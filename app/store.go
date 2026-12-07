package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cat — единственная сущность сервиса.
type Cat struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Age       int       `json:"age"`
	CreatedAt time.Time `json:"created_at"`
}

// ErrNotFound возвращается, когда котика с таким id нет.
var ErrNotFound = errors.New("cat not found")

// Store — слой хранения. Хендлеры знают только об интерфейсе,
// поэтому в тестах вместо Postgres подставляется in-memory фейк.
type Store interface {
	List(ctx context.Context) ([]Cat, error)
	Get(ctx context.Context, id int64) (Cat, error)
	Create(ctx context.Context, name string, age int) (Cat, error)
	Delete(ctx context.Context, id int64) error
	Ping(ctx context.Context) error
}

const schema = `
CREATE TABLE IF NOT EXISTS cats (
	id         BIGSERIAL PRIMARY KEY,
	name       TEXT        NOT NULL,
	age        INTEGER     NOT NULL CHECK (age >= 0),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// PostgresStore — реализация Store поверх пула соединений pgx.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore создаёт пул (каждый SQL-запрос попадает в трейс как спан)
// и создаёт таблицу, если её ещё нет. Пока база не поднялась (типично для
// docker compose и k8s), повторяет попытку раз в секунду до 30 секунд.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.Tracer = dbTracer{}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	for attempt := 1; attempt <= 30; attempt++ {
		if _, err = pool.Exec(ctx, schema); err == nil {
			return &PostgresStore{pool: pool}, nil
		}
		slog.Warn("database is not ready, retrying", "attempt", attempt, "error", err)
		select {
		case <-ctx.Done(): // SIGTERM во время ожидания базы
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	pool.Close()
	return nil, err
}

func (s *PostgresStore) Close() { s.pool.Close() }

func (s *PostgresStore) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *PostgresStore) List(ctx context.Context) ([]Cat, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, age, created_at FROM cats ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Cat])
}

// Колонки в SELECT/RETURNING идут в том же порядке, что и поля Cat:
// pgx.RowToStructByPos раскладывает их по позиции.

func (s *PostgresStore) Get(ctx context.Context, id int64) (Cat, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, age, created_at FROM cats WHERE id = $1`, id)
	if err != nil {
		return Cat{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Cat])
	if errors.Is(err, pgx.ErrNoRows) {
		return Cat{}, ErrNotFound
	}
	return c, err
}

func (s *PostgresStore) Create(ctx context.Context, name string, age int) (Cat, error) {
	rows, err := s.pool.Query(ctx,
		`INSERT INTO cats (name, age) VALUES ($1, $2) RETURNING id, name, age, created_at`, name, age)
	if err != nil {
		return Cat{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Cat])
}

func (s *PostgresStore) Delete(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM cats WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
