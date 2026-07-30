package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmitrygorskikh/url-shortener/internal/storage"
)

func newTestStore(t *testing.T) *storage.Storage {
	t.Helper()
	s, err := storage.New("")
	if err != nil {
		t.Fatalf("не удалось создать хранилище: %v", err)
	}
	return s
}

func TestRouter(t *testing.T) {
	store := newTestStore(t)
	store.Save("knownID", "https://practicum.yandex.ru/")

	router := NewRouter("http://localhost:8080", store, nil)

	type want struct {
		code       int
		location   string
		bodyPrefix string
	}

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   want
	}{
		{
			name:   "POST создаёт короткую ссылку",
			method: http.MethodPost,
			path:   "/",
			body:   "https://practicum.yandex.ru/",
			want:   want{code: http.StatusCreated, bodyPrefix: "http://localhost:8080/"},
		},
		{
			name:   "POST с пустым телом возвращает 400",
			method: http.MethodPost,
			path:   "/",
			body:   "",
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:   "GET по известному id делает редирект",
			method: http.MethodGet,
			path:   "/knownID",
			want:   want{code: http.StatusTemporaryRedirect, location: "https://practicum.yandex.ru/"},
		},
		{
			name:   "GET по неизвестному id возвращает 400",
			method: http.MethodGet,
			path:   "/doesnotexist",
			want:   want{code: http.StatusBadRequest},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			result := recorder.Result()
			defer result.Body.Close()

			if result.StatusCode != tt.want.code {
				t.Errorf("код ответа = %d, хотим %d", result.StatusCode, tt.want.code)
			}

			if tt.want.location != "" {
				got := result.Header.Get("Location")
				if got != tt.want.location {
					t.Errorf("Location = %q, хотим %q", got, tt.want.location)
				}
			}

			if tt.want.bodyPrefix != "" {
				body, err := io.ReadAll(result.Body)
				if err != nil {
					t.Fatalf("не удалось прочитать тело: %v", err)
				}
				if !strings.HasPrefix(string(body), tt.want.bodyPrefix) {
					t.Errorf("тело = %q, хотим префикс %q", string(body), tt.want.bodyPrefix)
				}
			}
		})
	}
}

func TestShortenJSON(t *testing.T) {
	router := NewRouter("http://localhost:8080", newTestStore(t), nil)

	body := strings.NewReader(`{"url":"https://practicum.yandex.ru"}`)
	request := httptest.NewRequest(http.MethodPost, "/api/shorten", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	result := recorder.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusCreated {
		t.Fatalf("код = %d, хотим 201", result.StatusCode)
	}
	if ct := result.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, хотим application/json", ct)
	}

	var resp shortenResponse
	if err := json.NewDecoder(result.Body).Decode(&resp); err != nil {
		t.Fatalf("не удалось распарсить JSON-ответ: %v", err)
	}
	if !strings.HasPrefix(resp.Result, "http://localhost:8080/") {
		t.Errorf("result = %q, хотим префикс http://localhost:8080/", resp.Result)
	}

	bad := strings.NewReader(`{"url":`)
	request = httptest.NewRequest(http.MethodPost, "/api/shorten", bad)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Result().StatusCode != http.StatusBadRequest {
		t.Errorf("для битого JSON код = %d, хотим 400", recorder.Result().StatusCode)
	}
}

func TestGzip(t *testing.T) {
	router := NewRouter("http://localhost:8080", newTestStore(t), nil)

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(`{"url":"https://practicum.yandex.ru"}`))
	zw.Close()

	request := httptest.NewRequest(http.MethodPost, "/api/shorten", &buf)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Encoding", "gzip")
	request.Header.Set("Accept-Encoding", "gzip")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	result := recorder.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusCreated {
		t.Fatalf("код = %d, хотим 201", result.StatusCode)
	}
	if result.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("ответ не сжат: Content-Encoding = %q", result.Header.Get("Content-Encoding"))
	}

	zr, err := gzip.NewReader(result.Body)
	if err != nil {
		t.Fatalf("не удалось создать gzip-reader: %v", err)
	}
	defer zr.Close()

	body, _ := io.ReadAll(zr)
	if !strings.Contains(string(body), "result") {
		t.Errorf("в распакованном ответе нет поля result: %s", string(body))
	}
}