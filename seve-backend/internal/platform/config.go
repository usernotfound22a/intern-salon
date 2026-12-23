package platform

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	// DefaultSessionLifetime is 14 days.
	DefaultSessionLifetime = 336 * time.Hour
	// DefaultResetLifetime is one hour.
	DefaultResetLifetime = time.Hour
)

// Config is the process configuration loaded once at startup.
type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	CORSOrigins     []string
	SMTPHost        string
	SMTPPort        string
	SMTPUsername    string
	SMTPPassword    string
	SMTPFrom        string
	SessionLifetime time.Duration
	ResetLifetime   time.Duration
}

// Load reads configuration from the process environment, then from a .env
// file in the working directory. A value already set in the process is kept.
func Load() (Config, error) {
	file, err := readEnvFile(".env")
	if err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("config: read .env: %w", err)
	}
	return LoadFrom(envLookup(os.Getenv, file))
}

// envLookup returns the process value when it is non-empty, otherwise the file value.
func envLookup(getenv func(string) string, file map[string]string) func(string) string {
	return func(key string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return file[key]
	}
}

// readEnvFile parses KEY=VALUE lines. Blank lines and # comments are ignored.
func readEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			q := val[0]
			if (q == '"' || q == '\'') && val[len(val)-1] == q {
				val = val[1 : len(val)-1]
			}
		}
		if key != "" {
			out[key] = val
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// LoadFrom reads configuration with the supplied lookup.
func LoadFrom(getenv func(string) string) (Config, error) {
	required := []string{
		"SEVE_HTTP_ADDR",
		"SEVE_DATABASE_URL",
		"SEVE_CORS_ORIGINS",
		"SEVE_SMTP_HOST",
		"SEVE_SMTP_PORT",
		"SEVE_SMTP_USERNAME",
		"SEVE_SMTP_PASSWORD",
		"SEVE_SMTP_FROM",
	}
	vals := make(map[string]string, len(required))
	for _, key := range required {
		vals[key] = strings.TrimSpace(getenv(key))
		if vals[key] == "" {
			return Config{}, fmt.Errorf("config: missing %s", key)
		}
	}
	var origins []string
	for _, part := range strings.Split(vals["SEVE_CORS_ORIGINS"], ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			origins = append(origins, part)
		}
	}
	if len(origins) == 0 {
		return Config{}, fmt.Errorf("config: missing SEVE_CORS_ORIGINS")
	}
	return Config{
		HTTPAddr:        vals["SEVE_HTTP_ADDR"],
		DatabaseURL:     vals["SEVE_DATABASE_URL"],
		CORSOrigins:     origins,
		SMTPHost:        vals["SEVE_SMTP_HOST"],
		SMTPPort:        vals["SEVE_SMTP_PORT"],
		SMTPUsername:    vals["SEVE_SMTP_USERNAME"],
		SMTPPassword:    vals["SEVE_SMTP_PASSWORD"],
		SMTPFrom:        vals["SEVE_SMTP_FROM"],
		SessionLifetime: DefaultSessionLifetime,
		ResetLifetime:   DefaultResetLifetime,
	}, nil
}
