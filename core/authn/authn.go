// Package authn authenticates requests: it establishes which identity a request acts as.
//
// It knows no authentication method itself. Each method implements Authenticator in its own feature,
// and the application passes all of them to Require, or to RequireOrAnonymous for the routes that admit
// requests without credentials as the anonymous actor.
package authn

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"

	"pkgsilo/core/audit"
	"pkgsilo/core/envelope"
	"pkgsilo/core/middleware"
)

var (
	// ErrNoCredentials means that a request holds no credential of the method, so that the next
	// method is tried.
	ErrNoCredentials = errors.New("no credentials")
	// ErrInvalidCredentials means that a request holds a credential of the method and the method
	// rejects it, so that no other method is tried. A method that knows why wraps one of the reason
	// errors below instead, which are ErrInvalidCredentials too: the metrics and the logs name the
	// reason, and a bare ErrInvalidCredentials as "invalid".
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrMalformedCredentials is an ErrInvalidCredentials for a credential that doesn't have the
	// method's format.
	ErrMalformedCredentials error = &reasonError{reason: reasonMalformed}
	// ErrUnknownCredentials is an ErrInvalidCredentials for a credential that belongs to no one.
	ErrUnknownCredentials error = &reasonError{reason: reasonUnknown}
	// ErrExpiredCredentials is an ErrInvalidCredentials for a credential that has expired.
	ErrExpiredCredentials error = &reasonError{reason: reasonExpired}
	// ErrDisabledCredentials is an ErrInvalidCredentials for a valid credential whose identity is disabled.
	ErrDisabledCredentials error = &reasonError{reason: reasonDisabled}
)

const (
	reasonMalformed = "malformed"
	reasonUnknown   = "unknown"
	reasonExpired   = "expired"
	reasonDisabled  = "disabled"
	// reasonInvalid is the reason of an ErrInvalidCredentials that wraps none of the reason errors.
	reasonInvalid = "invalid"
)

// reasonError is an ErrInvalidCredentials with a reason that the metrics and the logs can name.
type reasonError struct {
	reason string
}

func (e *reasonError) Error() string {
	return e.reason + " credentials"
}

// Is reports that a reasonError is an ErrInvalidCredentials.
func (*reasonError) Is(target error) bool {
	return target == ErrInvalidCredentials
}

// rejectionReason returns the reason of an error that wraps ErrInvalidCredentials.
func rejectionReason(err error) string {
	if reasonErr, ok := errors.AsType[*reasonError](err); ok {
		return reasonErr.reason
	}

	return reasonInvalid
}

// AnonymousMethod is the Method of the principal of a request that RequireOrAnonymous passed on without
// credentials.
const AnonymousMethod = "anonymous"

// Principal is the caller that a request is authenticated as.
type Principal struct {
	IdentityID uuid.UUID
	// Method is the name of the authentication method that accepted the request.
	Method string
	// CredentialID is the ID of the credential that the request presented, such as its session's, for the
	// feature of the method to tell which one it was. It's the nil UUID if the method doesn't set it.
	CredentialID uuid.UUID
}

// Authenticator checks the credentials of one authentication method on a request.
type Authenticator interface {
	// Method returns the name of the authentication method, for the Principal, the logs and the
	// metrics. Require reads it once, when it's built.
	Method() string
	// Authenticate returns the principal that the request's credential belongs to. Require sets the
	// principal's Method, so that an implementation only sets IdentityID.
	//
	// Telling whether the request holds a credential of the method must be a cheap check of its
	// format: Require asks every method in turn until one recognizes the credential. It returns
	// ErrNoCredentials if the request holds none, an error wrapping ErrInvalidCredentials with the
	// reason if it rejects the credential, and any other error if it can't tell. Errors are logged,
	// so they must not contain the credential.
	Authenticate(r *http.Request) (Principal, error)
	// Challenge returns the method's challenge for the WWW-Authenticate header of a 401 response, or
	// empty for a method without a scheme of its own, such as a cookie. Require reads it once, when it's
	// built.
	Challenge() string
}

type (
	principalKey  struct{}
	challengesKey struct{}
)

