package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func mapEnv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestParseDuration(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"30m", 30 * time.Minute, true},
		{"12h", 12 * time.Hour, true},
		{"7d", 7 * 24 * time.Hour, true},
		{"15s", 15 * time.Second, true},
		{"0h", 0, false},
		{"12w", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseDuration(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseDuration(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestRedactURI(t *testing.T) {
	got := RedactURI("postgres://admin:supersecret@db.example.net:5432/copernico?sslmode=require")
	if strings.Contains(got, "supersecret") || !strings.Contains(got, "//***:***@db.example.net:5432") {
		t.Fatalf("unexpected redacted uri: %s", got)
	}
}

func TestBuildDevelopmentDefaults(t *testing.T) {
	cfg, warnings, err := Build(mapEnv(map[string]string{}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != 4002 || cfg.DatabaseURL != DevDatabaseURL || len(cfg.JWTSecret) == 0 || cfg.SessionMaxAge != 12*time.Hour {
		t.Fatalf("unexpected dev config: %+v", cfg)
	}
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings in dev, got %d: %v", len(warnings), warnings)
	}
}

func TestBuildProductionValidation(t *testing.T) {
	_, _, err := Build(mapEnv(map[string]string{"NODE_ENV": "production", "JWT_SECRET": "short"}))
	var cfgErr *ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("expected ConfigError, got %v", err)
	}
	if len(cfgErr.Problems) < 4 {
		t.Fatalf("expected multiple problems, got %v", cfgErr.Problems)
	}

	cfg, warnings, err := Build(mapEnv(map[string]string{
		"NODE_ENV":                  "production",
		"PORT":                      "8080",
		"DATABASE_URL":              "postgres://u:p@db.example.net:5432/copernico?sslmode=require",
		"JWT_SECRET":                strings.Repeat("a", 32),
		"FRONTEND_URL":              "https://copernico.vercel.app/, https://alt.example.com",
		"TRUST_PROXY":               "2",
		"SUPABASE_URL":              "https://proj.supabase.co/",
		"SUPABASE_SERVICE_ROLE_KEY": "secret-key",
	}))
	if err != nil {
		t.Fatalf("unexpected valid prod error: %v", err)
	}
	if len(warnings) != 0 || cfg.TrustProxy != 2 || len(cfg.FrontendOrigins) != 2 || cfg.SupabaseURL != "https://proj.supabase.co" {
		t.Fatalf("unexpected prod config: %+v warnings=%v", cfg, warnings)
	}
}
