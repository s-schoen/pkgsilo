package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"pkgsilo/core/config"
)

// loadCertificate returns the certificate chain of TLS_CERT_FILE with the private key of TLS_KEY_FILE, or nil if cfg
// doesn't turn TLS on. Its errors name the variable at fault and never hold the key.
func loadCertificate(cfg config.Config) (*tls.Certificate, error) {
	if !cfg.TLSEnabled() {
		return nil, nil //nolint:nilnil // No certificate is no error: the server then serves HTTP.
	}

	cert, err := readTLSFile("TLS_CERT_FILE", cfg.TLSCertFile)
	if err != nil {
		return nil, err
	}
	key, err := readTLSFile("TLS_KEY_FILE", cfg.TLSKeyFile)
	if err != nil {
		return nil, err
	}

	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		// crypto/tls says whether it's the certificate, the key, or that they don't belong together.
		return nil, fmt.Errorf("certificate of TLS_CERT_FILE with key of TLS_KEY_FILE: %w", err)
	}

	return &pair, nil
}

// readTLSFile returns the content of the file at path, the value of variable. Its error leaves out path, which is the
// key itself if someone sets TLS_KEY_FILE to the key instead of its path.
func readTLSFile(variable, path string) ([]byte, error) {
	content, err := os.ReadFile(path) //nolint:gosec // The operator chooses the path.
	if err != nil {
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			err = pathErr.Err
		}

		return nil, fmt.Errorf("read the file of %s: %w", variable, err)
	}

	return content, nil
}
