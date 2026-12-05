package http

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type healthHandler struct {
	pool *pgxpool.Pool
}

func newHealthHandler(pool *pgxpool.Pool) *healthHandler {
	return &healthHandler{pool: pool}
}

func (h *healthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.pool.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database-unavailable")
		return
	}

	writeJSON(w, http.StatusOK, "health-check-passed", map[string]string{"status": "ok"})
}
