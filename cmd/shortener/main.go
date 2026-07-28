package main

import (
	"io"
	"math/rand"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/dmitrygorskikh/url-shortener/internal/config"
	"github.com/dmitrygorskikh/url-shortener/internal/logger"
)

var urls = make(map[string]string)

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
}

func (h *Handler) shorten(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}

	id := generateID(8)
	urls[id] = string(body)

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	w.Write([]byte(h.baseURL + "/" + id))
}

func (h *Handler) expand(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
 
	original, ok := urls[id]
	if id == "" || !ok {
		http.Error(w, "not found", http.StatusBadRequest)
		return
	}
 
	w.Header().Set("Location", original)
	w.WriteHeader(http.StatusTemporaryRedirect)
}

func NewRouter(baseURL string) chi.Router {
	h := &Handler{baseURL: baseURL}

	r := chi.NewRouter()
	r.Use(logger.RequestLogger)
	r.Post("/", h.shorten)
	r.Get("/{id}", h.expand)
	return r
}

func main() {
	cfg := config.Parse()

	if err := logger.Initialize(); err != nil {
		panic(err)
	}

	if err := http.ListenAndServe(cfg.ServerAddress, NewRouter(cfg.BaseURL)); err != nil {
		panic(err)
	}
}