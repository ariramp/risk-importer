package model

type ColumnType string

const (
	ColBool        ColumnType = "BOOLEAN"
	ColBigInt      ColumnType = "BIGINT"
	ColNumeric     ColumnType = "NUMERIC"
	ColTimestamptz ColumnType = "TIMESTAMPTZ"
	ColText        ColumnType = "TEXT"
)

type Column struct {
	Name string     `json:"name"`
	Type ColumnType `json:"type"`
}

type ImportResult struct {
	Schema     string   `json:"schema"`
	Table      string   `json:"table"`
	Columns    []Column `json:"columns"`
	RowsLoaded int      `json:"rows_loaded"`
}
