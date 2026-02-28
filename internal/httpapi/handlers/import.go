package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"risk-importer/internal/service"

	"go.uber.org/zap"
)

type ImportHandler struct {
	importer *service.Importer
	logger   *zap.Logger
}

func NewImportHandler(importer *service.Importer, logger *zap.Logger) *ImportHandler {
	return &ImportHandler{importer: importer, logger: logger}
}

func (h *ImportHandler) Import(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 64MB limit for multipart (can be adjusted)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart form", err)
		return
	}

	file, fh, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file is required (field name: file)", err)
		return
	}
	defer file.Close()

	tableHint := strings.TrimSpace(r.URL.Query().Get("table"))
	ext := strings.ToLower(filepath.Ext(fh.Filename))

	data, err := io.ReadAll(file)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cannot read file", err)
		return
	}

	res, err := h.importer.Import(ctx, service.ImportRequest{
		TableNameHint: tableHint,
		Filename:      fh.Filename,
		Ext:           ext,
		Data:          data,
	})
	if err != nil {
		var ve *service.ValidationError
		if errors.As(err, &ve) {
			writeErr(w, http.StatusBadRequest, ve.Message, ve)
			return
		}
		h.logger.Error("import failed", zap.Error(err))
		writeErr(w, http.StatusInternalServerError, "internal error", err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string, err error) {
	type resp struct {
		Error   string `json:"error"`
		Details string `json:"details,omitempty"`
	}
	out := resp{Error: msg}
	if err != nil {
		out.Details = err.Error()
	}
	writeJSON(w, status, out)
}
