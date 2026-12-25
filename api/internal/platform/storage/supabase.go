package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const requestTimeout = 15 * time.Second

// RemoteError represents an HTTP or transport failure talking to Supabase Storage.
type RemoteError struct {
	Action string
	Status int
	Cause  error
}

func (e *RemoteError) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("storage %s failed with status %d", e.Action, e.Status)
	}
	return fmt.Sprintf("storage %s failed: %v", e.Action, e.Cause)
}

func (e *RemoteError) Unwrap() error { return e.Cause }

// Supabase implements Storage via the Supabase Storage REST API using a backend service key.
type Supabase struct {
	apiBase    string
	serviceKey string
	bucket     string
	client     *http.Client
}

// NewSupabase constructs a Supabase Storage client.
func NewSupabase(baseURL, serviceKey, bucket string, client *http.Client) *Supabase {
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	return &Supabase{
		apiBase:    strings.TrimRight(baseURL, "/") + "/storage/v1",
		serviceKey: serviceKey,
		bucket:     bucket,
		client:     client,
	}
}

func encodeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (s *Supabase) send(ctx context.Context, action, method, path string, body []byte, headers map[string]string) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	var reader *bytes.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.apiBase+path, reader)
	if err != nil {
		return nil, &RemoteError{Action: action, Cause: err}
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, &RemoteError{Action: action, Cause: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, &RemoteError{Action: action, Status: resp.StatusCode}
	}
	return resp, nil
}

func (s *Supabase) Upload(ctx context.Context, key string, body []byte, contentType string) error {
	resp, err := s.send(ctx, "upload", http.MethodPost, "/object/"+s.bucket+"/"+encodeObjectKey(key), body, map[string]string{
		"Content-Type": contentType,
		"x-upsert":     "false",
	})
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (s *Supabase) CreateSignedURL(ctx context.Context, key string, opts SignedURLOptions) (string, error) {
	ttl := opts.ExpiresIn
	if ttl <= 0 {
		ttl = DefaultSignedURLTTL
	}
	payload, err := json.Marshal(map[string]int{"expiresIn": int(ttl.Seconds())})
	if err != nil {
		return "", fmt.Errorf("marshal sign request: %w", err)
	}
	resp, err := s.send(ctx, "sign", http.MethodPost, "/object/sign/"+s.bucket+"/"+encodeObjectKey(key), payload, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var parsed struct {
		SignedURL string `json:"signedURL"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", &RemoteError{Action: "sign", Cause: err}
	}
	u, err := url.Parse(s.apiBase + parsed.SignedURL)
	if err != nil {
		return "", &RemoteError{Action: "sign", Cause: err}
	}
	if opts.DownloadName != "" {
		q := u.Query()
		q.Set("download", opts.DownloadName)
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func (s *Supabase) Remove(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	payload, err := json.Marshal(map[string][]string{"prefixes": keys})
	if err != nil {
		return fmt.Errorf("marshal remove request: %w", err)
	}
	resp, err := s.send(ctx, "remove", http.MethodDelete, "/object/"+s.bucket, payload, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
