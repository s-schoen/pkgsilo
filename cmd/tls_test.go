package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/config"
	"pkgsilo/test/databasetest"
)

// writeCertificate generates a self-signed certificate for 127.0.0.1 and returns the paths of its file and of its
// key's file.
func writeCertificate(t *testing.T) (certFile, keyFile string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	writePEM(t, certFile, "CERTIFICATE", certDER)
	writePEM(t, keyFile, "PRIVATE KEY", keyDER)

	return certFile, keyFile
}

func writePEM(t *testing.T, path, blockType string, der []byte) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}), 0o600))
}

// newTLSClient returns a client that trusts only the certificate in certFile and speaks HTTP/2 if the server does.
func newTLSClient(t *testing.T, certFile string) *http.Client {
	t.Helper()

	cert, err := os.ReadFile(certFile)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(cert))
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true,
	}
	t.Cleanup(transport.CloseIdleConnections)

	return &http.Client{Transport: transport}
}

// response is what the tests check of an HTTP response.
type response struct {
	status, protoMajor int
	header             http.Header
}

// get returns the response of client to a GET of url.
func get(t *testing.T, client *http.Client, url string) response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	res, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return response{status: res.StatusCode, protoMajor: res.ProtoMajor, header: res.Header}
}

// TestRunServer_TLS checks that the server serves the API over HTTPS with HTTP/2, and the metrics still over HTTP.
func TestRunServer_TLS(t *testing.T) {
	setServerEnv(t, databasetest.NewEmptyURL(t))
	t.Setenv("METRICS_ADDR", "127.0.0.1:0")
	certFile, keyFile := writeCertificate(t)
	t.Setenv("TLS_CERT_FILE", certFile)
	t.Setenv("TLS_KEY_FILE", keyFile)
	client := newTLSClient(t, certFile)

	whileServing(t, func(s *testServer) {
		addr, metricsAddr := s.addr(t, "api"), s.addr(t, "metrics")
		res := get(t, client, "https://"+addr+"/api/v1/health")
		assert.Equal(t, http.StatusOK, res.status)
		assert.Equal(t, 2, res.protoMajor)

		res = get(t, http.DefaultClient, "http://"+addr+"/api/v1/health")
		assert.Equal(t, http.StatusBadRequest, res.status, "the port of HTTPS serves no HTTP")

		res = get(t, http.DefaultClient, "http://"+metricsAddr+"/metrics")
		assert.Equal(t, http.StatusOK, res.status)
	})
}

// TestRunServer_HSTS checks that every response of the main listener has the Strict-Transport-Security header once if
// HSTS_MAX_AGE is set, and none otherwise, and that the metrics listener never sends it.
func TestRunServer_HSTS(t *testing.T) {
	certFile, keyFile := writeCertificate(t)
	client := newTLSClient(t, certFile)
	for name, tt := range map[string]struct {
		maxAge string
		want   []string
	}{
		"on":  {maxAge: "8760h", want: []string{"max-age=31536000"}},
		"off": {},
	} {
		t.Run(name, func(t *testing.T) {
			setServerEnv(t, databasetest.NewEmptyURL(t))
			t.Setenv("METRICS_ADDR", "127.0.0.1:0")
			t.Setenv("TLS_CERT_FILE", certFile)
			t.Setenv("TLS_KEY_FILE", keyFile)
			t.Setenv("HSTS_MAX_AGE", tt.maxAge)

			whileServing(t, func(s *testServer) {
				addr, metricsAddr := s.addr(t, "api"), s.addr(t, "metrics")
				for path, wantStatus := range map[string]int{
					"/":                         http.StatusOK,
					"/api/v1/health":            http.StatusOK,
					"/api/v1/identities":        http.StatusUnauthorized,
					"/api/v1/missing":           http.StatusNotFound,
					"/mcp":                      http.StatusUnauthorized,
					"/repos/missing/dists/file": http.StatusUnauthorized,
				} {
					res := get(t, client, "https://"+addr+path)
					assert.Equal(t, wantStatus, res.status, path)
					assert.Equal(t, tt.want, res.header.Values("Strict-Transport-Security"), path)
				}

				res := get(t, http.DefaultClient, "http://"+metricsAddr+"/metrics")
				assert.Equal(t, http.StatusOK, res.status)
				assert.Empty(t, res.header.Values("Strict-Transport-Security"))
			})
		})
	}
}

