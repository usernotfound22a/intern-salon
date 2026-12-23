package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFromMissingRequired(t *testing.T) {
	keys := []string{
		"SEVE_HTTP_ADDR",
		"SEVE_DATABASE_URL",
		"SEVE_CORS_ORIGINS",
		"SEVE_SMTP_HOST",
		"SEVE_SMTP_PORT",
		"SEVE_SMTP_USERNAME",
		"SEVE_SMTP_PASSWORD",
		"SEVE_SMTP_FROM",
	}
	full := map[string]string{
		"SEVE_HTTP_ADDR":     ":8080",
		"SEVE_DATABASE_URL":  "postgres://localhost/seve",
		"SEVE_CORS_ORIGINS":  "http://localhost:3000",
		"SEVE_SMTP_HOST":     "localhost",
		"SEVE_SMTP_PORT":     "1025",
		"SEVE_SMTP_USERNAME": "seve",
		"SEVE_SMTP_PASSWORD": "seve",
		"SEVE_SMTP_FROM":     "bookings@example.com",
	}
	for _, missing := range keys {
		t.Run(missing, func(t *testing.T) {
			env := copyMap(full)
			delete(env, missing)
			_, err := LoadFrom(func(k string) string { return env[k] })
			if err == nil {
				t.Fatal("expected error before traffic starts")
			}
		})
	}
}

func TestLoadFromDefaults(t *testing.T) {
	env := map[string]string{
		"SEVE_HTTP_ADDR":     ":8080",
		"SEVE_DATABASE_URL":  "postgres://localhost/seve",
		"SEVE_CORS_ORIGINS":  "http://localhost:3000",
		"SEVE_SMTP_HOST":     "localhost",
		"SEVE_SMTP_PORT":     "1025",
		"SEVE_SMTP_USERNAME": "seve",
		"SEVE_SMTP_PASSWORD": "seve",
		"SEVE_SMTP_FROM":     "bookings@example.com",
	}
	cfg, err := LoadFrom(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SessionLifetime != DefaultSessionLifetime {
		t.Fatalf("session lifetime %s", cfg.SessionLifetime)
	}
	if cfg.ResetLifetime != DefaultResetLifetime {
		t.Fatalf("reset lifetime %s", cfg.ResetLifetime)
	}
	if DefaultSessionLifetime.Hours() != 336 {
		t.Fatalf("session default hours %v", DefaultSessionLifetime.Hours())
	}
	if DefaultResetLifetime != time.Hour {
		t.Fatal("reset default is not 1 hour")
	}
}

func TestReadEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "" +
		"# local\n" +
		"\n" +
		"SEVE_HTTP_ADDR=:8080\n" +
		"SEVE_DATABASE_URL='postgres://seve:seve@localhost:5432/seve?sslmode=disable'\n" +
		"SEVE_CORS_ORIGINS=\"http://localhost:3000\"\n" +
		"NOT_A_PAIR\n" +
		"  SEVE_SMTP_HOST = localhost  \n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readEnvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got["SEVE_HTTP_ADDR"] != ":8080" {
		t.Fatalf("addr %q", got["SEVE_HTTP_ADDR"])
	}
	if got["SEVE_DATABASE_URL"] != "postgres://seve:seve@localhost:5432/seve?sslmode=disable" {
		t.Fatalf("database url %q", got["SEVE_DATABASE_URL"])
	}
	if got["SEVE_CORS_ORIGINS"] != "http://localhost:3000" {
		t.Fatalf("cors %q", got["SEVE_CORS_ORIGINS"])
	}
	if got["SEVE_SMTP_HOST"] != "localhost" {
		t.Fatalf("smtp host %q", got["SEVE_SMTP_HOST"])
	}
	if _, ok := got["NOT_A_PAIR"]; ok {
		t.Fatal("line without '=' was stored")
	}
}

func TestReadEnvFileMissing(t *testing.T) {
	_, err := readEnvFile(filepath.Join(t.TempDir(), "missing"))
	if !os.IsNotExist(err) {
		t.Fatalf("missing file error: %v", err)
	}
}

func TestEnvLookupPrefersProcessEnvironment(t *testing.T) {
	lookup := envLookup(func(k string) string {
		if k == "SEVE_HTTP_ADDR" {
			return ":9090"
		}
		return ""
	}, map[string]string{"SEVE_HTTP_ADDR": ":8080"})
	if lookup("SEVE_HTTP_ADDR") != ":9090" {
		t.Fatalf("process value %q", lookup("SEVE_HTTP_ADDR"))
	}
}

func TestEnvLookupUsesFileWhenUnset(t *testing.T) {
	lookup := envLookup(func(string) string { return "  " }, map[string]string{
		"SEVE_HTTP_ADDR": ":8080",
	})
	if lookup("SEVE_HTTP_ADDR") != ":8080" {
		t.Fatalf("file value %q", lookup("SEVE_HTTP_ADDR"))
	}
}

func copyMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
