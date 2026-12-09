package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v2"

	"github.com/subjut/kiusan/store"
)

// configFileName is the config file's name inside the data dir. The app
// creates it on first run (carrying the generated secret) and never
// rewrites it afterwards, so a server admin's hand edits survive restarts.
const configFileName = "kiusan.yaml"

// cfg is the loaded runtime configuration; main fills it once at startup.
var cfg Config

// Config is the runtime configuration, resolved by loadConfig. Every key
// follows env > config file > built-in default: the environment
// (KIUSAN_*) always wins, the config file (kiusan.yaml in the data dir)
// is next, and the built-in default fills whatever is still unset.
type Config struct {
	// Server.
	Port          int    // listen port (KIUSAN_PORT / port)
	BaseURL       string // public origin (KIUSAN_BASE_URL / base_url); empty falls back to the request's scheme+host
	SecureCookies bool   // derived: true while BaseURL is https
	DevMode       bool   // template reload + parse logging (KIUSAN_DEV / dev)
	Secret        string // CSRF signing secret (KIUSAN_SECRET / secret); auto-generated and persisted while no source sets it

	// Maintenance (KIUSAN_FINISHED_TTL / finished_ttl).
	FinishedTTL int // retention of finished polls in months; the janitor purges a row once it is this old, the page shows the resulting deletion date

	// Storage (KIUSAN_STORE / KIUSAN_DB_* / KIUSAN_DATA_DIR).
	Store      string // sqlite | mysql | mariadb | postgres
	DataDir    string // data dir (KIUSAN_DATA_DIR only); config file + sqlite file live here
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string // relational: database name; sqlite: the file name in DataDir
	DBSSLMode  string // postgres only

	// Email (KIUSAN_SMTP_* / smtp.*): the external SMTP relay. While the
	// host and the from address are unset, the whole mail feature (and
	// its form fields) is off.
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string // display address of the sender
	SMTPSSL      string // starttls (default) | implicit | insecure
}

// configFile mirrors the keys kiusan.yaml may carry. Every key is
// optional (omitempty keeps the file minimal); an absent key simply
// contributes no value. Dev is a pointer so an explicit env "off" can be
// told apart from "absent" and persisted as `dev: false`.
type configFile struct {
	Secret      string `yaml:"secret,omitempty"`
	Port        int    `yaml:"port,omitempty"`
	FinishedTTL int    `yaml:"finished_ttl,omitempty"`
	BaseURL     string `yaml:"base_url,omitempty"`
	Dev         *bool  `yaml:"dev,omitempty"`
	Store       string `yaml:"store,omitempty"`
	DB          struct {
		Host     string `yaml:"host,omitempty"`
		Port     string `yaml:"port,omitempty"`
		User     string `yaml:"user,omitempty"`
		Password string `yaml:"password,omitempty"`
		Name     string `yaml:"name,omitempty"`
		SSLMode  string `yaml:"sslmode,omitempty"`
	} `yaml:"db,omitempty"`
	SMTP struct {
		Host     string `yaml:"host,omitempty"`
		Port     int    `yaml:"port,omitempty"`
		User     string `yaml:"user,omitempty"`
		Password string `yaml:"password,omitempty"`
		From     string `yaml:"from,omitempty"`
		SSL      string `yaml:"ssl,omitempty"`
	} `yaml:"smtp,omitempty"`
}

