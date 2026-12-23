package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/pagination"
	identityapi "pkgsilo/feature/identity/api"
	"pkgsilo/feature/session/service"
	"pkgsilo/feature/session/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

const (
	graceSessionsPath = "/identities/7a2d3b4c-5e6f-4071-8b8c-0d1e2f3a4b5c/sessions"
	graceSessionPath  = graceSessionsPath + "/1b2c3d4e-5f60-4718-89ab-cdef01234567"
	graceJSON         = `{
		"id": "1b2c3d4e-5f60-4718-89ab-cdef01234567",
		"identityId": "7a2d3b4c-5e6f-4071-8b8c-0d1e2f3a4b5c",
		"createdAt": "2026-11-17T12:00:00.123456Z",
		"lastSeenAt": "2026-11-17T13:00:00.123456Z",
		"expiresAt": "2026-11-18T12:00:00.123456Z",
		"clientIp": "192.0.2.1",
		"userAgent": "Mozilla/5.0",
		"allowedActions": ["session:delete"]
	}`
)

var (
	graceID = uuid.MustParse("7a2d3b4c-5e6f-4071-8b8c-0d1e2f3a4b5c")
	// graceSession is a session of an identity other than the actor.
	graceSession = service.Session{
		ID:             sessionID,
		IdentityID:     authz.Visible(graceID),
		CreatedAt:      authz.Visible(createdAt),
		LastSeenAt:     authz.Visible(createdAt.Add(time.Hour)),
		ExpiresAt:      authz.Visible(createdAt.Add(24 * time.Hour)),
		ClientIP:       authz.Visible(new("192.0.2.1")),
		UserAgent:      authz.Visible("Mozilla/5.0"),
		AllowedActions: authz.AllowedActions{"session:delete"},
	}
)

// newIdentityClient returns a client for the routes of the sessions of an identity, backed by a mock service, which
// checks every response against IdentityDocs.
func newIdentityClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockSessionService) {
	t.Helper()

	const path = "/identities/{identityID}/sessions"
	svc := mocks.NewMockSessionService(t)
	// These routes record no logins.
	routes := NewHandler(svc, nil, logger).IdentityRoutes()

	return apitest.NewClient(t, apitest.Mount(path, routes)).WithDocs(path, IdentityDocs()), svc
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	api, svc := newIdentityClient(t, loggertest.Discard())
	page := pagination.Page[service.Session]{Items: []service.Session{graceSession}, HasMore: true}
	svc.EXPECT().List(mock.Anything, apitest.Actor, graceID, 2, 1).Return(page, nil)

	api.Get(graceSessionsPath+"?offset=2&limit=1").
		AssertCollection(`[`+graceJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

func TestHandler_List_InvalidPagination(t *testing.T) {
	t.Parallel()
	api, _ := newIdentityClient(t, loggertest.Discard())

	api.Get(graceSessionsPath + "?limit=0").
		AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
}

func TestHandler_Get(t *testing.T) {
	t.Parallel()
	api, svc := newIdentityClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, graceID, sessionID).Return(graceSession, nil)

	api.Get(graceSessionPath).AssertResource(graceJSON)
}

// TestHandler_Get_HiddenFields checks that a hidden field is absent from the response, unlike an unknown IP address,
// and that a session that the caller may not end has an empty list of allowed actions.
func TestHandler_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	api, svc := newIdentityClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, graceID, sessionID).Return(service.Session{
		ID: sessionID, ClientIP: authz.Visible[*string](nil), AllowedActions: authz.AllowedActions{},
	}, nil)

	api.Get(graceSessionPath).AssertResource(
		`{"id":"1b2c3d4e-5f60-4718-89ab-cdef01234567","clientIp":null,"allowedActions":[]}`)
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	api, svc := newIdentityClient(t, loggertest.Discard())
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, graceID, sessionID).Return(nil)

	api.Delete(graceSessionPath).AssertNoContent()
}

