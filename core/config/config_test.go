package config

import (
	"log/slog"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPepper           = "test-pepper-of-at-least-32-characters"
	testSigningKeySecret = "test-signing-key-secret-of-32-characters"
)

// unsetenv unsets the environment variable key for the test and restores it afterwards.
func unsetenv(t *testing.T, key string) {
	t.Helper()

	// Registers the restore, which os.Unsetenv alone wouldn't.
	t.Setenv(key, "")
	require.NoError(t, os.Unsetenv(key))
}

// TestLoadBase checks that the base configuration needs none of the variables that only the server requires.
func TestLoadBase(t *testing.T) {
	for _, key := range []string{"ENV", "LOG_LEVEL", "STORAGE_DIR", "API_KEY_PEPPER", "SIGNING_KEY_SECRET"} {
		unsetenv(t, key)
	}
	t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")

	cfg, err := LoadBase()

	require.NoError(t, err)
	assert.Equal(t, Base{Env: "prod", LogLevel: slog.LevelInfo, DatabaseURL: "postgres://localhost/pkgsilo"}, cfg)
}

func TestLoad_Defaults(t *testing.T) {
	// Empty values fall back to the defaults, isolating the test from the shell environment.
	t.Setenv("ENV", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("TLS_CERT_FILE", "")
	t.Setenv("TLS_KEY_FILE", "")
	t.Setenv("HSTS_MAX_AGE", "")
	unsetenv(t, "METRICS_ADDR")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("DATABASE_MAX_CONNS", "")
	t.Setenv("MIGRATE_ON_START", "")
	t.Setenv("MAX_PACKAGE_SIZE", "")
	t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
	t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
	t.Setenv("API_KEY_PEPPER", testPepper)
	t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_TRACES_EXPORTER", "")
	t.Setenv("SESSION_IDLE_TIMEOUT", "")
	t.Setenv("SESSION_MAX_AGE", "")

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, Lifetime(time.Hour), cfg.SessionIdleTimeout)
	assert.Equal(t, Lifetime(24*time.Hour), cfg.SessionMaxAge)
	assert.Equal(t, "prod", cfg.Env)
	assert.False(t, cfg.IsDev())
	assert.Equal(t, ":8080", cfg.HTTPAddr)
	assert.False(t, cfg.TLSEnabled())
	assert.Zero(t, cfg.HSTSMaxAge)
	assert.Equal(t, ":9090", cfg.MetricsAddr)
	assert.True(t, cfg.MetricsEnabled())
	assert.Equal(t, slog.LevelInfo, cfg.LogLevel)
	assert.Empty(t, cfg.TrustedProxies)
	assert.Equal(t, "postgres://localhost/pkgsilo", cfg.DatabaseURL)
	assert.Equal(t, 10, cfg.DatabaseMaxConns)
	assert.True(t, cfg.MigrateOnStart)
	assert.Equal(t, "/var/lib/pkgsilo", cfg.StorageDir)
	assert.Equal(t, ByteSize(1<<30), cfg.MaxPackageSize)
	assert.False(t, cfg.TracingEnabled())
}

func TestLoad_FromEnv(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("HTTP_ADDR", "127.0.0.1:9000")
	t.Setenv("METRICS_ADDR", "127.0.0.1:9100")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.1, 192.168.0.0/16")
	t.Setenv("DATABASE_URL", "postgres://db.internal/pkgsilo")
	t.Setenv("STORAGE_DIR", "/srv/pkgsilo")
	t.Setenv("MAX_PACKAGE_SIZE", "52428800")
	t.Setenv("DATABASE_MAX_CONNS", "25")
	t.Setenv("MIGRATE_ON_START", "false")
	t.Setenv("API_KEY_PEPPER", testPepper)
	t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector:4318")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://collector:4318/v1/traces")
	t.Setenv("OTEL_SDK_DISABLED", "false")
	t.Setenv("OTEL_TRACES_EXPORTER", "OTLP")
	t.Setenv("SESSION_IDLE_TIMEOUT", "15m")
	t.Setenv("SESSION_MAX_AGE", "12h")

	cfg, err := Load()
	require.NoError(t, err)

	assert.True(t, cfg.IsDev())
	assert.Equal(t, "127.0.0.1:9000", cfg.HTTPAddr)
	assert.Equal(t, "127.0.0.1:9100", cfg.MetricsAddr)
	assert.Equal(t, slog.LevelDebug, cfg.LogLevel)
	assert.Equal(t, Prefixes{
		netip.MustParsePrefix("10.0.0.1/32"),
		netip.MustParsePrefix("192.168.0.0/16"),
	}, cfg.TrustedProxies)
	assert.Equal(t, "postgres://db.internal/pkgsilo", cfg.DatabaseURL)
	assert.Equal(t, 25, cfg.DatabaseMaxConns)
	assert.False(t, cfg.MigrateOnStart)
	assert.Equal(t, "/srv/pkgsilo", cfg.StorageDir)
	assert.Equal(t, ByteSize(50<<20), cfg.MaxPackageSize)
	assert.Equal(t, Secret(testPepper), cfg.APIKeyPepper)
	assert.Equal(t, Secret(testSigningKeySecret), cfg.SigningKeySecret)
	assert.Equal(t, "http://collector:4318", cfg.OTELExporterOTLPEndpoint)
	assert.Equal(t, "http://collector:4318/v1/traces", cfg.OTELExporterOTLPTracesEndpoint)
	assert.Equal(t, "false", cfg.OTELSDKDisabled)
	assert.Equal(t, TracesExporterOTLP, cfg.OTELTracesExporter)
	assert.Equal(t, Lifetime(15*time.Minute), cfg.SessionIdleTimeout)
	assert.Equal(t, Lifetime(12*time.Hour), cfg.SessionMaxAge)
	assert.True(t, cfg.TracingEnabled())
}

