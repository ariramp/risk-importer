package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"risk-importer/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Repo struct {
	pool   *pgxpool.Pool
	logger *zap.Logger
}

func New(dbURL string, logger *zap.Logger) (*Repo, error) {
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, fmt.Errorf("parse db url: %w", err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}

	return &Repo{pool: pool, logger: logger}, nil
}

func (r *Repo) Close() { r.pool.Close() }

func (r *Repo) CreateSchemaIfNotExists(ctx context.Context, schema string) error {
	q := fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", pgx.Identifier{schema}.Sanitize())
	_, err := r.pool.Exec(ctx, q)
	return err
}

func (r *Repo) CreateTable(ctx context.Context, schema, table string, cols []model.Column) error {
	if len(cols) == 0 {
		return fmt.Errorf("no columns")
	}

	var b strings.Builder
	b.WriteString("CREATE TABLE ")
	b.WriteString(pgx.Identifier{schema, table}.Sanitize())
	b.WriteString(" (")

	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(pgx.Identifier{c.Name}.Sanitize())
		b.WriteString(" ")
		b.WriteString(string(c.Type))
		b.WriteString(" NULL")
	}

	b.WriteString(")")

	_, err := r.pool.Exec(ctx, b.String())
	return err
}

func (r *Repo) InsertRows(ctx context.Context, schema, table string, cols []model.Column, rows [][]any) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}

	colNames := make([]string, 0, len(cols))
	for _, c := range cols {
		colNames = append(colNames, c.Name)
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	copyCount, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{schema, table},
		colNames,
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return int(copyCount), nil
}
func (r *Repo) ListTables(ctx context.Context, schema string) ([]string, error) {
	const q = `
		SELECT tablename
		FROM pg_catalog.pg_tables
		WHERE schemaname = $1
		ORDER BY tablename DESC
	`
	rows, err := r.pool.Query(ctx, q, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (r *Repo) GetTableData(ctx context.Context, schema, table string, limit, offset int) ([]string, [][]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	// Build safe query with identifier sanitize
	q := fmt.Sprintf("SELECT * FROM %s LIMIT $1 OFFSET $2", pgx.Identifier{schema, table}.Sanitize())

	rows, err := r.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	fds := rows.FieldDescriptions()
	cols := make([]string, len(fds))
	for i, fd := range fds {
		cols[i] = string(fd.Name)
	}

	var outRows [][]any
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		// Values() returns []any already
		outRows = append(outRows, values)
	}

	return cols, outRows, rows.Err()
}
