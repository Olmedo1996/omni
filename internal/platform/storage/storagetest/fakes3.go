// Package storagetest is an in-memory S3 server for tests (path-style requests, any
// credentials): enough of PutObject, GetObject (with Range), DeleteObject and HeadBucket
// for internal/platform/storage.
package storagetest

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// S3 is the fake server. Mount it with httptest.NewServer.
type S3 struct {
	bucket string
	mu     sync.Mutex
	objs   map[string]object
}

type object struct {
	body        []byte
	contentType string
}

// New returns a server with one bucket.
func New(bucket string) *S3 { return &S3{bucket: bucket, objs: map[string]object{}} }

// Keys are the keys stored now.
func (s *S3) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.objs))
	for k := range s.objs {
		out = append(out, k)
	}
	return out
}

// Put stores body under key, as a PutObject would.
func (s *S3) Put(key, contentType string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objs[key] = object{body: body, contentType: contentType}
}

// Object returns the bytes stored under key.
func (s *S3) Object(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objs[key]
	return o.body, ok
}

func (s *S3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	if bucket != s.bucket {
		http.Error(w, "<Error><Code>NoSuchBucket</Code></Error>", http.StatusNotFound)
		return
	}
	if key == "" {
		w.WriteHeader(http.StatusOK) // HeadBucket
		return
	}
	switch r.Method {
	case http.MethodPut:
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 200<<20))
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.objs[key] = object{body: body, contentType: r.Header.Get("Content-Type")}
		s.mu.Unlock()
		w.Header().Set("ETag", `"fake"`)
		w.WriteHeader(http.StatusOK)
	case http.MethodGet, http.MethodHead:
		s.mu.Lock()
		o, ok := s.objs[key]
		s.mu.Unlock()
		if !ok {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
			return
		}
		body, status := o.body, http.StatusOK
		if from, to, ok := byteRange(r.Header.Get("Range"), len(body)); ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(body)))
			body, status = body[from:to+1], http.StatusPartialContent
		}
		w.Header().Set("Content-Type", o.contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(status)
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	case http.MethodDelete:
		s.mu.Lock()
		delete(s.objs, key)
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "unsupported", http.StatusMethodNotAllowed)
	}
}

// byteRange reads "bytes=a-b" (b optional) within size.
func byteRange(h string, size int) (from, to int, ok bool) {
	spec, found := strings.CutPrefix(h, "bytes=")
	if !found || size == 0 {
		return 0, 0, false
	}
	a, b, _ := strings.Cut(spec, "-")
	from, err := strconv.Atoi(a)
	if err != nil || from >= size {
		return 0, 0, false
	}
	to = size - 1
	if b != "" {
		if n, err := strconv.Atoi(b); err == nil && n < to {
			to = n
		}
	}
	return from, to, from <= to
}