// TestRun_TLS_Refusals checks that a wrong TLS configuration stops the start before it touches the database.
func TestRun_TLS_Refusals(t *testing.T) {
	certFile, keyFile := writeCertificate(t)
	_, otherKeyFile := writeCertificate(t)
	missing := filepath.Join(t.TempDir(), "missing")

	tests := map[string]struct {
		certFile, keyFile string
		want              string
	}{
		"certificate only":    {certFile: certFile, want: "TLS_KEY_FILE is missing"},
		"key only":            {keyFile: keyFile, want: "TLS_CERT_FILE is missing"},
		"missing certificate": {certFile: missing, keyFile: keyFile, want: "read the file of TLS_CERT_FILE: no such file"},
		"missing key":         {certFile: certFile, keyFile: missing, want: "read the file of TLS_KEY_FILE: no such file"},
		"mismatched":          {certFile: certFile, keyFile: otherKeyFile, want: "private key does not match public key"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dbURL := databasetest.NewEmptyURL(t)
			setServerEnv(t, dbURL)
			t.Setenv("TLS_CERT_FILE", tt.certFile)
			t.Setenv("TLS_KEY_FILE", tt.keyFile)

			var stdout, stderr bytes.Buffer
			code := run(nil, strings.NewReader(""), &stdout, &stderr)

			assert.Equal(t, 1, code)
			assert.Contains(t, stderr.String(), tt.want)
			assert.Zero(t, countTables(t, dbURL))
		})
	}
}

// TestLoadCertificate_Invalid checks that the error says which file is wrong and never holds the key.
func TestLoadCertificate_Invalid(t *testing.T) {
	t.Parallel()
	certFile, keyFile := writeCertificate(t)
	key, err := os.ReadFile(keyFile)
	require.NoError(t, err)
	dir := t.TempDir()
	text := filepath.Join(dir, "text")
	require.NoError(t, os.WriteFile(text, []byte("not PEM"), 0o600))
	badCert, badKey := filepath.Join(dir, "bad.crt"), filepath.Join(dir, "bad.key")
	writePEM(t, badCert, "CERTIFICATE", []byte("bad"))
	writePEM(t, badKey, "PRIVATE KEY", []byte("bad"))

	tests := map[string]struct {
		certFile, keyFile string
		want              string
	}{
		"certificate not PEM":     {certFile: text, keyFile: keyFile, want: "certificate input"},
		"key not PEM":             {certFile: certFile, keyFile: text, want: "key input"},
		"malformed certificate":   {certFile: badCert, keyFile: keyFile, want: "malformed certificate"},
		"malformed key":           {certFile: certFile, keyFile: badKey, want: "failed to parse private key"},
		"swapped":                 {certFile: keyFile, keyFile: certFile, want: "certificate input"},
		"unreadable certificate":  {certFile: dir, keyFile: keyFile, want: "the file of TLS_CERT_FILE"},
		"unreadable key":          {certFile: certFile, keyFile: dir, want: "the file of TLS_KEY_FILE"},
		"key instead of its path": {certFile: certFile, keyFile: string(key), want: "the file of TLS_KEY_FILE"},
		"key as certificate path": {certFile: string(key), keyFile: keyFile, want: "the file of TLS_CERT_FILE"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := loadCertificate(config.Config{TLSCertFile: tt.certFile, TLSKeyFile: tt.keyFile})

			require.ErrorContains(t, err, tt.want)
			// The first characters of the key's base64, below its PEM header.
			assert.NotContains(t, err.Error(), string(bytes.Split(key, []byte("\n"))[1][:16]))
		})
	}
}