// PrincipalFrom returns the principal of a request that passed Require. It panics if there is none:
// a route that needs a principal but isn't behind Require is a wiring bug.
func PrincipalFrom(ctx context.Context) Principal {
	principal, ok := ctx.Value(principalKey{}).(Principal)
	if !ok {
		panic("authn: no principal in the context: the route is not behind Require")
	}

	return principal
}

// Actor returns the identity that a request that passed Require is authenticated as, which its handler
// passes to the service as the actor, or audit.AnonymousActor() for one that RequireOrAnonymous passed on
// without credentials. A service takes the actor as a parameter and never reads it from the context, so that
// callers without a request, such as a command, pass their own. It panics like PrincipalFrom if there is
// no principal.
func Actor(r *http.Request) uuid.UUID {
	return PrincipalFrom(r.Context()).IdentityID
}

// Require returns middleware that passes on only requests with a valid credential of one of the
// given authentication methods, with the principal for PrincipalFrom in the context and for the logs
// of the request. It panics if there are no methods.
//
// The methods are tried in the given order, and the first that recognizes the credential decides.
// Requests with a missing or rejected credential get the same 401, which never says why and
// challenges for every method that has a challenge. Rejections are logged at info level with their reason (see
// ErrInvalidCredentials) and error. Any other error of a method is logged at error level and answered
// with a 500. Every request is counted with meterProvider in pkgsilo.authn.attempts, by outcome, method
// and reason.
//
// The methods run in the span pkgsilo.authn.authenticate from tracerProvider, so that their queries nest
// under it. It has the attributes of pkgsilo.authn.attempts, and its status is Error only when a method
// fails or panics. A method that panics counts as failed, and its panic goes on to the Recoverer. A
// request that passes sets enduser.id to its identity's ID on the span that its context held before, the
// request's server span.
func Require(
	logger *slog.Logger, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
	authenticators ...Authenticator,
) func(http.Handler) http.Handler {
	return newRequire(logger, meterProvider, tracerProvider, false, authenticators)
}

// RequireOrAnonymous returns middleware like Require's, except that it passes on a request without credentials
// as the anonymous actor, audit.AnonymousActor(), with the Method AnonymousMethod. It's only for routes that
// read what may be public, such as package clients' under /repos/, whose authorization decides the anonymous
// actor by the policies that name it. A request with a rejected credential still gets the 401, so that a
// mistyped key never falls back to anonymous access.
//
// A request without credentials is counted as missing, like Require counts it, and sets no enduser.id. Its
// handler answers a denial with Unauthorized, so that a client that sends credentials only after a challenge
// sends them.
func RequireOrAnonymous(
	logger *slog.Logger, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
	authenticators ...Authenticator,
) func(http.Handler) http.Handler {
	return newRequire(logger, meterProvider, tracerProvider, true, authenticators)
}

// newRequire returns the middleware of Require, or of RequireOrAnonymous if anonymous is set.
func newRequire(
	logger *slog.Logger, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider, anonymous bool,
	authenticators []Authenticator,
) func(http.Handler) http.Handler {
	if len(authenticators) == 0 {
		panic("authn: Require needs at least one authenticator")
	}
	methods := make([]string, len(authenticators))
	var challenges []string
	for i, authenticator := range authenticators {
		methods[i] = authenticator.Method()
		if challenge := authenticator.Challenge(); challenge != "" {
			challenges = append(challenges, challenge)
		}
	}
	base := requireHandler{
		logger:         logger,
		authenticators: authenticators,
		methods:        methods,
		challenges:     challenges,
		anonymous:      anonymous,
		attempts:       newAttempts(meterProvider, methods),
		tracer:         tracerProvider.Tracer(tracerName),
	}

	return func(next http.Handler) http.Handler {
		h := base
		h.next = next

		return h
	}
}

// requireHandler is the middleware of Require in front of next.
type requireHandler struct {
	logger         *slog.Logger
	authenticators []Authenticator
	// methods holds the method of each authenticator, at its index.
	methods []string
	// challenges holds the challenges of the authenticators that have one.
	challenges []string
	// anonymous reports whether a request without credentials passes on as the anonymous actor.
	anonymous bool
	attempts  attempts
	tracer    trace.Tracer
	next      http.Handler
}