// TestHandler_Me checks that "me" in the path stands for the actor's identity.
func TestHandler_Me(t *testing.T) {
	t.Parallel()
	const mePath = "/identities/me/sessions"
	api, svc := newIdentityClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, apitest.Actor, 0, 50).
		Return(pagination.Page[service.Session]{Items: []service.Session{graceSession}}, nil)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, apitest.Actor, sessionID).Return(graceSession, nil)
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, apitest.Actor, sessionID).Return(nil)

	api.Get(mePath).AssertCollection(`[`+graceJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
	api.Get(mePath + "/" + sessionID.String()).AssertResource(graceJSON)
	api.Delete(mePath + "/" + sessionID.String()).AssertNoContent()
}

// TestHandler_SessionMembers checks that every member of the response but the ID can be hidden and has an action for
// reading it, and that the allowed actions are an enum of its schema.
func TestHandler_SessionMembers(t *testing.T) {
	t.Parallel()

	apitest.AssertReadableMembers(t, reflect.TypeFor[SessionResponse](), service.Actions().ReadFields().Fields())
	apitest.AssertAllowedActionsMember(t, reflect.TypeFor[SessionResponse](), service.Actions().Allowable())
}

func TestHandler_InvalidIDs(t *testing.T) {
	t.Parallel()
	const invalidPath = "/identities/not-a-uuid/sessions"
	tests := []struct {
		name   string
		method string
		target string
		want   envelope.Problem
	}{
		{"list, identity", http.MethodGet, invalidPath, identityapi.IdentityNotFoundProblem},
		{"get, identity", http.MethodGet, invalidPath + "/" + sessionID.String(), identityapi.IdentityNotFoundProblem},
		{
			"delete, identity", http.MethodDelete, invalidPath + "/" + sessionID.String(),
			identityapi.IdentityNotFoundProblem,
		},
		{"get, session", http.MethodGet, graceSessionsPath + "/not-a-uuid", sessionNotFoundProblem},
		{"delete, session", http.MethodDelete, graceSessionsPath + "/not-a-uuid", sessionNotFoundProblem},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on any call.
			api, _ := newIdentityClient(t, loggertest.Discard())

			api.Send(tt.method, tt.target, "").AssertProblem(tt.want)
		})
	}
}

func TestHandler_ServiceErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want envelope.Problem
	}{
		{name: "session not found", err: service.ErrSessionNotFound, want: sessionNotFoundProblem},
		{name: "identity not found", err: service.ErrIdentityNotFound, want: identityapi.IdentityNotFoundProblem},
		{name: "denied", err: authz.ErrDenied, want: forbiddenProblem},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newIdentityClient(t, loggertest.Discard())
			svc.EXPECT().Delete(mock.Anything, apitest.Actor, graceID, sessionID).
				Return(fmt.Errorf("delete session: %w", tt.err))

			api.Delete(graceSessionPath).AssertProblem(tt.want)
		})
	}
}

// TestHandler_ReadErrors checks that the reading endpoints answer service errors through writeError, which logs an
// unexpected one without exposing it.
func TestHandler_ReadErrors(t *testing.T) {
	t.Parallel()
	t.Run("list", func(t *testing.T) {
		t.Parallel()
		api, svc := newIdentityClient(t, loggertest.Discard())
		svc.EXPECT().List(mock.Anything, apitest.Actor, graceID, 0, 50).
			Return(pagination.Page[service.Session]{}, service.ErrIdentityNotFound)

		api.Get(graceSessionsPath).AssertProblem(identityapi.IdentityNotFoundProblem)
	})
	t.Run("get", func(t *testing.T) {
		t.Parallel()
		logger, buf := loggertest.NewJSON()
		api, svc := newIdentityClient(t, logger)
		svc.EXPECT().Get(mock.Anything, apitest.Actor, graceID, sessionID).
			Return(service.Session{}, errors.New("connection refused"))

		api.Get(graceSessionPath).AssertInternalError()

		entries := loggertest.Entries(t, buf)
		require.Len(t, entries, 1)
		assert.Equal(t, "session request failed", entries[0]["msg"])
		assert.Equal(t, "connection refused", entries[0]["error"])
	})
}
