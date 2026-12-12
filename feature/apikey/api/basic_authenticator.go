package api

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"pkgsilo/core/authn"
	"pkgsilo/feature/apikey/service"
)

// basicScheme is the scheme of HTTP Basic authentication, without its trailing space.
const basicScheme = "Basic"

// BasicAuthenticator authenticates requests by the API key in the password of their HTTP Basic
// authentication, with any username, for the package clients that can't send an X-API-Key header,
// such as apt, dnf, yum and zypper.
type BasicAuthenticator struct {
	service service.APIKeyService
}

var _ authn.Authenticator = (*BasicAuthenticator)(nil)

// NewBasicAuthenticator returns a BasicAuthenticator that checks API keys through svc.
func NewBasicAuthenticator(svc service.APIKeyService) *BasicAuthenticator {
	return &BasicAuthenticator{service: svc}
}

// Method returns the name of the authentication method.
func (*BasicAuthenticator) Method() string {
	return "api_key_basic"
}

// Challenge returns the challenge for the WWW-Authenticate header. Clients such as EL7 yum and zypper
// send their credentials only after it.
func (*BasicAuthenticator) Challenge() string {
	return `Basic realm="pkgsilo"`
}

// Authenticate returns the principal of the API key in the password of the request's Basic
// authentication, and adds the API key's ID to the request's logs. The username is ignored. A request
// with another scheme in its Authorization header holds no credentials of this method.
func (a *BasicAuthenticator) Authenticate(r *http.Request) (authn.Principal, error) {
	header := r.Header.Get("Authorization")
	scheme, encoded, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, basicScheme) {
		return authn.Principal{}, authn.ErrNoCredentials
	}

	// The errors never hold the header, which holds the key.
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return authn.Principal{}, fmt.Errorf("%w: basic credentials are not base64", authn.ErrMalformedCredentials)
	}
	_, password, found := strings.Cut(string(decoded), ":")
	if !found {
		return authn.Principal{}, fmt.Errorf("%w: basic credentials have no password", authn.ErrMalformedCredentials)
	}
	if password == "" {
		return authn.Principal{}, fmt.Errorf("%w: basic credentials have an empty password", authn.ErrMalformedCredentials)
	}

	return authenticateKey(r, a.service, password)
}
