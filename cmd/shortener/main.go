
package main
 
import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math/rand"
	"net/http"
	"time"
 
	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // регистрирует драйвер "pgx" для database/sql
 
	// ⚠️ путь модуля — как в go.mod (head -1 go.mod)
	"github.com/dmitrygorskikh/url-shortener/internal/auth"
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
 
// URLStore — интерфейс хранилища ссылок. Его реализуют и файловое/in-memory
// хранилище (*storage.Storage), и хранилище в БД (*storage.DBStore).
// Хендлеры зависят от интерфейса, поэтому реализацию можно подменять.
type URLStore interface {
	Save(userID, shortURL, originalURL string) (string, error)
	SaveBatch(userID string, pairs []storage.URLPair) error
	Get(shortURL string) (original string, deleted bool, exists bool)
	UserURLs(userID string) ([]storage.URLPair, error)
	DeleteBatch(userID string, ids []string) error
}
 
// Handler держит зависимости хендлеров: базовый URL, хранилище и БД.
type Handler struct {
	baseURL string
	store   URLStore
	db      *sql.DB // может быть nil, если БД не сконфигурирована
}
 
// shorten — POST /: создаёт короткую ссылку на основе baseURL из конфига.
func (h *Handler) shorten(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}
 
	userID := auth.UserID(r.Context())
	id := generateID(8)
	short, err := h.store.Save(userID, id, string(body))
	if err != nil && !errors.Is(err, storage.ErrConflict) {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
 
	// конфликт → 201 меняем на 409, но всё равно отдаём короткую ссылку
	status := http.StatusCreated
	if errors.Is(err, storage.ErrConflict) {
		status = http.StatusConflict
	}
 
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(status)
	w.Write([]byte(h.baseURL + "/" + short))
}
 
// структуры запроса/ответа для JSON-эндпоинта.
// Теги json:"..." задают имена полей в JSON.
type shortenRequest struct {
	URL string `json:"url"`
}
 
type shortenResponse struct {
	Result string `json:"result"`
}
 
// shortenJSON — POST /api/shorten: принимает {"url":...}, отдаёт {"result":...}.
func (h *Handler) shortenJSON(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	// декодируем тело запроса прямо из потока в структуру
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
 
	userID := auth.UserID(r.Context())
	id := generateID(8)
	short, err := h.store.Save(userID, id, req.URL)
	if err != nil && !errors.Is(err, storage.ErrConflict) {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
 
	status := http.StatusCreated
	if errors.Is(err, storage.ErrConflict) {
		status = http.StatusConflict
	}
 
	resp := shortenResponse{Result: h.baseURL + "/" + short}
 
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(resp)
}
 
// структуры для batch-эндпоинта.
type batchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}
 
type batchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}
 
// shortenBatch — POST /api/shorten/batch: сокращает пачку URL за раз.
func (h *Handler) shortenBatch(w http.ResponseWriter, r *http.Request) {
	var req []batchRequestItem
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if len(req) == 0 {
		http.Error(w, "empty batch", http.StatusBadRequest)
		return
	}
 
	userID := auth.UserID(r.Context())
	pairs := make([]storage.URLPair, 0, len(req))
	resp := make([]batchResponseItem, 0, len(req))
 
	for _, item := range req {
		id := generateID(8)
		pairs = append(pairs, storage.URLPair{ShortURL: id, OriginalURL: item.OriginalURL})
		resp = append(resp, batchResponseItem{
			CorrelationID: item.CorrelationID,
			ShortURL:      h.baseURL + "/" + id,
		})
	}
 
	// сохраняем всю пачку разом (в БД — одной транзакцией)
	if err := h.store.SaveBatch(userID, pairs); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
 
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}
 
