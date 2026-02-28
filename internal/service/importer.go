package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"risk-importer/internal/model"
	"risk-importer/internal/parser"
	"risk-importer/internal/repository"

	"go.uber.org/zap"
)

type Importer struct {
	repo   repository.ImportRepository
	logger *zap.Logger
}

func NewImporter(repo repository.ImportRepository, logger *zap.Logger) *Importer {
	return &Importer{repo: repo, logger: logger}
}

type ImportRequest struct {
	TableNameHint string
	Filename      string
	Ext           string // ".csv" ".xlsx"
	Data          []byte
}

const schemaName = "imports"

func (s *Importer) Import(ctx context.Context, req ImportRequest) (model.ImportResult, error) {
	if len(req.Data) == 0 {
		return model.ImportResult{}, &ValidationError{Message: "empty file"}
	}

	ext := strings.ToLower(strings.TrimSpace(req.Ext))
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(req.Filename))
	}

	var tbl parser.Table
	var err error

	switch ext {
	case ".csv":
		tbl, err = parser.ParseCSV(req.Data)
	case ".xlsx":
		tbl, err = parser.ParseXLSX(req.Data)
	default:
		return model.ImportResult{}, &ValidationError{Message: "unsupported file type (only .csv or .xlsx)"}
	}
	if err != nil {
		return model.ImportResult{}, &ValidationError{Message: "cannot parse file: " + err.Error()}
	}

	header, rows, err := normalizeTable(tbl.Header, tbl.Rows)
	if err != nil {
		return model.ImportResult{}, &ValidationError{Message: err.Error()}
	}

	// base name: ?table=... OR filename
	baseName := req.TableNameHint
	if strings.TrimSpace(baseName) == "" {
		baseName = strings.TrimSuffix(filepath.Base(req.Filename), ext)
	}

	// IMPORTANT: each import creates a new table
	tableName := uniqueTableName(baseName)

	columns, inferredRows, err := inferColumns(header, rows)
	if err != nil {
		return model.ImportResult{}, &ValidationError{Message: err.Error()}
	}

	if err := s.repo.CreateSchemaIfNotExists(ctx, schemaName); err != nil {
		return model.ImportResult{}, fmt.Errorf("create schema: %w", err)
	}

	if err := s.repo.CreateTable(ctx, schemaName, tableName, columns); err != nil {
		return model.ImportResult{}, fmt.Errorf("create table: %w", err)
	}

	loaded, err := s.repo.InsertRows(ctx, schemaName, tableName, columns, inferredRows)
	if err != nil {
		return model.ImportResult{}, fmt.Errorf("insert rows: %w", err)
	}

	return model.ImportResult{
		Schema:     schemaName,
		Table:      tableName,
		Columns:    columns,
		RowsLoaded: loaded,
	}, nil
}

func normalizeTable(header []string, rows [][]string) ([]string, [][]string, error) {
	if len(header) == 0 {
		return nil, nil, fmt.Errorf("missing header row")
	}

	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}

	colN := len(header)
	if colN == 0 {
		return nil, nil, fmt.Errorf("empty header")
	}

	outRows := make([][]string, 0, len(rows))
	for _, r := range rows {
		rr := make([]string, colN)
		for i := 0; i < colN; i++ {
			if i < len(r) {
				rr[i] = strings.TrimSpace(r[i])
			} else {
				rr[i] = ""
			}
		}

		allEmpty := true
		for i := 0; i < colN; i++ {
			if rr[i] != "" {
				allEmpty = false
				break
			}
		}
		if !allEmpty {
			outRows = append(outRows, rr)
		}
	}

	if len(outRows) == 0 {
		return nil, nil, fmt.Errorf("no data rows")
	}

	seen := map[string]int{}
	for i, h := range header {
		h = sanitizeIdentifier(h)
		if h == "" {
			h = fmt.Sprintf("col_%d", i+1)
		}
		if c, ok := seen[h]; ok {
			c++
			seen[h] = c
			h = fmt.Sprintf("%s_%d", h, c)
		} else {
			seen[h] = 1
		}
		header[i] = h
	}

	return header, outRows, nil
}

var reBad = regexp.MustCompile(`[^a-zA-Z0-9_]+`)
var reMultiUnderscore = regexp.MustCompile(`_+`)

func sanitizeIdentifier(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	s = reBad.ReplaceAllString(s, "_")
	s = reMultiUnderscore.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	s = strings.ToLower(s)

	if len(s) > 63 {
		s = s[:63]
	}
	return s
}

