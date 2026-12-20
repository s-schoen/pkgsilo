package middleware

import (
	"net/http"
	"strconv"
	"time"
)

// SecurityHeaders sets restrictive browser security headers suitable for a JSON API. Responses aren't stored
// by browsers or proxies, unless their handler sets its own Cache-Control. Strict-Transport-Security is
// HSTS's job, since only a server that terminates TLS may send it.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// Responses may hold secrets and data that the caller may read, which no shared cache may keep.
		h.Set("Cache-Control", "no-store")
		// Stop browsers from MIME-sniffing responses into something executable.
		h.Set("X-Content-Type-Options", "nosniff")
		// Forbid framing (legacy browsers; frame-ancestors covers modern ones).
		h.Set("X-Frame-Options", "DENY")
		// API responses never need to load or run anything.
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		// Block Adobe Flash/PDF cross-domain policy files.
		h.Set("X-Permitted-Cross-Domain-Policies", "none")

		next.ServeHTTP(w, r)
	})
}

// HSTS sets Strict-Transport-Security, which makes browsers use only HTTPS for the host, on all its ports, until maxAge
// has passed since its last response. maxAge is cut to whole seconds. Only a server that terminates TLS itself may use
// it: RFC 6797 forbids the header over plain HTTP. It has no includeSubDomains or preload, which would decide for other
// hosts.
func HSTS(maxAge time.Duration) func(http.Handler) http.Handler {
	value := "max-age=" + strconv.FormatInt(int64(maxAge/time.Second), 10)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Strict-Transport-Security", value)

			next.ServeHTTP(w, r)
		})
	}
}
