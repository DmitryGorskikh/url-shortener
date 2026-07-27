package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouter(t *testing.T) {
	urls["knownID"] = "https://practicum.yandex.ru/"

	router := NewRouter("http://localhost:8080")

	type want struct {
		code		int
		location 	string
		bodyPrefix	string
	}

	tests := []struct {
		name	string
		method 	string
		path	string
		body  	string
		want	want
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
