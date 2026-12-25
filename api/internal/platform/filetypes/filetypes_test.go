package filetypes

import (
	"errors"
	"strings"
	"testing"
)

func TestIdentifyValidAndSpoofed(t *testing.T) {
	if kind, err := Identify("photo.JPEG", []byte{0xff, 0xd8, 0xff, 0xe0}, ImageExtensions); err != nil || kind.Ext != "jpg" || kind.Mime != "image/jpeg" {
		t.Fatalf("expected valid jpg, got (%+v, %v)", kind, err)
	}
	if kind, err := Identify("doc.pdf", []byte("%PDF-1.7\n"), DocumentExtensions); err != nil || kind.Mime != "application/pdf" {
		t.Fatalf("expected valid pdf, got (%+v, %v)", kind, err)
	}
	if kind, err := Identify("notes.txt", []byte("hola mundo"), DocumentExtensions); err != nil || kind.Mime != "text/plain; charset=utf-8" {
		t.Fatalf("expected valid txt, got (%+v, %v)", kind, err)
	}
	if _, err := Identify("evil.exe", []byte("MZ"), DocumentExtensions); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}
	if _, err := Identify("fake.pdf", []byte("not a pdf"), DocumentExtensions); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("expected ErrSignatureMismatch, got %v", err)
	}
	if _, err := Identify("binary.txt", []byte{'a', 0, 'b'}, DocumentExtensions); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("expected ErrSignatureMismatch for null bytes, got %v", err)
	}
}

func TestBuildObjectKeyAndDisplayName(t *testing.T) {
	key := BuildObjectKey("documents", "pdf", "user123")
	if !strings.HasPrefix(key, "documents/user123/") || !strings.HasSuffix(key, ".pdf") {
		t.Fatalf("unexpected key: %s", key)
	}
	if got := ToDisplayName(`..\..\secret\"a\b.pdf`, "pdf"); got != "_a_b.pdf" && !strings.HasSuffix(got, "b.pdf") {
		t.Fatalf("unexpected display name: %q", got)
	}
	if got := ToDisplayName("", "txt"); got != "archivo.txt" {
		t.Fatalf("expected fallback filename, got %q", got)
	}
}
