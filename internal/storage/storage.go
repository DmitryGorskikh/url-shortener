package storage
 
import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"sync"
)

var ErrConflict = errors.New("url already exists")

type URLPair struct {
	ShortURL    string
	OriginalURL string
}

type record struct {
	UUID        string `json:"uuid"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
	UserID      string `json:"user_id"`
}

type Storage struct {
	mu       sync.Mutex
	urls     map[string]string
	byUser	 map[string][]URLPair
	filePath string
	deleted map[string]bool
}

func New(filePath string) (*Storage, error) {
	s := &Storage{
		urls:     make(map[string]string),
		byUser:   make(map[string][]URLPair),
		filePath: filePath,
	}
 
	if filePath != "" {
		if err := s.load(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Storage) load() error {
	file, err := os.Open(s.filePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
 
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var r record
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			return err
		}
		s.urls[r.ShortURL] = r.OriginalURL
		s.byUser[r.UserID] = append(s.byUser[r.UserID], URLPair{r.ShortURL, r.OriginalURL})
	}
	return scanner.Err()
}

func (s *Storage) appendToFile(userID string, p URLPair) error {
	if s.filePath == "" {
		return nil
	}
	file, err := os.OpenFile(s.filePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	r := record{
		UUID:        strconv.Itoa(len(s.urls)),
		ShortURL:    p.ShortURL,
		OriginalURL: p.OriginalURL,
		UserID:      userID,
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = file.Write(data)
	return err
}

func (s *Storage) SaveBatch(userID string, pairs []URLPair) error {
	s.mu.Lock()
	defer s.mu.Unlock()
 
	for _, p := range pairs {
		s.urls[p.ShortURL] = p.OriginalURL
		s.byUser[userID] = append(s.byUser[userID], p)
		if err := s.appendToFile(userID, p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Storage) Save(userID, shortURL, originalURL string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
 
	for short, orig := range s.urls {
		if orig == originalURL {
			return short, ErrConflict
		}
	}
 
	s.urls[shortURL] = originalURL
	pair := URLPair{shortURL, originalURL}
	s.byUser[userID] = append(s.byUser[userID], pair)
 
	if err := s.appendToFile(userID, pair); err != nil {
		return "", err
	}
	return shortURL, nil
}

func (s *Storage) Get(shortURL string) (original string, deleted bool, exists bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.urls[shortURL]
	if !ok {
		return "", false, false
	}
	return v, s.deleted[shortURL], true
}

func (s *Storage) UserURLs(userID string) ([]URLPair, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byUser[userID], nil
}

func (s *Storage) DeleteBatch(userID string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	owned := make(map[string]bool)
	for _, p := range s.byUser[userID] {
		owned[p.ShortURL] = true
	}

	for _, id := range ids {
		if owned[id] {
			s.deleted[id] = true
		}
	}
	return nil
}