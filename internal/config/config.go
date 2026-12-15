package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	Source   SourceConfig   `json:"source"`
	Health   HealthConfig   `json:"health"`
	Store    StoreConfig    `json:"store"`
	Output   OutputConfig   `json:"output"`
	Mirror   MirrorConfig   `json:"mirror"`
	Populate PopulateConfig `json:"populate"`
	Scrape   ScrapeConfig   `json:"scrape"`
	Daemon   DaemonConfig   `json:"daemon"`
}

type SourceConfig struct {
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params"`
}

type HealthConfig struct {
	TrackerTimeoutSec  int    `json:"tracker_timeout_sec"`
	DHTEnabled         bool   `json:"dht_enabled"`
	DHTTimeoutSec      int    `json:"dht_timeout_sec"`
	Concurrency        int    `json:"concurrency"`
	TrackerConcurrency int    `json:"tracker_concurrency"`
	DHTNodesPath       string `json:"dht_nodes_path"`
}

type DaemonConfig struct {
	IntervalSec int `json:"interval_sec"`
}

type StoreConfig struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

type OutputConfig struct {
	JSON       string `json:"json"`
	HTML       string `json:"html"`
	Prometheus string `json:"prometheus"`
}

type MirrorConfig struct {
	Dir         string `json:"dir"`
	Concurrency int    `json:"concurrency"`
}

type PopulateConfig struct {
	FromMirror bool `json:"from_mirror"`
}

type ScrapeConfig struct {
	Collections []string `json:"collections"`
	Limit       int      `json:"limit"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	if c.Health.TrackerTimeoutSec == 0 {
		c.Health.TrackerTimeoutSec = 5
	}
	if c.Health.DHTTimeoutSec == 0 {
		c.Health.DHTTimeoutSec = 15
	}
	if c.Health.Concurrency == 0 {
		c.Health.Concurrency = 8
	}
	if c.Health.TrackerConcurrency == 0 {
		c.Health.TrackerConcurrency = 16
	}
	if c.Mirror.Concurrency == 0 {
		c.Mirror.Concurrency = 8
	}
	if c.Daemon.IntervalSec == 0 {
		c.Daemon.IntervalSec = 3600
	}
	if c.Store.Type == "" {
		c.Store.Type = "json"
	}
}

func (c *Config) validate() error {
	if c.Source.Type == "" {
		return fmt.Errorf("config: source.type is required")
	}
	if c.Store.Path == "" {
		return fmt.Errorf("config: store.path is required")
	}
	return nil
}
