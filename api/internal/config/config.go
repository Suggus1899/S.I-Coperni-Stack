package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DevDatabaseURL    = "postgres://postgres@127.0.0.1:5432/copernico?sslmode=disable"
	DevFrontendOrigin = "http://localhost:5173"

	DocumentMaxBytes = 10 * 1024 * 1024
	AvatarMaxBytes   = 2 * 1024 * 1024
	MaterialMaxBytes = 50 * 1024 * 1024
)

var (
	durationRe = regexp.MustCompile(`^(\d+)([smhd])$`)
	uriCredsRe = regexp.MustCompile(`//[^@/]+@`)
)

// Config holds validated API runtime configuration.
type Config struct {
	NodeEnv            string
	IsProduction       bool
	Port               int
	DatabaseURL        string
	JWTSecret          string
	JWTExpiresIn       string
	SessionMaxAge      time.Duration
	FrontendOrigins    []string
	TrustProxy         int
	SupabaseURL        string
	SupabaseServiceKey string
	SupabaseBucket     string
}

// ConfigError groups all configuration errors found during startup.
type ConfigError struct {
	Problems []string
}

func (e *ConfigError) Error() string {
	return "Configuración inválida:\n  - " + strings.Join(e.Problems, "\n  - ")
}

// LoadDotEnv loads missing keys from a .env file without overriding existing env vars.
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" || os.Getenv(key) != "" {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		_ = os.Setenv(key, val)
	}
	return sc.Err()
}

// ParseDuration converts values such as "30m", "12h" or "7d" to time.Duration.
func ParseDuration(value string) (time.Duration, bool) {
	m := durationRe.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	switch m[2] {
	case "s":
		return time.Duration(n) * time.Second, true
	case "m":
		return time.Duration(n) * time.Minute, true
	case "h":
		return time.Duration(n) * time.Hour, true
	case "d":
		return time.Duration(n) * 24 * time.Hour, true
	default:
		return 0, false
	}
}

// RedactURI masks credentials before logging a database URI.
func RedactURI(uri string) string {
	return uriCredsRe.ReplaceAllString(uri, "//***:***@")
}

// Build validates and returns Config from an env lookup function.
func Build(getenv func(string) string) (Config, []string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var problems []string
	var warnings []string

	nodeEnv := getenv("NODE_ENV")
	if nodeEnv == "" {
		nodeEnv = "development"
	}
	isProduction := nodeEnv == "production"

	portStr := getenv("PORT")
	if portStr == "" {
		portStr = "4002"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, "PORT debe ser un número de puerto válido")
	}

	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		if isProduction {
			problems = append(problems, "DATABASE_URL es obligatorio en producción")
		}
		databaseURL = DevDatabaseURL
	}

	jwtSecret := getenv("JWT_SECRET")
	if jwtSecret == "" {
		if isProduction {
			problems = append(problems, "JWT_SECRET es obligatorio en producción")
		} else {
			buf := make([]byte, 48)
			if _, err := rand.Read(buf); err != nil {
				return Config{}, nil, fmt.Errorf("generate ephemeral jwt secret: %w", err)
			}
			jwtSecret = hex.EncodeToString(buf)
			warnings = append(warnings, "JWT_SECRET no definido: se usa un secreto aleatorio (las sesiones no sobreviven reinicios).")
		}
	} else if isProduction && len(jwtSecret) < 32 {
		problems = append(problems, "JWT_SECRET debe tener al menos 32 caracteres en producción")
	}

	jwtExpiresIn := getenv("JWT_EXPIRES_IN")
	if jwtExpiresIn == "" {
		jwtExpiresIn = "12h"
	}
	sessionMaxAge, ok := ParseDuration(jwtExpiresIn)
	if !ok {
		problems = append(problems, "JWT_EXPIRES_IN debe tener formato como 30m, 12h o 7d")
	}

	rawOrigins := getenv("FRONTEND_URL")
	if rawOrigins == "" && !isProduction {
		rawOrigins = DevFrontendOrigin
	}
	var origins []string
	for _, part := range strings.Split(rawOrigins, ",") {
		o := strings.TrimSpace(part)
		if o == "" {
			continue
		}
		parsed, err := url.Parse(o)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			problems = append(problems, "FRONTEND_URL contiene un valor inválido: "+o)
			continue
		}
		origins = append(origins, parsed.Scheme+"://"+parsed.Host)
	}
	if isProduction && len(origins) == 0 {
		problems = append(problems, "FRONTEND_URL es obligatorio en producción (lista separada por comas)")
	}

	trustProxy := 0
	if tp := strings.TrimSpace(getenv("TRUST_PROXY")); tp != "" {
		n, err := strconv.Atoi(tp)
		if err != nil || n < 0 {
			problems = append(problems, "TRUST_PROXY debe ser un entero mayor o igual a 0 (número de proxies confiables)")
		} else {
			trustProxy = n
		}
	}

	supabaseURL := strings.TrimRight(strings.TrimSpace(getenv("SUPABASE_URL")), "/")
	supabaseKey := strings.TrimSpace(getenv("SUPABASE_SERVICE_ROLE_KEY"))
	storageConfigured := supabaseURL != "" && supabaseKey != ""
	if (supabaseURL != "") != (supabaseKey != "") {
		problems = append(problems, "SUPABASE_URL y SUPABASE_SERVICE_ROLE_KEY deben configurarse juntas")
	}
	if isProduction && !storageConfigured {
		problems = append(problems, "SUPABASE_URL y SUPABASE_SERVICE_ROLE_KEY son obligatorios en producción (almacenamiento privado)")
	}
	if !storageConfigured && !isProduction {
		warnings = append(warnings, "Almacenamiento no configurado: avatares, documentos y materiales responderán 503")
	}

	bucket := strings.TrimSpace(getenv("SUPABASE_STORAGE_BUCKET"))
	if bucket == "" {
		bucket = "copernico-private"
	}

	if len(problems) > 0 {
		return Config{}, nil, &ConfigError{Problems: problems}
	}

	return Config{
		NodeEnv:            nodeEnv,
		IsProduction:       isProduction,
		Port:               port,
		DatabaseURL:        databaseURL,
		JWTSecret:          jwtSecret,
		JWTExpiresIn:       jwtExpiresIn,
		SessionMaxAge:      sessionMaxAge,
		FrontendOrigins:    origins,
		TrustProxy:         trustProxy,
		SupabaseURL:        supabaseURL,
		SupabaseServiceKey: supabaseKey,
		SupabaseBucket:     bucket,
	}, warnings, nil
}