// expand — GET /{id}: редирект на оригинал. Удалённый URL → 410 Gone.
func (h *Handler) expand(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
 
	original, deleted, ok := h.store.Get(id)
	if id == "" || !ok {
		http.Error(w, "not found", http.StatusBadRequest)
		return
	}
	if deleted {
		w.WriteHeader(http.StatusGone) // 410
		return
	}
 
	w.Header().Set("Location", original)
	w.WriteHeader(http.StatusTemporaryRedirect)
}
 
// deleteUserURLs — DELETE /api/user/urls: асинхронно помечает ссылки удалёнными.
// Принимает JSON-массив коротких id, сразу отвечает 202, удаляет в фоне.
func (h *Handler) deleteUserURLs(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
 
	var ids []string
	if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
 
	// удаление — в отдельной горутине, клиента не ждём (асинхронно)
	go func() {
		if err := h.store.DeleteBatch(userID, ids); err != nil {
			logger.Log.Info("delete batch error")
		}
	}()
 
	w.WriteHeader(http.StatusAccepted) // 202
}
 
// userURLItem — элемент ответа GET /api/user/urls.
type userURLItem struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}
 
// userURLs — GET /api/user/urls: все ссылки текущего пользователя.
func (h *Handler) userURLs(w http.ResponseWriter, r *http.Request) {
	// нет валидной куки → пользователь не аутентифицирован → 401
	if !auth.Authenticated(r.Context()) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
 
	userID := auth.UserID(r.Context())
	pairs, err := h.store.UserURLs(userID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
 
	// у пользователя нет ссылок → 204
	if len(pairs) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
 
	resp := make([]userURLItem, 0, len(pairs))
	for _, p := range pairs {
		resp = append(resp, userURLItem{
			ShortURL:    h.baseURL + "/" + p.ShortURL,
			OriginalURL: p.OriginalURL,
		})
	}
 
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}
 
// ping — GET /ping: проверяет соединение с БД. 200 если ок, иначе 500.
func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		http.Error(w, "database not configured", http.StatusInternalServerError)
		return
	}
 
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
 
	if err := h.db.PingContext(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
 
// NewRouter собирает роутер, прокидывая baseURL, хранилище и БД в хендлеры.
func NewRouter(baseURL string, store URLStore, db *sql.DB) chi.Router {
	h := &Handler{baseURL: baseURL, store: store, db: db}
 
	r := chi.NewRouter()
	r.Use(logger.RequestLogger)    // логирующий middleware на все маршруты
	r.Use(compress.GzipMiddleware) // gzip: распаковка запроса + сжатие ответа
	r.Use(auth.Middleware)         // аутентификация по подписанной куке
	r.Post("/", h.shorten)
	r.Post("/api/shorten", h.shortenJSON)
	r.Post("/api/shorten/batch", h.shortenBatch)
	r.Get("/api/user/urls", h.userURLs)
	r.Delete("/api/user/urls", h.deleteUserURLs)
	r.Get("/ping", h.ping)
	r.Get("/{id}", h.expand)
	return r
}
 
func main() {
	cfg := config.Parse()
 
	if err := logger.Initialize(); err != nil {
		panic(err)
	}
 
	// Выбор хранилища с фолбэком: БД → файл → память.
	var db *sql.DB
	var store URLStore
 
	switch {
	case cfg.DatabaseDSN != "":
		// есть DSN → хранилище в PostgreSQL
		var err error
		db, err = sql.Open("pgx", cfg.DatabaseDSN)
		if err != nil {
			panic(err)
		}
		defer db.Close()
 
		dbStore, err := storage.NewDBStore(db) // создаст таблицу, если её нет
		if err != nil {
			panic(err)
		}
		store = dbStore
 
	default:
		// нет DSN → файл (если задан путь) или память (если путь пустой).
		// Эту развилку storage.New делает сам по filePath.
		fileStore, err := storage.New(cfg.FileStoragePath)
		if err != nil {
			panic(err)
		}
		store = fileStore
	}
 
	if err := http.ListenAndServe(cfg.ServerAddress, NewRouter(cfg.BaseURL, store, db)); err != nil {
		panic(err)
	}
}