func (h requireHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The request's context, with its server span, rather than the authentication's, which has ended.
	ctx := r.Context()
	principal, method, err := h.authenticate(r)

	switch {
	case err == nil:
		trace.SpanFromContext(ctx).SetAttributes(semconv.EnduserID(principal.IdentityID.String()))
		middleware.AddLogAttrs(ctx,
			slog.String("identity_id", principal.IdentityID.String()),
			slog.String("auth_method", principal.Method),
		)
		h.next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, principalKey{}, principal)))
	case errors.Is(err, ErrNoCredentials) && h.anonymous:
		middleware.AddLogAttrs(ctx, slog.String("auth_method", AnonymousMethod))
		ctx = context.WithValue(ctx, principalKey{},
			Principal{IdentityID: audit.AnonymousActor(), Method: AnonymousMethod})
		h.next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, challengesKey{}, h.challenges)))
	case errors.Is(err, ErrNoCredentials):
		writeUnauthorized(w, h.challenges)
	case errors.Is(err, ErrInvalidCredentials):
		h.logger.InfoContext(ctx, "authentication rejected",
			"auth_method", h.methods[method], "reason", rejectionReason(err), "error", err)
		writeUnauthorized(w, h.challenges)
	default:
		h.logger.ErrorContext(ctx, "authentication failed", "auth_method", h.methods[method], "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}

// authenticate asks the methods in turn until one recognizes the request's credential, in the span
// pkgsilo.authn.authenticate, and records the attempt with the span's context, so that its exemplar names
// the span. It returns what that method returned, with the principal's Method set, and the method's index,
// or ErrNoCredentials if no method recognized a credential.
//
// The span ends before authenticate returns, so that it covers the authentication only. It also ends when
// a method panics, which counts as the method's failure, before the panic goes on to the Recoverer.
func (h requireHandler) authenticate(r *http.Request) (principal Principal, method int, err error) {
	ctx, span := h.tracer.Start(r.Context(), authenticateSpanName)
	defer span.End()
	r = r.WithContext(ctx)

	for method = range h.authenticators {
		err = h.attempts.observe(ctx, span, method, func() error {
			var err error
			principal, err = h.authenticators[method].Authenticate(r)

			return err //nolint:wrapcheck // Unchanged, for ServeHTTP to tell the outcomes apart.
		})
		if errors.Is(err, ErrNoCredentials) {
			continue
		}
		if err == nil {
			principal.Method = h.methods[method]
		}

		return principal, method, err
	}

	h.attempts.missing(ctx, span)

	return Principal{}, 0, ErrNoCredentials
}

// IsAnonymous reports whether a request that passed Require or RequireOrAnonymous acts as the anonymous actor,
// since it holds no credentials. It panics like PrincipalFrom if there is no principal.
func IsAnonymous(r *http.Request) bool {
	return Actor(r) == audit.AnonymousActor()
}

// Unauthorized answers a request that RequireOrAnonymous passed on without credentials with the 401 and the
// challenges of Require, for a handler that denies the anonymous actor, so that a client that sends credentials
// only after a challenge, such as yum, sends them. It panics for a request that didn't pass on as the anonymous
// actor, which is a bug in the handler: an authenticated actor that is denied gets the answer of a missing object.
func Unauthorized(w http.ResponseWriter, r *http.Request) {
	challenges, ok := r.Context().Value(challengesKey{}).([]string)
	if !ok {
		panic("authn: Unauthorized for a request that RequireOrAnonymous didn't pass on as the anonymous actor")
	}
	writeUnauthorized(w, challenges)
}

// writeUnauthorized answers a request without a valid credential.
func writeUnauthorized(w http.ResponseWriter, challenges []string) {
	for _, challenge := range challenges {
		w.Header().Add("WWW-Authenticate", challenge)
	}
	envelope.WriteProblem(w, envelope.UnauthorizedProblem.New(envelope.Occurrence{}))
}