func TestLoad_TracingOff(t *testing.T) {
	tests := map[string]string{"OTEL_SDK_DISABLED": "true", "OTEL_TRACES_EXPORTER": "none"}
	for key, value := range tests {
		t.Run(key, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
			t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
			t.Setenv("API_KEY_PEPPER", testPepper)
			t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector:4318")
			t.Setenv("OTEL_SDK_DISABLED", "")
			t.Setenv("OTEL_TRACES_EXPORTER", "")
			t.Setenv(key, value)

			cfg, err := Load()
			require.NoError(t, err)

			assert.False(t, cfg.TracingEnabled())
		})
	}
}

func TestConfig_TracingEnabled(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		cfg  Config
		want bool
	}{
		"neither":         {cfg: Config{}, want: false},
		"blank":           {cfg: Config{OTELExporterOTLPEndpoint: " ", OTELExporterOTLPTracesEndpoint: "\t"}, want: false},
		"endpoint":        {cfg: Config{OTELExporterOTLPEndpoint: "http://collector:4318"}, want: true},
		"traces endpoint": {cfg: Config{OTELExporterOTLPTracesEndpoint: "http://collector:4318/v1/traces"}, want: true},
		"both": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://a:4318", OTELExporterOTLPTracesEndpoint: "http://b:4318"},
			want: true,
		},
		"sdk disabled": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://collector:4318", OTELSDKDisabled: " TRUE "},
			want: false,
		},
		"sdk not disabled": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://collector:4318", OTELSDKDisabled: "false"},
			want: true,
		},
		// The spec reads any value but true as false.
		"sdk disabled with 1": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://collector:4318", OTELSDKDisabled: "1"},
			want: true,
		},
		"no exporter": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://collector:4318", OTELTracesExporter: TracesExporterNone},
			want: false,
		},
		"otlp exporter": {
			cfg:  Config{OTELExporterOTLPEndpoint: "http://collector:4318", OTELTracesExporter: TracesExporterOTLP},
			want: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.cfg.TracingEnabled())
		})
	}
}

func TestLoad_MetricsOff(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
	t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
	t.Setenv("API_KEY_PEPPER", testPepper)
	t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
	t.Setenv("METRICS_ADDR", "")

	cfg, err := Load()
	require.NoError(t, err)

	assert.Empty(t, cfg.MetricsAddr)
	assert.False(t, cfg.MetricsEnabled())
}

func TestLoad_TLS(t *testing.T) {
	const certFile, keyFile = "/etc/pkgsilo/tls.crt", "/etc/pkgsilo/tls.key"
	tests := map[string]struct {
		// env holds the variables that are set; the others are unset.
		env         map[string]string
		wantEnabled bool
		wantErr     string
	}{
		"unset": {},
		"empty": {env: map[string]string{"TLS_CERT_FILE": "", "TLS_KEY_FILE": ""}},
		"both":  {env: map[string]string{"TLS_CERT_FILE": certFile, "TLS_KEY_FILE": keyFile}, wantEnabled: true},
		"certificate only": {
			env: map[string]string{"TLS_CERT_FILE": certFile}, wantErr: "TLS_KEY_FILE is missing",
		},
		"key only": {
			env: map[string]string{"TLS_KEY_FILE": keyFile}, wantErr: "TLS_CERT_FILE is missing",
		},
		"empty key": {
			env: map[string]string{"TLS_CERT_FILE": certFile, "TLS_KEY_FILE": ""}, wantErr: "TLS_KEY_FILE is missing",
		},
		"empty certificate": {
			env: map[string]string{"TLS_CERT_FILE": "", "TLS_KEY_FILE": keyFile}, wantErr: "TLS_CERT_FILE is missing",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
			t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
			t.Setenv("API_KEY_PEPPER", testPepper)
			t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
			unsetenv(t, "TLS_CERT_FILE")
			unsetenv(t, "TLS_KEY_FILE")
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			cfg, err := Load()

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantEnabled, cfg.TLSEnabled())
			assert.Equal(t, tt.env["TLS_CERT_FILE"], cfg.TLSCertFile)
			assert.Equal(t, tt.env["TLS_KEY_FILE"], cfg.TLSKeyFile)
		})
	}
}

