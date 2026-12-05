package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

func OpenSQLite(path string) (*SQLiteStore, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("init sqlite schema: %w", err)
	}
	return &SQLiteStore{db: db}, nil
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS torrent (
	infohash             TEXT PRIMARY KEY,
	source               TEXT,
	collection           TEXT,
	source_id            INTEGER,
	file_name            TEXT,
	url                  TEXT,
	name                 TEXT,
	size_bytes           INTEGER,
	trackers             TEXT,
	creation_date        INTEGER,
	seeders              INTEGER NOT NULL DEFAULT 0,
	leechers             INTEGER NOT NULL DEFAULT 0,
	completed            INTEGER NOT NULL DEFAULT 0,
	dht_peers            INTEGER NOT NULL DEFAULT 0,
	last_scraped         TEXT NOT NULL DEFAULT '',
	scrape_success_count INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS torrent_collection ON torrent(collection);
`

func (s *SQLiteStore) UpsertTorrent(t Torrent) error {
	trackers, err := json.Marshal(t.Trackers)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO torrent
	(infohash, source, collection, source_id, file_name, url, name, size_bytes, trackers, creation_date)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(infohash) DO UPDATE SET
	source=excluded.source,
	collection=excluded.collection,
	source_id=excluded.source_id,
	file_name=excluded.file_name,
	url=excluded.url,
	name=excluded.name,
	size_bytes=excluded.size_bytes,
	trackers=excluded.trackers,
	creation_date=excluded.creation_date
`, t.InfoHash, t.Source, t.Collection, t.SourceID, t.FileName, t.URL, t.Name, t.SizeBytes, string(trackers), t.CreationDate)
	return err
}

func (s *SQLiteStore) List() ([]Torrent, error) {
	rows, err := s.db.Query(`
SELECT infohash, source, collection, source_id, file_name, url, name, size_bytes, trackers, creation_date,
	seeders, leechers, completed, dht_peers, last_scraped, scrape_success_count
FROM torrent ORDER BY collection, file_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Torrent
	for rows.Next() {
		var t Torrent
		var trackers, lastScraped string
		if err := rows.Scan(
			&t.InfoHash, &t.Source, &t.Collection, &t.SourceID, &t.FileName, &t.URL, &t.Name,
			&t.SizeBytes, &trackers, &t.CreationDate,
			&t.Seeders, &t.Leechers, &t.Completed, &t.DHTPeers, &lastScraped, &t.ScrapeSuccessCount,
		); err != nil {
			return nil, err
		}
		if trackers != "" {
			_ = json.Unmarshal([]byte(trackers), &t.Trackers)
		}
		if lastScraped != "" {
			if ts, err := time.Parse(time.RFC3339, lastScraped); err == nil {
				t.LastScraped = ts
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ApplyHealth(infoHash string, h Health) error {
	res, err := s.db.Exec(`
UPDATE torrent SET
	seeders=max(seeders, ?),
	leechers=max(leechers, ?),
	completed=max(completed, ?),
	dht_peers=max(dht_peers, ?),
	last_scraped=?,
	scrape_success_count=scrape_success_count+1
WHERE infohash=?`,
		h.Seeders, h.Leechers, h.Completed, h.DHTPeers, h.At.UTC().Format(time.RFC3339), infoHash)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("apply health: unknown infohash %q", infoHash)
	}
	return nil
}

func (s *SQLiteStore) Flush() error { return nil }

func (s *SQLiteStore) Close() error { return s.db.Close() }
