// Package config loads the application configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Base holds the configuration that every command needs, loaded from environment variables.
type Base struct {
	// Env selects the runtime environment. "dev" enables human-friendly, colored logs.
	Env      string     `env:"ENV"       envDefault:"prod"`
	LogLevel slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	// DatabaseURL is the PostgreSQL connection string, e.g. postgres://user:pass@host:5432/db.
	DatabaseURL string `env:"DATABASE_URL,notEmpty"`
}

// IsDev reports whether the application runs in the development environment.
func (b Base) IsDev() bool {
	return b.Env == "dev"
}

// Config holds the configuration of the server, loaded from environment variables.
type Config struct {
	Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8080"`
	// TLSCertFile is the path of the server's certificate chain in PEM, and TLSKeyFile the path of its private key.
	// Both set turn HTTPS on at HTTPAddr, and both empty serve HTTP.
	TLSCertFile string `env:"TLS_CERT_FILE"`
	TLSKeyFile  string `env:"TLS_KEY_FILE"`
	// HSTSMaxAge is how long browsers use only HTTPS for the host after a response, at least a second. It needs HTTPS.
	// Zero, if HSTS_MAX_AGE is unset or empty, sends no Strict-Transport-Security header.
	HSTSMaxAge Lifetime `env:"HSTS_MAX_AGE"`
	// MetricsAddr is the address of the listener that serves the metrics, defaultMetricsAddr if
	// METRICS_ADDR is unset. Empty turns metrics off.
	MetricsAddr string `env:"METRICS_ADDR"`
	// TrustedProxies are the reverse proxies (IPs or CIDRs, comma-separated) whose
	// X-Forwarded-For header is used to determine the client IP. Empty: the header is ignored.
	TrustedProxies Prefixes `env:"TRUSTED_PROXIES"`
	// DatabaseMaxConns caps the open connections in the pool.
	DatabaseMaxConns int `env:"DATABASE_MAX_CONNS" envDefault:"10"`
	// MigrateOnStart makes the server apply the pending migrations when it starts. Otherwise, it refuses to start while
	// any are pending.
	MigrateOnStart bool `env:"MIGRATE_ON_START" envDefault:"true"`
	// StorageDir is the directory of the stored files, such as the packages. A backup needs it and the database
	// together.
	StorageDir string `env:"STORAGE_DIR,notEmpty"`
	// MaxPackageSize caps the size of an uploaded package, in bytes.
	MaxPackageSize ByteSize `env:"MAX_PACKAGE_SIZE" envDefault:"1073741824"`
	// APIKeyPepper is the secret key of the stored API key hashes. Changing it invalidates every API key.
	APIKeyPepper Secret `env:"API_KEY_PEPPER,notEmpty"`
	// SigningKeySecret is the secret that the private signing keys are encrypted under. Changing it makes pkgsilo
	// refuse to start, since rotating it isn't supported yet, and losing it loses every private key.
	SigningKeySecret Secret `env:"SIGNING_KEY_SECRET,notEmpty"`
	// SessionIdleTimeout is how long a session lasts without a request, and SessionMaxAge how long it lasts at
	// most after its login. The defaults are the limits of NIST SP 800-63B-4 for AAL2.
	SessionIdleTimeout Lifetime `env:"SESSION_IDLE_TIMEOUT" envDefault:"1h"`
	SessionMaxAge      Lifetime `env:"SESSION_MAX_AGE"      envDefault:"24h"`
	// OTELExporterOTLPEndpoint and OTELExporterOTLPTracesEndpoint are the standard OpenTelemetry variables
	// of the OTLP exporter's endpoint. Either turns tracing on. The exporter reads them, and every other
	// OTEL_* variable, itself.
	OTELExporterOTLPEndpoint       string `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	OTELExporterOTLPTracesEndpoint string `env:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"`
	// OTELSDKDisabled and OTELTracesExporter are the standard OpenTelemetry variables that turn tracing off
	// despite an endpoint: OTEL_SDK_DISABLED=true and OTEL_TRACES_EXPORTER=none. Metrics stay on, since
	// METRICS_ADDR alone controls them.
	OTELSDKDisabled    string         `env:"OTEL_SDK_DISABLED"` //nolint:tagliatelle // Its initialisms run together.
	OTELTracesExporter TracesExporter `env:"OTEL_TRACES_EXPORTER"`
}

// defaultMetricsAddr is the address of the metrics listener if METRICS_ADDR is unset.
const defaultMetricsAddr = ":9090"

// LoadBase parses the configuration that every command needs from the process environment, and no more.
func LoadBase() (Base, error) {
	return env.ParseAs[Base]()
}

// Load parses the configuration of the server from the process environment.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}

	if err := cfg.checkTLS(); err != nil {
		return Config{}, err
	}
	if err := cfg.checkHSTS(); err != nil {
		return Config{}, err
	}

	// Not an envDefault, which env also applies to an empty value, the one that turns metrics off.
	if _, set := os.LookupEnv("METRICS_ADDR"); !set {
		cfg.MetricsAddr = defaultMetricsAddr
	}

	return cfg, nil
}

// TLSEnabled reports whether the application serves HTTPS instead of HTTP.
func (c Config) TLSEnabled() bool {
	return c.TLSCertFile != "" && c.TLSKeyFile != ""
}

// MetricsEnabled reports whether the application serves metrics.
func (c Config) MetricsEnabled() bool {
	return c.MetricsAddr != ""
}

