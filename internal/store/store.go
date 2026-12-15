package store

import "time"

type Torrent struct {
	InfoHash     string   `json:"infohash"`
	Source       string   `json:"source"`
	Collection   string   `json:"collection"`
	SourceID     int      `json:"source_id"`
	FileName     string   `json:"file_name"`
	URL          string   `json:"url"`
	Name         string   `json:"name"`
	SizeBytes    int64    `json:"size_bytes"`
	Trackers     []string `json:"trackers"`
	CreationDate int64    `json:"creation_date"`

	Seeders            int       `json:"seeders"`
	Leechers           int       `json:"leechers"`
	Completed          int       `json:"completed"`
	DHTPeers           int       `json:"dht_peers"`
	LastScraped        time.Time `json:"last_scraped"`
	ScrapeSuccessCount int       `json:"scrape_success_count"`
}

type Health struct {
	Seeders   int
	Leechers  int
	Completed int
	DHTPeers  int
	At        time.Time
}

type Store interface {
	UpsertTorrent(t Torrent) error
	List() ([]Torrent, error)
	ApplyHealth(infoHash string, h Health) error
	ApplyHealthBatch(hs map[string]Health) (int, error)
	Flush() error
	Close() error
}

type Historian interface {
	History(infoHash string, limit int) ([]Health, error)
	AllHistory(perInfohashLimit int) (map[string][]Health, error)
}
