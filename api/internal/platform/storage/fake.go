package storage

import (
	"context"
	"net/url"
	"sync"
)

// FakeObject stores an uploaded blob in memory for tests.
type FakeObject struct {
	Body        []byte
	ContentType string
}

// Fake is a concurrency-safe in-memory Storage implementation for tests.
type Fake struct {
	mu      sync.Mutex
	objects map[string]FakeObject
}

func NewFake() *Fake {
	return &Fake{objects: make(map[string]FakeObject)}
}

func (f *Fake) Upload(_ context.Context, key string, body []byte, contentType string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := make([]byte, len(body))
	copy(copied, body)
	f.objects[key] = FakeObject{Body: copied, ContentType: contentType}
	return nil
}

func (f *Fake) CreateSignedURL(_ context.Context, key string, opts SignedURLOptions) (string, error) {
	u, _ := url.Parse("https://storage.test/signed/" + key)
	if opts.DownloadName != "" {
		q := u.Query()
		q.Set("download", opts.DownloadName)
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func (f *Fake) Remove(_ context.Context, keys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range keys {
		delete(f.objects, k)
	}
	return nil
}

func (f *Fake) Has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objects[key]
	return ok
}

func (f *Fake) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects)
}