// TracingEnabled reports whether the application exports spans: whether one of the OTLP endpoints is set,
// unless OTEL_SDK_DISABLED is true, case-insensitively as the OpenTelemetry spec says, or
// OTEL_TRACES_EXPORTER is none. Like the exporter, it ignores blank values.
func (c Config) TracingEnabled() bool {
	if strings.EqualFold(strings.TrimSpace(c.OTELSDKDisabled), "true") || c.OTELTracesExporter == TracesExporterNone {
		return false
	}

	return strings.TrimSpace(c.OTELExporterOTLPEndpoint) != "" ||
		strings.TrimSpace(c.OTELExporterOTLPTracesEndpoint) != ""
}

// checkTLS returns an error if only one of TLS_CERT_FILE and TLS_KEY_FILE is set. Falling back to HTTP would send API
// keys in clear text.
func (c Config) checkTLS() error {
	switch {
	case c.TLSCertFile == "" && c.TLSKeyFile != "":
		return errors.New("TLS_CERT_FILE is missing: TLS_KEY_FILE is set, and HTTPS needs both")
	case c.TLSKeyFile == "" && c.TLSCertFile != "":
		return errors.New("TLS_KEY_FILE is missing: TLS_CERT_FILE is set, and HTTPS needs both")
	default:
		return nil
	}
}

// checkHSTS returns an error if HSTS_MAX_AGE is set to less than a second, which would become max-age=0 and make
// browsers forget the policy, or without HTTPS, since RFC 6797 forbids the header over plain HTTP.
func (c Config) checkHSTS() error {
	switch {
	case c.HSTSMaxAge == 0:
		return nil
	case time.Duration(c.HSTSMaxAge) < time.Second:
		return fmt.Errorf("HSTS_MAX_AGE must be at least 1s, not %s", time.Duration(c.HSTSMaxAge))
	case !c.TLSEnabled():
		return errors.New("HSTS_MAX_AGE needs HTTPS: set TLS_CERT_FILE and TLS_KEY_FILE too, " +
			"or let the proxy that terminates TLS send the header")
	default:
		return nil
	}
}

// TracesExporter is the value of OTEL_TRACES_EXPORTER: TracesExporterOTLP, the default, or TracesExporterNone.
// pkgsilo has no other exporter.
type TracesExporter string

const (
	// TracesExporterOTLP exports spans over OTLP/HTTP.
	TracesExporterOTLP TracesExporter = "otlp"
	// TracesExporterNone exports no spans, which turns tracing off.
	TracesExporterNone TracesExporter = "none"
)

// UnmarshalText parses otlp or none, case-insensitively. A blank value is the default, as if unset.
func (e *TracesExporter) UnmarshalText(text []byte) error {
	value := TracesExporter(strings.ToLower(strings.TrimSpace(string(text))))
	switch value {
	case "", TracesExporterOTLP, TracesExporterNone:
		*e = value

		return nil
	default:
		return fmt.Errorf("unsupported exporter %q: only %s and %s are supported", text, TracesExporterOTLP,
			TracesExporterNone)
	}
}

// minSecretLength is the least number of bytes of a Secret. Hex-encoded random bytes, as from
// `openssl rand -hex 32`, then hold at least 128 bits.
const minSecretLength = 32

// Secret is a secret key, such as the pepper of a hash or the secret of an encryption key. Its value is used as raw
// bytes, whatever its encoding.
type Secret []byte

// UnmarshalText parses a secret of at least minSecretLength bytes. Its error doesn't hold the value.
func (s *Secret) UnmarshalText(text []byte) error {
	if len(text) < minSecretLength {
		return fmt.Errorf("must be at least %d characters long", minSecretLength)
	}

	*s = slices.Clone(text)

	return nil
}

// ByteSize is a positive number of bytes.
type ByteSize int64

// UnmarshalText parses a positive whole number of bytes, such as 1073741824 for 1 GiB.
func (b *ByteSize) UnmarshalText(text []byte) error {
	n, err := strconv.ParseInt(string(text), 10, 64)
	if err != nil {
		return fmt.Errorf("parse bytes: %w", err)
	}
	if n <= 0 {
		return fmt.Errorf("must be positive, not %d", n)
	}

	*b = ByteSize(n)

	return nil
}

// Lifetime is a positive duration, such as 30m or 12h, parsed with time.ParseDuration.
type Lifetime time.Duration

// UnmarshalText parses a positive duration.
func (l *Lifetime) UnmarshalText(text []byte) error {
	d, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("parse duration: %w", err)
	}
	if d <= 0 {
		return fmt.Errorf("must be positive, not %s", d)
	}

	*l = Lifetime(d)

	return nil
}

// Prefixes is a list of IP prefixes, parsed from a comma-separated list of IPs and CIDRs.
type Prefixes []netip.Prefix

// UnmarshalText parses a comma-separated list of IPs and CIDRs, e.g. "10.0.0.1, 172.16.0.0/12".
// A bare IP becomes a single-address prefix, and IPv4-mapped IPv6 addresses are unmapped.
func (p *Prefixes) UnmarshalText(text []byte) error {
	var prefixes Prefixes
	for entry := range strings.SplitSeq(string(text), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		prefix, err := parsePrefix(entry)
		if err != nil {
			return fmt.Errorf("invalid prefix %q: %w", entry, err)
		}
		prefixes = append(prefixes, prefix)
	}

	*p = prefixes

	return nil
}

func parsePrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		prefix, err := netip.ParsePrefix(s)
		return prefix.Masked(), err
	}

	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("parse address: %w", err)
	}
	addr = addr.Unmap().WithZone("")

	return netip.PrefixFrom(addr, addr.BitLen()), nil
}
