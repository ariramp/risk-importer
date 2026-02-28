package repository

import (
	"context"

	"risk-importer/internal/model"
)

type ImportRepository interface {
	CreateSchemaIfNotExists(ctx context.Context, schema string) error
	CreateTable(ctx context.Context, schema, table string, cols []model.Column) error
	InsertRows(ctx context.Context, schema, table string, cols []model.Column, rows [][]any) (int, error)

	// NEW
	ListTables(ctx context.Context, schema string) ([]string, error)
	GetTableData(ctx context.Context, schema, table string, limit, offset int) (columns []string, rows [][]any, err error)

	Close()
}
