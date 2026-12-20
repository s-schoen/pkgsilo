package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"pkgsilo/core/middleware"
)

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()
	h := middleware.SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'; " +
			"base-uri 'none'; form-action 'none'",
		"Referrer-Policy":                   "no-referrer",
		"X-Permitted-Cross-Domain-Policies": "none",
		"Cache-Control":                     "no-store",
	}
	for header, value := range want {
		assert.Equal(t, []string{value}, rec.Header().Values(header), header)
	}
	assert.Empty(t, rec.Header().Values("Strict-Transport-Security"), "only HSTS sends it, if it's turned on")
}

func TestSecurityHeaders_HandlerSetsCacheControl(t *testing.T) {
	t.Parallel()
	h := middleware.SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, []string{"no-cache"}, rec.Header().Values("Cache-Control"))
}

func TestHSTS(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		maxAge time.Duration
		want   string
	}{
		"a year":               {maxAge: 8760 * time.Hour, want: "max-age=31536000"},
		"cut to whole seconds": {maxAge: 1999 * time.Millisecond, want: "max-age=1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := middleware.HSTS(tt.maxAge)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, []string{tt.want}, rec.Header().Values("Strict-Transport-Security"))
		})
	}
}
