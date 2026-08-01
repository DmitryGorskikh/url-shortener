package storage
 
import "database/sql"
 
// DBStore — хранилище ссылок в PostgreSQL.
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
 
// createTable создаёт таблицу urls, если её нет.
// original_url UNIQUE — БД сама запрещает дубли; user_id — владелец ссылки.
func (s *DBStore) createTable() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id            SERIAL PRIMARY KEY,
			short_url     TEXT UNIQUE NOT NULL,
			original_url  TEXT UNIQUE NOT NULL,
			user_id       TEXT NOT NULL,
			is_deleted    BOOLEAN NOT NULL DEFAULT FALSE
		)`)
	return err
}
 
// Save вставляет пару. При дубле original_url возвращает существующий
// short_url и ErrConflict.
func (s *DBStore) Save(userID, shortURL, originalURL string) (string, error) {
	var stored string
	err := s.db.QueryRow(`
		INSERT INTO urls (short_url, original_url, user_id)
		VALUES ($1, $2, $3)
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
 
// SaveBatch вставляет пачку в одной транзакции; дубли пропускает.
func (s *DBStore) SaveBatch(userID string, pairs []URLPair) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
 
	stmt, err := tx.Prepare(`
		INSERT INTO urls (short_url, original_url, user_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (original_url) DO NOTHING`)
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
 
// Get возвращает оригинальный URL, признак удаления и признак существования.
func (s *DBStore) Get(shortURL string) (original string, deleted bool, exists bool) {
	err := s.db.QueryRow(
		`SELECT original_url, is_deleted FROM urls WHERE short_url = $1`,
		shortURL,
	).Scan(&original, &deleted)
	if err != nil {
		return "", false, false
	}
	return original, deleted, true
}
 
// DeleteBatch помечает ссылки удалёнными одним batch-обновлением в транзакции.
// Удаляются только ссылки, принадлежащие userID.
func (s *DBStore) DeleteBatch(userID string, ids []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
 
	stmt, err := tx.Prepare(
		`UPDATE urls SET is_deleted = TRUE WHERE short_url = $1 AND user_id = $2`)
	if err != nil {
		return err
	}
	defer stmt.Close()
 
	for _, id := range ids {
		if _, err := stmt.Exec(id, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
 
// UserURLs возвращает все ссылки пользователя.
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