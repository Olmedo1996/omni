package config

import (
	"fmt"
	"strings"
	"time"
)

// DefaultSearchTimeout is the time limit of one search query (spec 0032 §6).
const DefaultSearchTimeout = 3 * time.Second

func loadSearch(cfg *Config, getenv func(string) string) error {
	cfg.SearchTimeout = DefaultSearchTimeout
	if v := strings.TrimSpace(getenv("SEARCH_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 500*time.Millisecond || d > 30*time.Second {
			return fmt.Errorf("config: SEARCH_TIMEOUT %q must be a duration between 500ms and 30s", v)
		}
		cfg.SearchTimeout = d
	}
	return nil
}
