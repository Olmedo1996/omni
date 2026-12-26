package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Meta configures the Messenger and Instagram channels (spec 0051). The account data of
// each page or account (id, token, App Secret) is per connection, typed in the inbox form.
type Meta struct {
	// MessengerEnabled and InstagramEnabled register each provider (MESSENGER_ENABLED,
	// INSTAGRAM_ENABLED, default false).
	MessengerEnabled bool
	InstagramEnabled bool
	// GraphAPIVersion is the API version of both channels (META_GRAPH_API_VERSION, such as
	// v24.0). Empty uses the version the adapter pins.
	GraphAPIVersion string
	// GraphBaseURL and InstagramBaseURL replace https://graph.facebook.com and
	// https://graph.instagram.com (META_GRAPH_BASE_URL, INSTAGRAM_GRAPH_BASE_URL): only for a
	// fake Meta in tests and local runs, never accepted in production.
	GraphBaseURL     string
	InstagramBaseURL string
}

func loadMeta(cfg *Config, getenv func(string) string) error {
	for key, dst := range map[string]*bool{"MESSENGER_ENABLED": &cfg.Meta.MessengerEnabled, "INSTAGRAM_ENABLED": &cfg.Meta.InstagramEnabled} {
		if v := getenv(key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("config: %s %q is not true or false", key, v)
			}
			*dst = b
		}
	}
	if v := strings.TrimSpace(getenv("META_GRAPH_API_VERSION")); v != "" {
		if !graphVersion.MatchString(v) {
			return fmt.Errorf("config: META_GRAPH_API_VERSION %q is not like v24.0", v)
		}
		cfg.Meta.GraphAPIVersion = v
	}
	for key, dst := range map[string]*string{"META_GRAPH_BASE_URL": &cfg.Meta.GraphBaseURL, "INSTAGRAM_GRAPH_BASE_URL": &cfg.Meta.InstagramBaseURL} {
		v := strings.TrimSpace(getenv(key))
		if v == "" {
			continue
		}
		if cfg.Env == Production {
			return errors.New("config: " + key + " is for tests and cannot be set with APP_ENV=production")
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return fmt.Errorf("config: %s %q is not an http(s) URL", key, v)
		}
		*dst = strings.TrimRight(v, "/")
	}
	return nil
}
