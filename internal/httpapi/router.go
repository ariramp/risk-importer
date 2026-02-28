package httpapi

import (
	"net/http"
	"path/filepath"

	"risk-importer/internal/httpapi/handlers"
	"risk-importer/internal/service"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func NewRouter(importer *service.Importer, logger *zap.Logger) http.Handler {
	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// UI page
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join("internal", "httpapi", "static", "index.html")
		http.ServeFile(w, r, path)
	})

	imp := handlers.NewImportHandler(importer, logger)
	r.Post("/import", imp.Import)

	tables := handlers.NewTablesHandler(importer, logger)
	r.Get("/tables", tables.List)
	r.Get("/tables/{table}", tables.Data)

	return r
}
