package main

import (
	"io"
	"math/rand"
	"net/http"
	"strings"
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


func handler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {

	case http.MethodPost:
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

	case http.MethodGet:
		id := strings.TrimPrefix(r.URL.Path, "/")

		original, ok := urls[id]
		if id == "" || !ok {
			http.Error(w, "not found", http.StatusBadRequest)
			return
		}
		w.Header().Set("Location", original)
		w.WriteHeader(http.StatusTemporaryRedirect)

	default:
		http.Error(w, "bad request", http.StatusBadRequest)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", handler)
	if err := http.ListenAndServe(":8080", mux); err != nil {
		panic(err)
	}
}