func uniqueTableName(base string) string {
	base = sanitizeIdentifier(base)
	if strings.TrimSpace(base) == "" {
		base = "imported_table"
	}

	ts := time.Now().UTC().Format("20060102_150405")

	// random suffix: 3 bytes => 6 hex chars
	var b [3]byte
	_, _ = rand.Read(b[:])
	sfx := hex.EncodeToString(b[:])

	name := fmt.Sprintf("%s_%s_%s", base, ts, sfx)
	if len(name) > 63 {
		name = name[:63]
	}
	return name
}

func inferColumns(header []string, rows [][]string) ([]model.Column, [][]any, error) {
	colN := len(header)
	types := make([]model.ColumnType, colN)
	for i := range types {
		types[i] = model.ColBool
	}

	for c := 0; c < colN; c++ {
		t := model.ColBool
		for _, r := range rows {
			v := strings.TrimSpace(r[c])
			if v == "" {
				continue
			}
			t = widenType(t, v)
			if t == model.ColText {
				break
			}
		}
		types[c] = t
	}

	cols := make([]model.Column, colN)
	for i := 0; i < colN; i++ {
		cols[i] = model.Column{Name: header[i], Type: types[i]}
	}

	out := make([][]any, 0, len(rows))
	for _, r := range rows {
		typed := make([]any, colN)
		for c := 0; c < colN; c++ {
			v := strings.TrimSpace(r[c])
			if v == "" {
				typed[c] = nil
				continue
			}
			val, err := convertValue(types[c], v)
			if err != nil {
				return nil, nil, fmt.Errorf(
					"value '%s' in column '%s' cannot be parsed as %s",
					v, header[c], types[c],
				)
			}
			typed[c] = val
		}
		out = append(out, typed)
	}

	return cols, out, nil
}

func widenType(curr model.ColumnType, v string) model.ColumnType {
	switch curr {
	case model.ColBool:
		if isBool(v) {
			return model.ColBool
		}
		curr = model.ColBigInt
		fallthrough
	case model.ColBigInt:
		if isInt(v) {
			return model.ColBigInt
		}
		curr = model.ColNumeric
		fallthrough
	case model.ColNumeric:
		if isNumeric(v) {
			return model.ColNumeric
		}
		curr = model.ColTimestamptz
		fallthrough
	case model.ColTimestamptz:
		if isTime(v) {
			return model.ColTimestamptz
		}
		return model.ColText
	default:
		return model.ColText
	}
}

func isBool(s string) bool {
	switch strings.ToLower(s) {
	case "true", "false", "1", "0", "yes", "no":
		return true
	default:
		return false
	}
}

func isInt(s string) bool {
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

func isNumeric(s string) bool {
	ss := strings.ReplaceAll(s, ",", ".")
	_, err := strconv.ParseFloat(ss, 64)
	return err == nil
}

func isTime(s string) bool {
	_, err := parseTime(s)
	return err == nil
}

func parseTime(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02",
		"2006-01-02 15:04:05",
		"02.01.2006",
		"02.01.2006 15:04:05",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			// if no timezone, treat as UTC
			switch l {
			case "2006-01-02", "2006-01-02 15:04:05", "02.01.2006", "02.01.2006 15:04:05":
				return t.UTC(), nil
			default:
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("unsupported datetime format")
}

func convertValue(t model.ColumnType, s string) (any, error) {
	switch t {
	case model.ColBool:
		switch strings.ToLower(s) {
		case "true", "1", "yes":
			return true, nil
		case "false", "0", "no":
			return false, nil
		default:
			return nil, fmt.Errorf("bad bool")
		}
	case model.ColBigInt:
		return strconv.ParseInt(s, 10, 64)
	case model.ColNumeric:
		// keep as string; postgres will cast to NUMERIC during COPY
		return strings.ReplaceAll(s, ",", "."), nil
	case model.ColTimestamptz:
		return parseTime(s)
	default:
		return s, nil
	}
}
func (s *Importer) ListTables(ctx context.Context) ([]string, error) {
	return s.repo.ListTables(ctx, schemaName)
}

func (s *Importer) GetTableData(ctx context.Context, table string, limit, offset int) ([]string, [][]any, error) {
	// тут можно добавить дополнительную валидацию имени, но repo уже безопасно экранирует identifier
	table = sanitizeIdentifier(table)
	if table == "" {
		return nil, nil, &ValidationError{Message: "invalid table name"}
	}
	return s.repo.GetTableData(ctx, schemaName, table, limit, offset)
}
