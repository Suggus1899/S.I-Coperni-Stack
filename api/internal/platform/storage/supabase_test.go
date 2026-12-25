package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupabaseUploadSignRemove(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		if r.Header.Get("apikey") != "svc" || r.Header.Get("Authorization") != "Bearer svc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/storage/v1/object/sign/"):
			_, _ = io.WriteString(w, `{"signedURL":"/object/sign/copernico-private/docs/a.pdf?token=abc"}`)
		case r.Method == http.MethodPost && r.Header.Get("x-upsert") == "false":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client := NewSupabase(srv.URL, "svc", "copernico-private", srv.Client())
	if err := client.Upload(context.Background(), "docs/a.pdf", []byte("%PDF-1.4"), "application/pdf"); err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	signed, err := client.CreateSignedURL(context.Background(), "docs/a.pdf", SignedURLOptions{DownloadName: "guia.pdf"})
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	if !strings.Contains(signed, "download=guia.pdf") || !strings.Contains(signed, "token=abc") {
		t.Fatalf("unexpected signed url: %s", signed)
	}
	if err := client.Remove(context.Background(), []string{"docs/a.pdf"}); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if len(seen) != 3 {
		t.Fatalf("expected 3 calls, got %v", seen)
	}
}

func TestSupabaseRemoteError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewSupabase(srv.URL, "svc", "bucket", srv.Client())
	err := client.Upload(context.Background(), "k", []byte("x"), "text/plain")
	var remoteErr *RemoteError
	if !errors.As(err, &remoteErr) || remoteErr.Status != 500 || remoteErr.Action != "upload" {
		t.Fatalf("expected RemoteError(upload, 500), got %v", err)
	}
}
