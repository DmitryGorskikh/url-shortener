package main

import (
	"io"
	"math/rand"
	"net/http"

	"github.com/go-chi/chi/v5"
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


func shortenHandler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}

	id := generateID(8)
	urls[id] = string(body)
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	w.Write([]byte("http://localhost:8080/" + id))
}

func expandHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
 
	original, ok := urls[id]
	if id == "" || !ok {
		http.Error(w, "not found", http.StatusBadRequest)
		return
	}
 
	w.Header().Set("Location", original)
	w.WriteHeader(http.StatusTemporaryRedirect)
}

func NewRouter() chi.Router {
	r := chi.NewRouter()
	r.Post("/", shortenHandler)
	r.Get("/{id}", expandHandler)
	return r
}

func main() {
	if err := http.ListenAndServe(":8080", NewRouter()); err != nil {
		panic(err)
	}
}