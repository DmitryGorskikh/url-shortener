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
}

type Storage struct {
	mu       sync.Mutex
	urls     map[string]string
	filePath string
}

func New(filePath string) (*Storage, error) {
	s := &Storage{
		urls:     make(map[string]string),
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
	}
	return scanner.Err()
}

func (s *Storage) SaveBatch(pairs []URLPair) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var file *os.File
	if s.filePath != "" {
		f, err := os.OpenFile(s.filePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return err
		}
		defer f.Close()
		file = f
	}

	for _, p := range pairs {
		s.urls[p.ShortURL] = p.OriginalURL
		if file != nil {
			r := record{
				UUID:        strconv.Itoa(len(s.urls)),
				ShortURL:    p.ShortURL,
				OriginalURL: p.OriginalURL,
			}
			data, err := json.Marshal(r)
			if err != nil {
				return err
			}
			data = append(data, '\n')
			if _, err := file.Write(data); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Storage) Save(shortURL, originalURL string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for short, orig := range s.urls {
		if orig == originalURL {
			return short, ErrConflict
		}
	}
 
	s.urls[shortURL] = originalURL
 
	if s.filePath == "" {
		return shortURL, nil
	}

	file, err := os.OpenFile(s.filePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return "", err
	}
	defer file.Close()
 
	r := record{
		UUID:        strconv.Itoa(len(s.urls)),
		ShortURL:    shortURL,
		OriginalURL: originalURL,
	}
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if _, err := file.Write(data); err != nil {
		return "", nil
	}
	return shortURL, nil
}

func (s *Storage) Get(shortURL string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.urls[shortURL]
	return v, ok
}