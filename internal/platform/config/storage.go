package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// DefaultAttachmentsMaxMB is the size limit of one attachment (spec 0029 §5.1).
const DefaultAttachmentsMaxMB = 25

// maxAttachmentsMaxMB bounds ATTACHMENTS_MAX_MB: no channel takes more than 100 MB.
const maxAttachmentsMaxMB = 100

// DefaultMapTilesURL is the public OpenStreetMap tile server (spec 0029 §5.13).
const DefaultMapTilesURL = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"

// Storage configures the attachment files (spec 0029, ADR-0032).
type Storage struct {
	// Endpoint of the S3 API (S3_ENDPOINT); empty means AWS for Region.
	Endpoint string
	// PublicEndpoint (S3_PUBLIC_ENDPOINT): when set, downloads redirect to presigned URLs
	// on it. Empty: every file goes through the API.
	PublicEndpoint string
	Region         string
	AccessKey      string
	SecretKey      string
	Bucket         string
	ForcePathStyle bool
	// MaxBytes is the size limit of one attachment (ATTACHMENTS_MAX_MB).
	MaxBytes int64
	// MapTilesURL is the tile template the dashboard draws locations with (MAP_TILES_URL);
	// "" when maps are off (MAP_TILES_URL=off).
	MapTilesURL string
}

// Configured reports whether there is a bucket to store attachments in. Without one
// attachments are off: uploads answer 503 and incoming files end as unavailable.
func (s Storage) Configured() bool { return s.Bucket != "" }

func loadStorage(cfg *Config, getenv func(string) string) error {
	s := Storage{
		Endpoint:       strings.TrimSpace(getenv("S3_ENDPOINT")),
		PublicEndpoint: strings.TrimSpace(getenv("S3_PUBLIC_ENDPOINT")),
		Region:         strings.TrimSpace(getenv("S3_REGION")),
		AccessKey:      getenv("S3_ACCESS_KEY"),
		SecretKey:      getenv("S3_SECRET_KEY"),
		Bucket:         strings.TrimSpace(getenv("S3_BUCKET")),
		MaxBytes:       DefaultAttachmentsMaxMB << 20,
		MapTilesURL:    DefaultMapTilesURL,
	}
	if cfg.Env != Production {
		// The development S3 of docker-compose.yml.
		if s.Endpoint == "" {
			s.Endpoint = "http://localhost:9000"
		}
		if s.AccessKey == "" && s.SecretKey == "" {
			s.AccessKey, s.SecretKey = "omni", "omni-dev-secret"
		}
		if s.Bucket == "" {
			s.Bucket = "omni-attachments"
		}
	}
	s.ForcePathStyle = s.Endpoint != "" // S3 servers other than AWS want the bucket in the path
	if v := strings.TrimSpace(getenv("S3_FORCE_PATH_STYLE")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: S3_FORCE_PATH_STYLE %q is not true or false", v)
		}
		s.ForcePathStyle = b
	}
	for name, v := range map[string]string{"S3_ENDPOINT": s.Endpoint, "S3_PUBLIC_ENDPOINT": s.PublicEndpoint} {
		if v == "" {
			continue
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
			return fmt.Errorf("config: %s %q must be an absolute http(s) URL", name, v)
		}
		if name == "S3_PUBLIC_ENDPOINT" && cfg.Env == Production && u.Scheme != "https" {
			return fmt.Errorf("config: S3_PUBLIC_ENDPOINT %q must use https with APP_ENV=production", v)
		}
	}
	if s.Bucket != "" && (s.AccessKey == "" || s.SecretKey == "") {
		return fmt.Errorf("config: S3_ACCESS_KEY and S3_SECRET_KEY are required with S3_BUCKET")
	}
	if v := strings.TrimSpace(getenv("ATTACHMENTS_MAX_MB")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxAttachmentsMaxMB {
			return fmt.Errorf("config: ATTACHMENTS_MAX_MB %q must be between 1 and %d", v, maxAttachmentsMaxMB)
		}
		s.MaxBytes = int64(n) << 20
	}
	switch v := strings.TrimSpace(getenv("MAP_TILES_URL")); {
	case v == "":
	case strings.EqualFold(v, "off"):
		s.MapTilesURL = ""
	default:
		u, err := url.Parse(strings.NewReplacer("{z}", "0", "{x}", "0", "{y}", "0").Replace(v))
		httpOK := u != nil && u.Scheme == "http" && cfg.Env != Production
		if err != nil || (u.Scheme != "https" && !httpOK) || u.Host == "" || u.User != nil ||
			!strings.Contains(v, "{z}") || !strings.Contains(v, "{x}") || !strings.Contains(v, "{y}") {
			return fmt.Errorf("config: MAP_TILES_URL must be an https URL with {z}, {x} and {y}, or off")
		}
		s.MapTilesURL = v
	}
	cfg.Storage = s
	return nil
}