// loadConfig resolves the runtime configuration in three layers: built-in
// defaults, then the config file (if present), then the environment (which
// wins). Every value the env provides is also merged over the file and the
// result written back, so the file mirrors the last effective values and a
// later start without the env vars keeps them (removing an env var does not
// undo the setting). While neither the env nor the file provides a secret,
// one is generated and persisted like the rest. Returns an error for an
// unparseable file or an out-of-range port.
func loadConfig() (Config, error) {
	var c Config
	// src tracks where every config key's value comes from — "env" or "file" —
	// for the startup dump; a key absent from it resolved to the built-in
	// default (the secret's "generated" is set where it is minted).
	src := map[string]string{}

	// The data dir is env-only: a file cannot carry its own location. The
	// dump line carries the resolved absolute path so a misconfigured start
	// is obvious in the journal.
	c.DataDir = envOr("KIUSAN_DATA_DIR", ".")
	dataDir := c.DataDir
	if abs, err := filepath.Abs(c.DataDir); err == nil {
		dataDir = abs
	}
	if os.Getenv("KIUSAN_DATA_DIR") != "" {
		src["data_dir"] = "env"
	}
	path := filepath.Join(c.DataDir, configFileName)

	// Layer 1: the config file, if present. It is loaded both into c (the
	// effective config) and kept as `file` so the env's values can be
	// merged over it and the result written back.
	var file configFile
	if b, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(b, &file); err != nil {
			return Config{}, fmt.Errorf("parsing %s: %v", path, err)
		}
		c.Secret = file.Secret
		c.Port = file.Port
		c.BaseURL = file.BaseURL
		if file.Dev != nil {
			c.DevMode = *file.Dev
		}
		c.FinishedTTL = file.FinishedTTL
		if c.FinishedTTL != 0 && (c.FinishedTTL < 1 || c.FinishedTTL > 120) {
			return Config{}, fmt.Errorf("finished_ttl in %s must be 1-120 months, got %d", path, c.FinishedTTL)
		}
		c.Store = file.Store
		c.DBHost = file.DB.Host
		c.DBPort = file.DB.Port
		c.DBUser = file.DB.User
		c.DBPassword = file.DB.Password
		c.DBName = file.DB.Name
		c.DBSSLMode = file.DB.SSLMode
		c.SMTPHost = file.SMTP.Host
		c.SMTPPort = file.SMTP.Port
		c.SMTPUser = file.SMTP.User
		c.SMTPPassword = file.SMTP.Password
		c.SMTPFrom = file.SMTP.From
		c.SMTPSSL = file.SMTP.SSL
		if c.SMTPPort != 0 && (c.SMTPPort < 1 || c.SMTPPort > 65535) {
			return Config{}, fmt.Errorf("smtp.port in %s must be 1-65535, got %d", path, c.SMTPPort)
		}
		if c.SMTPSSL != "" && !validSMTPSSL(c.SMTPSSL) {
			return Config{}, fmt.Errorf("smtp.ssl in %s must be starttls, implicit, or insecure, got %q", path, c.SMTPSSL)
		}
		// The file's provenance: a key counts as file-sourced while the file
		// carries a value for it (the zero value means "absent").
		mark := func(key string, present bool) {
			if present {
				src[key] = "file"
			}
		}
		mark("secret", file.Secret != "")
		mark("port", file.Port != 0)
		mark("base_url", file.BaseURL != "")
		mark("dev", file.Dev != nil)
		mark("finished_ttl", file.FinishedTTL != 0)
		mark("store", file.Store != "")
		mark("db.host", file.DB.Host != "")
		mark("db.port", file.DB.Port != "")
		mark("db.user", file.DB.User != "")
		mark("db.password", file.DB.Password != "")
		mark("db.name", file.DB.Name != "")
		mark("db.sslmode", file.DB.SSLMode != "")
		mark("smtp.host", file.SMTP.Host != "")
		mark("smtp.port", file.SMTP.Port != 0)
		mark("smtp.user", file.SMTP.User != "")
		mark("smtp.password", file.SMTP.Password != "")
		mark("smtp.from", file.SMTP.From != "")
		mark("smtp.ssl", file.SMTP.SSL != "")
	}

	// Layer 2: the environment, which wins over the file. Each value the
	// env provides is also merged into `file` so it is persisted.
	if v := os.Getenv("KIUSAN_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("KIUSAN_PORT must be a number, got %q", v)
		}
		c.Port = p
		file.Port = p
		src["port"] = "env"
	}
	if v := os.Getenv("KIUSAN_BASE_URL"); v != "" {
		c.BaseURL = v
		file.BaseURL = v
		src["base_url"] = "env"
	}
	if v := os.Getenv("KIUSAN_DEV"); v != "" {
		dev := true
		switch strings.ToLower(v) {
		case "0", "false", "no", "off":
			dev = false
		}
		c.DevMode = dev
		file.Dev = &dev
		src["dev"] = "env"
	}
	if v := os.Getenv("KIUSAN_SECRET"); v != "" {
		c.Secret = v
		file.Secret = v
		src["secret"] = "env"
	}
	// The retention is validated where it is provided (env, file): a
	// 0 falls back to the built-in default, so an out-of-range value
	// provided out-of-range must fail here, before the default swallows
	// it.
	if v := os.Getenv("KIUSAN_FINISHED_TTL"); v != "" {
		ttl, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("KIUSAN_FINISHED_TTL must be a number, got %q", v)
		}
		if ttl < 1 || ttl > 120 {
			return Config{}, fmt.Errorf("KIUSAN_FINISHED_TTL must be 1-120 months, got %q", v)
		}
		c.FinishedTTL = ttl
		file.FinishedTTL = ttl
		src["finished_ttl"] = "env"
	}
	if v := os.Getenv("KIUSAN_STORE"); v != "" {
		c.Store = v
		file.Store = v
		src["store"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_HOST"); v != "" {
		c.DBHost = v
		file.DB.Host = v
		src["db.host"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_PORT"); v != "" {
		c.DBPort = v
		file.DB.Port = v
		src["db.port"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_USER"); v != "" {
		c.DBUser = v
		file.DB.User = v
		src["db.user"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_PASSWORD"); v != "" {
		c.DBPassword = v
		file.DB.Password = v
		src["db.password"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_NAME"); v != "" {
		c.DBName = v
		file.DB.Name = v
		src["db.name"] = "env"
	}
	if v := os.Getenv("KIUSAN_DB_SSLMODE"); v != "" {
		c.DBSSLMode = v
		file.DB.SSLMode = v
		src["db.sslmode"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_HOST"); v != "" {
		c.SMTPHost = v
		file.SMTP.Host = v
		src["smtp.host"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("KIUSAN_SMTP_PORT must be a number, got %q", v)
		}
		if p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("KIUSAN_SMTP_PORT must be 1-65535, got %q", v)
		}
		c.SMTPPort = p
		file.SMTP.Port = p
		src["smtp.port"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_USER"); v != "" {
		c.SMTPUser = v
		file.SMTP.User = v
		src["smtp.user"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_PASSWORD"); v != "" {
		c.SMTPPassword = v
		file.SMTP.Password = v
		src["smtp.password"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_FROM"); v != "" {
		c.SMTPFrom = v
		file.SMTP.From = v
		src["smtp.from"] = "env"
	}
	if v := os.Getenv("KIUSAN_SMTP_SSL"); v != "" {
		mode := strings.ToLower(v)
		if !validSMTPSSL(mode) {
			return Config{}, fmt.Errorf("KIUSAN_SMTP_SSL must be starttls, implicit, or insecure, got %q", v)
		}
		c.SMTPSSL = mode
		file.SMTP.SSL = mode
		src["smtp.ssl"] = "env"
	}

	// Layer 3: built-in defaults for whatever is still unset (c only — the
	// file keeps just what the env/file provided, not the derived
	// defaults).
	if c.Port == 0 {
		c.Port = 8080
	}
	if c.FinishedTTL == 0 {
		c.FinishedTTL = 6
	}
	if c.Store == "" {
		c.Store = store.BackendSQLite
	}
	if c.DBHost == "" {
		c.DBHost = "127.0.0.1"
	}
	if c.DBPort == "" {
		if c.Store == store.BackendPostgres {
			c.DBPort = "5432"
		} else {
			c.DBPort = "3306"
		}
	}
	if c.DBName == "" {
		c.DBName = "meetings.db"
	}
	if c.DBSSLMode == "" {
		c.DBSSLMode = "disable"
	}
	if c.SMTPPort == 0 {
		c.SMTPPort = 587
	}
	if c.SMTPSSL == "" {
		c.SMTPSSL = "starttls"
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	c.SecureCookies = strings.HasPrefix(c.BaseURL, "https://")

	if c.Port < 1 || c.Port > 65535 {
		return Config{}, fmt.Errorf("listen port must be 1-65535, got %d", c.Port)
	}

	// The secret: generated while no source provides one, then persisted
	// with the rest of the effective values.
	if c.Secret == "" {
		c.Secret = generateSecret()
		file.Secret = c.Secret
		src["secret"] = "generated"
	}

	// Persist the effective values: the file's own values merged with the
	// env's (which overwrite them), so a later start without the env vars
	// keeps them.
	created, err := writeConfig(path, file)
	if err != nil {
		return Config{}, fmt.Errorf("writing %s: %v", path, err)
	}
	if created {
		log.Printf("wrote config file to %s", path)
	}

	logConfig(c, dataDir, src)
	return c, nil
}

// logConfig dumps the resolved configuration on every start: one line per
// key, carrying the value and the source it resolved from (env, file,
// default, the secret's generated). The three secrets — the CSRF secret and
// the database + SMTP passwords — are redacted, so an exposed journal is not
// a credential leak.
func logConfig(c Config, dataDir string, src map[string]string) {
	redact := map[string]bool{"secret": true, "db.password": true, "smtp.password": true}
	for _, k := range []struct{ key, val string }{
		{"port", strconv.Itoa(c.Port)},
		{"base_url", c.BaseURL},
		{"dev", strconv.FormatBool(c.DevMode)},
		{"secret", c.Secret},
		{"finished_ttl", strconv.Itoa(c.FinishedTTL)},
		{"data_dir", dataDir},
		{"store", c.Store},
		{"db.host", c.DBHost},
		{"db.port", c.DBPort},
		{"db.user", c.DBUser},
		{"db.password", c.DBPassword},
		{"db.name", c.DBName},
		{"db.sslmode", c.DBSSLMode},
		{"smtp.host", c.SMTPHost},
		{"smtp.port", strconv.Itoa(c.SMTPPort)},
		{"smtp.user", c.SMTPUser},
		{"smtp.password", c.SMTPPassword},
		{"smtp.from", c.SMTPFrom},
		{"smtp.ssl", c.SMTPSSL},
	} {
		s := src[k.key]
		if s == "" {
			s = "default"
		}
		if redact[k.key] {
			k.val = "***"
		}
		log.Printf("config: %s=%s (%s)", k.key, k.val, s)
	}
}

// writeConfig writes the effective config to the file (creating the data
// dir while absent). It merges over the file's existing values rather than
// clobbering them, so a server admin's hand edits to keys the env does not
// provide survive restarts. 0600: the secret is plaintext, the file
// permission is the protection. It reports whether it created the file.
func writeConfig(path string, file configFile) (bool, error) {
	_, statErr := os.Stat(path)
	created := statErr != nil
	if created {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return false, err
		}
	}
	b, err := yaml.Marshal(file)
	if err != nil {
		return created, err
	}
	return created, os.WriteFile(path, b, 0o600)
}

// generateSecret returns a fresh secret for CSRF signing: 32 random bytes,
// hex-encoded.
func generateSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Printf("warning: could not generate a secret: %v", err)
		return ""
	}
	return hex.EncodeToString(b)
}

// envOr returns the env var's value, or def while it is unset/empty.
func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// validSMTPSSL recognizes the relay's transport modes.
func validSMTPSSL(mode string) bool {
	switch mode {
	case "starttls", "implicit", "insecure":
		return true
	}
	return false
}

// smtpConfigured reports whether the mail feature is on: a relay host
// and a sender address are set (the port and the transport mode have
// built-in defaults).
func (c Config) smtpConfigured() bool {
	return c.SMTPHost != "" && c.SMTPFrom != ""
}

// dsnRedacted mirrors dsn with the password masked to *** (left empty, so
// it renders like an unpassworded login, while none is set) — the
// store-ready startup line carries it, so an exposed log is not a
// credential leak.
func (c Config) dsnRedacted() (string, error) {
	pw := ""
	if c.DBPassword != "" {
		pw = "***"
	}
	switch c.Store {
	case store.BackendSQLite:
		return filepath.Join(c.DataDir, c.DBName), nil
	case store.BackendMySQL, store.BackendMariaDB:
		if c.DBUser == "" {
			return "", fmt.Errorf("a database user is required for the %s backend (set KIUSAN_DB_USER)", c.Store)
		}
		return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", c.DBUser, pw, c.DBHost, c.DBPort, c.DBName), nil
	case store.BackendPostgres:
		if c.DBUser == "" {
			return "", fmt.Errorf("a database user is required for the postgres backend (set KIUSAN_DB_USER)")
		}
		// Spliced, not url.UserPassword, which would percent-escape the ***
		// mask; the user is escaped on its own (its @ and friends would
		// otherwise split the DSN).
		return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
			url.User(c.DBUser).String(), pw, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode), nil
	default:
		return "", fmt.Errorf("unknown backend %q (valid: %s, %s, %s, %s)",
			c.Store, store.BackendMySQL, store.BackendMariaDB, store.BackendPostgres, store.BackendSQLite)
	}
}

// dsn builds the backend's DSN from the structured parts. KIUSAN_DSN no
// longer exists — the parts are the interface. sqlite is the data-dir path
// plus the file name; the relational backends assemble their driver DSN.
func (c Config) dsn() (string, error) {
	switch c.Store {
	case store.BackendSQLite:
		return filepath.Join(c.DataDir, c.DBName), nil
	case store.BackendMySQL, store.BackendMariaDB:
		if c.DBUser == "" {
			return "", fmt.Errorf("a database user is required for the %s backend (set KIUSAN_DB_USER)", c.Store)
		}
		return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName), nil
	case store.BackendPostgres:
		if c.DBUser == "" {
			return "", fmt.Errorf("a database user is required for the postgres backend (set KIUSAN_DB_USER)")
		}
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(c.DBUser, c.DBPassword),
			Host:   c.DBHost + ":" + c.DBPort,
			Path:   "/" + c.DBName,
		}
		u.RawQuery = "sslmode=" + c.DBSSLMode
		return u.String(), nil
	default:
		return "", fmt.Errorf("unknown backend %q (valid: %s, %s, %s, %s)",
			c.Store, store.BackendMySQL, store.BackendMariaDB, store.BackendPostgres, store.BackendSQLite)
	}
}
