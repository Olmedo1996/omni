// Package storage keeps attachment files in an S3 compatible bucket (ADR-0032). It is the
// only package that imports the AWS SDK. Callers never put the network inside a database
// transaction: they spool a file first, then store it, then record it.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

// ErrNotFound means there is no object under the key.
var ErrNotFound = errors.New("storage: object not found")

// Config is the bucket and how to reach it.
type Config struct {
	// Endpoint of the S3 API (http://s3:9000 for RustFS); empty means AWS for Region.
	Endpoint string
	// PublicEndpoint, when set, is where browsers reach the same bucket: downloads
	// redirect to presigned URLs on it (spec 0029, P1). Empty: Omni serves every file.
	PublicEndpoint string
	Region         string
	AccessKey      string
	SecretKey      string
	Bucket         string
	// ForcePathStyle puts the bucket in the path (RustFS, MinIO, Ceph).
	ForcePathStyle bool
}

// Object is a stored file being read.
type Object struct {
	Body io.ReadCloser
	// Size of the whole object, and Length and Range of the part in Body (a Range request).
	Size         int64
	Length       int64
	ContentRange string
}

// Store is a bucket.
type Store struct {
	client  *s3.Client
	presign *s3.PresignClient // nil without a public endpoint
	bucket  string
}

// New builds the clients. It does not reach the network; Ping does.
func New(cfg Config) (*Store, error) {
	if cfg.Bucket == "" {
		return nil, errors.New("storage: bucket is required")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	build := func(endpoint string) *s3.Client {
		return s3.New(s3.Options{
			Region:       region,
			Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
			UsePathStyle: cfg.ForcePathStyle,
			BaseEndpoint: optional(endpoint),
			// RustFS and other S3 servers do not all accept the newer default checksums.
			RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
			ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		})
	}
	s := &Store{client: build(cfg.Endpoint), bucket: cfg.Bucket}
	if cfg.PublicEndpoint != "" {
		s.presign = s3.NewPresignClient(build(cfg.PublicEndpoint))
	}
	return s, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Ping checks that the bucket exists and the credentials reach it.
func (s *Store) Ping(ctx context.Context) error {
	if _, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket}); err != nil {
		return fmt.Errorf("storage: bucket %q: %w", s.bucket, err)
	}
	return nil
}

// Put stores size bytes of body under key. body should be seekable (a spooled file) so
// the SDK can sign and retry it.
func (s *Store) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, Body: body, ContentLength: &size, ContentType: &contentType,
	})
	if err != nil {
		return fmt.Errorf("storage: put: %w", err)
	}
	return nil
}

// Get reads the object under key; rng is an HTTP Range header value or "".
func (s *Store) Get(ctx context.Context, key, rng string) (Object, error) {
	in := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}
	if rng != "" {
		in.Range = &rng
	}
	out, err := s.client.GetObject(ctx, in)
	if err != nil {
		if missing(err) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("storage: get: %w", err)
	}
	o := Object{Body: out.Body, Length: aws.ToInt64(out.ContentLength), ContentRange: aws.ToString(out.ContentRange)}
	o.Size = o.Length
	if o.ContentRange != "" {
		if i := strings.LastIndexByte(o.ContentRange, '/'); i >= 0 {
			var total int64
			if _, err := fmt.Sscan(o.ContentRange[i+1:], &total); err == nil {
				o.Size = total
			}
		}
	}
	return o, nil
}

// Delete removes the object under key; a missing object is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil && !missing(err) {
		return fmt.Errorf("storage: delete: %w", err)
	}
	return nil
}

// CanPresign reports whether downloads may redirect to the public endpoint.
func (s *Store) CanPresign() bool { return s.presign != nil }

// PresignGet returns a URL on the public endpoint that reads key for ttl, with the
// headers the file must be served with (spec 0029 §5.9).
func (s *Store) PresignGet(ctx context.Context, key, contentType, disposition string, ttl time.Duration) (string, error) {
	if s.presign == nil {
		return "", errors.New("storage: no public endpoint")
	}
	in := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key, ResponseContentType: &contentType}
	if disposition != "" {
		in.ResponseContentDisposition = &disposition
	}
	req, err := s.presign.PresignGetObject(ctx, in, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage: presign: %w", err)
	}
	return req.URL, nil
}

func missing(err error) bool {
	var nk *types.NoSuchKey
	var nf *types.NotFound
	if errors.As(err, &nk) || errors.As(err, &nf) {
		return true
	}
	var api smithy.APIError
	return errors.As(err, &api) && (api.ErrorCode() == "NoSuchKey" || api.ErrorCode() == "NotFound")
}

// Disposition builds a Content-Disposition value for name, safe for any characters.
func Disposition(kind, name string) string {
	if name == "" {
		return kind
	}
	v := mime.FormatMediaType(kind, map[string]string{"filename": name})
	if v == "" { // a name FormatMediaType cannot encode: keep only the RFC 5987 form
		return kind + "; filename*=UTF-8''" + url.PathEscape(name)
	}
	return v
}

// StatusCode maps a storage error to the HTTP status the API answers with.
func StatusCode(err error) int {
	if errors.Is(err, ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusServiceUnavailable
}

// FromConfig maps the validated configuration (S3_* variables) to a store Config.
func FromConfig(c config.Storage) Config {
	return Config{
		Endpoint:       c.Endpoint,
		PublicEndpoint: c.PublicEndpoint,
		Region:         c.Region,
		AccessKey:      c.AccessKey,
		SecretKey:      c.SecretKey,
		Bucket:         c.Bucket,
		ForcePathStyle: c.ForcePathStyle,
	}
}
