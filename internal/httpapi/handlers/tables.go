package handlers

import (
	"net/http"
	"strconv"

	"risk-importer/internal/service"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type TablesHandler struct {
	importer *service.Importer
	logger   *zap.Logger
}

func NewTablesHandler(importer *service.Importer, logger *zap.Logger) *TablesHandler {
	return &TablesHandler{importer: importer, logger: logger}
}

// GET /tables
func (h *TablesHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	tables, err := h.importer.ListTables(ctx)
	if err != nil {
		h.logger.Error("list tables failed", zap.Error(err))
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schema": "imports", "tables": tables})
}

// GET /tables/{table}?limit=50&offset=0
func (h *TablesHandler) Data(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	table := chi.URLParam(r, "table")
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	offset := parseInt(r.URL.Query().Get("offset"), 0)

	cols, rows, err := h.importer.GetTableData(ctx, table, limit, offset)
	if err != nil {
		// validation -> 400
		if _, ok := err.(*service.ValidationError); ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.logger.Error("get table data failed", zap.Error(err))
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"schema":  "imports",
		"table":   table,
		"limit":   limit,
		"offset":  offset,
		"columns": cols,
		"rows":    rows,
	})
}

func parseInt(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}
