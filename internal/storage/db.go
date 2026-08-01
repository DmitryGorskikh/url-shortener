package storage
 
import "database/sql"

type DBStore struct {
	db *sql.DB
}

func NewDBStore(db *sql.DB) (*DBStore, error) {
	s := &DBStore{db: db}
	if err := s.createTable(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *DBStore) createTable() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id            SERIAL PRIMARY KEY,
			short_url     TEXT UNIQUE NOT NULL,
			original_url  TEXT UNIQUE NOT NULL
		)`)
	return err
}

func (s *DBStore) Save(userID, shortURL, originalURL string) (string, error) {
	var stored string
	err := s.db.QueryRow(`
		INSERT INTO urls (short_url, original_url)
		VALUES ($1, $2)
		ON CONFLICT (original_url) DO UPDATE SET original_url = EXCLUDED.original_url
		RETURNING short_url`,
		shortURL, originalURL, userID,
	).Scan(&stored)

	if err != nil {
		return "", err
	}

	if stored != shortURL {
		return stored, ErrConflict
	}
	return shortURL, nil
}
	

func (s *DBStore) SaveBatch(userID string, pairs []URLPair) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO urls (short_url, original_url) VALUES ($1, $2) ON CONFLICT (original_url) DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, p := range pairs {
		if _, err := stmt.Exec(p.ShortURL, p.OriginalURL, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *DBStore) Get(shortURL string) (string, bool) {
	var original string
	err := s.db.QueryRow(
		`SELECT original_url FROM urls WHERE short_url = $1`,
		shortURL,
	).Scan(&original)
	if err != nil {
		return "", false
	}
	return original, true
}

func (s *DBStore) UserURLs(userID string) ([]URLPair, error) {
	rows, err := s.db.Query(
		`SELECT short_url, original_url FROM urls WHERE user_id = $1`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []URLPair
	for rows.Next() {
		var p URLPair
		if err := rows.Scan(&p.ShortURL, &p.OriginalURL); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}