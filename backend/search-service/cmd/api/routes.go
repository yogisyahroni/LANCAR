package main

import (
	"net/http"

	"tembus/search-service/internal/handler"
	"tembus/search-service/internal/middleware"
)

func newMux(h *handler.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"search-service"}`))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready","service":"search-service"}`))
	})
	mux.HandleFunc("/api/v1/search", middleware.RequireMethod(http.MethodGet, h.Search))
	mux.HandleFunc("/api/v1/search/autocomplete", middleware.RequireMethod(http.MethodGet, h.Autocomplete))
	mux.HandleFunc("/api/v1/search/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			h.ClearHistory(w, r)
		} else {
			h.History(w, r)
		}
	})
	mux.HandleFunc("/internal/v1/search/index-events", h.IndexEvent)
	mux.HandleFunc("/internal/v1/search/rebuild", h.Rebuild)
	mux.HandleFunc("/api/v1/admin/search/synonyms", middleware.RequireMethods(h.Synonyms, http.MethodGet, http.MethodPost))
	mux.HandleFunc("/api/v1/admin/search/merchandising", middleware.RequireMethods(h.Merchandising, http.MethodGet, http.MethodPost))
	mux.HandleFunc("/api/v1/admin/search/quality", middleware.RequireMethod(http.MethodGet, h.Quality))
	mux.HandleFunc("/api/v1/admin/search/rebuild", h.Rebuild)
	return mux
}