func TestLoad_HSTS(t *testing.T) {
	tests := map[string]struct {
		// maxAge is the value of HSTS_MAX_AGE, or nil to leave it unset.
		maxAge  *string
		noTLS   bool
		want    time.Duration
		wantErr string
	}{
		"unset":              {},
		"unset without TLS":  {noTLS: true},
		"empty":              {maxAge: new("")},
		"empty without TLS":  {maxAge: new(""), noTLS: true},
		"a year":             {maxAge: new("8760h"), want: 8760 * time.Hour},
		"a second":           {maxAge: new("1s"), want: time.Second},
		"less than a second": {maxAge: new("999ms"), wantErr: "HSTS_MAX_AGE must be at least 1s, not 999ms"},
		"zero":               {maxAge: new("0s"), wantErr: "must be positive"},
		"negative":           {maxAge: new("-1h"), wantErr: "must be positive"},
		"not a duration":     {maxAge: new("31536000"), wantErr: "parse duration"},
		"without TLS":        {maxAge: new("8760h"), noTLS: true, wantErr: "HSTS_MAX_AGE needs HTTPS"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
			t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
			t.Setenv("API_KEY_PEPPER", testPepper)
			t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
			t.Setenv("TLS_CERT_FILE", "/etc/pkgsilo/tls.crt")
			t.Setenv("TLS_KEY_FILE", "/etc/pkgsilo/tls.key")
			if tt.noTLS {
				unsetenv(t, "TLS_CERT_FILE")
				unsetenv(t, "TLS_KEY_FILE")
			}
			unsetenv(t, "HSTS_MAX_AGE")
			if tt.maxAge != nil {
				t.Setenv("HSTS_MAX_AGE", *tt.maxAge)
			}

			cfg, err := Load()

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, Lifetime(tt.want), cfg.HSTSMaxAge)
		})
	}
}

func TestLoad_Invalid(t *testing.T) {
	tests := map[string]string{
		"LOG_LEVEL":            "loud",
		"TRUSTED_PROXIES":      "10.0.0.1,proxy.local",
		"DATABASE_URL":         "",
		"DATABASE_MAX_CONNS":   "many",
		"MIGRATE_ON_START":     "sometimes",
		"STORAGE_DIR":          "",
		"MAX_PACKAGE_SIZE":     "1GiB",
		"API_KEY_PEPPER":       "",
		"SIGNING_KEY_SECRET":   "",
		"OTEL_TRACES_EXPORTER": "zipkin",
		"SESSION_IDLE_TIMEOUT": "0s",
		"SESSION_MAX_AGE":      "a day",
	}

	for key, value := range tests {
		t.Run(key, func(t *testing.T) {
			// Valid required values, so each case fails only because of its own key.
			t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
			t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
			t.Setenv("API_KEY_PEPPER", testPepper)
			t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
			t.Setenv(key, value)

			_, err := Load()
			assert.Error(t, err)
		})
	}
}

func TestLoad_ShortSecret(t *testing.T) {
	for key, field := range map[string]string{
		"API_KEY_PEPPER": "APIKeyPepper", "SIGNING_KEY_SECRET": "SigningKeySecret",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/pkgsilo")
			t.Setenv("STORAGE_DIR", "/var/lib/pkgsilo")
			t.Setenv("API_KEY_PEPPER", testPepper)
			t.Setenv("SIGNING_KEY_SECRET", testSigningKeySecret)
			t.Setenv(key, "too-short-to-be-a-secret")

			_, err := Load()

			require.ErrorContains(t, err, field)
			assert.NotContains(t, err.Error(), "too-short-to-be-a-secret",
				"errors are logged, so they must not hold the secret")
		})
	}
}

func TestPrefixes_UnmarshalText(t *testing.T) {
	t.Parallel()
	var p Prefixes
	require.NoError(t, p.UnmarshalText([]byte(" 10.0.0.1, 172.16.5.4/12 ,::1,,::ffff:192.0.2.1")))

	assert.Equal(t, Prefixes{
		netip.MustParsePrefix("10.0.0.1/32"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("192.0.2.1/32"),
	}, p)
}

func TestPrefixes_UnmarshalTextInvalid(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"proxy.local", "10.0.0.0/33", "10.0.0.1:80"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			var p Prefixes
			assert.ErrorContains(t, p.UnmarshalText([]byte(input)), input)
		})
	}
}

func TestByteSize_UnmarshalText(t *testing.T) {
	t.Parallel()
	var b ByteSize
	require.NoError(t, b.UnmarshalText([]byte("1024")))
	assert.Equal(t, ByteSize(1024), b)

	for _, input := range []string{"0", "-1", "1k", " 1024", ""} {
		assert.Error(t, b.UnmarshalText([]byte(input)), input)
	}
}
