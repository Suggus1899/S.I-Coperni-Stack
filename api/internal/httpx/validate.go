package httpx

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	PasswordMinLength     = 8
	PasswordMaxBytes      = 72
	PasswordPolicyMessage = "La contraseña debe tener entre 8 y 72 caracteres e incluir una minúscula, una mayúscula y un número."
)

var (
	youTubeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	objectIDRe  = regexp.MustCompile(`^[0-9a-f]{24}$`)
)

// NewID generates a lowercase 24-hex identifier compatible with existing API and client regexes.
func NewID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// ParseObjectID validates a 24-char hex identifier.
func ParseObjectID(raw, label string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if !objectIDRe.MatchString(id) {
		return "", NewError(http.StatusBadRequest, "INVALID_ID", label+" inválido")
	}
	return id, nil
}

// ParsePagination parses bounded page and limit query params.
func ParsePagination(r *http.Request, defaultLimit, maxLimit int) (int, int) {
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p >= 1 {
		page = p
	}
	limit := defaultLimit
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l >= 1 {
		limit = min(maxLimit, l)
	}
	return page, limit
}

// NormalizeEmail trims and lowercases an email address.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidEmail validates length and RFC syntax via net/mail without display names.
func ValidEmail(raw string) bool {
	email := NormalizeEmail(raw)
	if email == "" || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	_, domain, ok := strings.Cut(email, "@")
	return ok && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

// IsStrongPassword enforces 8+ chars, <=72 UTF-8 bytes (bcrypt limit), lower/upper/digit.
func IsStrongPassword(password string) bool {
	if len([]rune(password)) < PasswordMinLength || len(password) > PasswordMaxBytes {
		return false
	}
	var hasLower, hasUpper, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r) && r <= 127:
			hasLower = true
		case unicode.IsUpper(r) && r <= 127:
			hasUpper = true
		case unicode.IsDigit(r) && r <= 127:
			hasDigit = true
		}
	}
	return hasLower && hasUpper && hasDigit
}

// IsValidHTTPURL validates an absolute http or https URL.
func IsValidHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https"
}

// ParseYouTubeID extracts an 11-char video ID from a bare ID or YouTube URL.
func ParseYouTubeID(input string) (string, bool) {
	value := strings.TrimSpace(input)
	if value == "" {
		return "", false
	}
	if youTubeIDRe.MatchString(value) {
		return value, true
	}
	raw := value
	if !strings.HasPrefix(strings.ToLower(raw), "http://") && !strings.HasPrefix(strings.ToLower(raw), "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	segments := nonEmptySegments(u.Path)
	var candidate string
	switch host {
	case "youtu.be":
		if len(segments) > 0 {
			candidate = segments[0]
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		if len(segments) > 0 && segments[0] == "watch" {
			candidate = u.Query().Get("v")
		} else if len(segments) > 1 && (segments[0] == "embed" || segments[0] == "shorts" || segments[0] == "live") {
			candidate = segments[1]
		}
	}
	if !youTubeIDRe.MatchString(candidate) {
		return "", false
	}
	return candidate, true
}

func nonEmptySegments(path string) []string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// YouTubeThumbnailURL returns the standard HQ thumbnail URL for a YouTube video ID.
func YouTubeThumbnailURL(youtubeID string) string {
	return "https://i.ytimg.com/vi/" + youtubeID + "/hqdefault.jpg"
}

// EscapeLike escapes SQL LIKE/ILIKE metacharacters for literal substring matching.
func EscapeLike(value string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(value)
}
