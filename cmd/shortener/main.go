package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/dmitrygorskikh/url-shortener/internal/compress"
	"github.com/dmitrygorskikh/url-shortener/internal/config"
	"github.com/dmitrygorskikh/url-shortener/internal/logger"
	"github.com/dmitrygorskikh/url-shortener/internal/storage"
)

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func generateID(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.Intn(len(alphabet))]
	}
	return string(b)
}

type Handler struct {
	baseURL string
	store   *storage.Storage
	db 		*sql.DB
}

func (h *Handler) shorten(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}

	id := generateID(8)
	if err := h.store.Save(id, string(body)); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	w.Write([]byte(h.baseURL + "/" + id))
}

type shortenRequest struct {
	URL string `json:"url"`
}

type shortenResponse struct {
	Result string `json:"result"`
}

func (h *Handler) shortenJSON(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	id := generateID(8)
	if err := h.store.Save(id, req.URL); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	resp := shortenResponse{Result: h.baseURL + "/" + id}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

func (h *Handler) expand(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	original, ok := h.store.Get(id)
	if id == "" || !ok {
		http.Error(w, "not found", http.StatusBadRequest)
		return
	}

	w.Header().Set("Location", original)
	w.WriteHeader(http.StatusTemporaryRedirect)
}

func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		http.Error(w, "database not configurated", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func NewRouter(baseURL string, store *storage.Storage, db *sql.DB) chi.Router {
	h := &Handler{baseURL: baseURL, store: store, db: db}

	r := chi.NewRouter()
	r.Use(logger.RequestLogger)
	r.Use(compress.GzipMiddleware)
	r.Post("/", h.shorten)
	r.Post("/api/shorten", h.shortenJSON)
	r.Get("/ping", h.ping)
	r.Get("/{id}", h.expand)
	return r
}

func main() {
	cfg := config.Parse()

	if err := logger.Initialize(); err != nil {
		panic(err)
	}

	store, err := storage.New(cfg.FileStoragePath)
	if err != nil {
		panic(err)
	}

	var db *sql.DB
	if cfg.DatabaseDSN != ""{
		db, err = sql.Open("pgx", cfg.DatabaseDSN)
		if err != nil {
			panic(err)
		}
		defer db.Close()
	}

	if err := http.ListenAndServe(cfg.ServerAddress, NewRouter(cfg.BaseURL, store, db)); err != nil {
		panic(err)
	}
}