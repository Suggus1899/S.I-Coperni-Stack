package filetypes

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Kind describes a validated upload type derived from extension and content signature.
type Kind struct {
	Ext  string
	Mime string
}

var (
	ImageExtensions    = []string{"jpg", "png", "webp"}
	DocumentExtensions = []string{"pdf", "txt", "docx", "xlsx", "pptx", "jpg", "png", "webp"}

	extensionAliases = map[string]string{"jpeg": "jpg"}

	fileKinds = map[string]struct {
		mime    string
		matches func([]byte) bool
	}{
		"jpg":  {mime: "image/jpeg", matches: func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) }},
		"png":  {mime: "image/png", matches: func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) }},
		"webp": {mime: "image/webp", matches: func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" }},
		"pdf":  {mime: "application/pdf", matches: func(b []byte) bool { return bytes.HasPrefix(b, []byte("%PDF-")) }},
		"txt": {mime: "text/plain; charset=utf-8", matches: func(b []byte) bool {
			limit := min(len(b), 8192)
			return !bytes.ContainsRune(b[:limit], 0)
		}},
		"docx": {mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", matches: isZip},
		"xlsx": {mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", matches: isZip},
		"pptx": {mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation", matches: isZip},
	}
)

func isZip(b []byte) bool { return bytes.HasPrefix(b, []byte{0x50, 0x4b, 0x03, 0x04}) }

// ErrUnsupportedType and ErrSignatureMismatch are sentinel errors mapped to 415.
var (
	ErrUnsupportedType   = fmt.Errorf("Tipo de archivo no permitido")
	ErrSignatureMismatch = fmt.Errorf("El contenido del archivo no coincide con su extensión")
)

// Identify validates extension and magic bytes (never trusting client Content-Type).
func Identify(originalName string, content []byte, allowed []string) (Kind, error) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(originalName)), ".")
	if alias, ok := extensionAliases[ext]; ok {
		ext = alias
	}
	if !slices.Contains(allowed, ext) {
		return Kind{}, ErrUnsupportedType
	}
	spec := fileKinds[ext]
	if !spec.matches(content) {
		return Kind{}, ErrSignatureMismatch
	}
	return Kind{Ext: ext, Mime: spec.mime}, nil
}

// BuildObjectKey generates a server-owned UUID object key without user filenames.
func BuildObjectKey(folder, ext, ownerID string) string {
	id := randomUUIDv4()
	if ownerID != "" {
		return folder + "/" + ownerID + "/" + id + "." + ext
	}
	return folder + "/" + id + "." + ext
}

// ToDisplayName strips paths and control characters for safe display and downloads.
func ToDisplayName(originalName, ext string) string {
	// Normalize Windows separators so filepath.Base works consistently across OSes.
	normalized := strings.ReplaceAll(originalName, `\`, "/")
	base := normalized
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	var b strings.Builder
	b.Grow(len(base))
	for _, r := range base {
		if r <= 0x1f || r == 0x7f || r == '"' || r == '\\' || r == '/' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if runes := []rune(cleaned); len(runes) > 120 {
		cleaned = string(runes[:120])
	}
	if cleaned == "" {
		return "archivo." + ext
	}
	return cleaned
}

func randomUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])
	return string(out[:])
}
