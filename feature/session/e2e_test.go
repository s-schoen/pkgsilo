// End-to-end tests of logging in with a password and of the session cookie: each test drives the whole app
// through /api/v1 and /mcp, as cmd/main.go serves it, on a fresh database. The doc comment of each test lists
// its steps in order, each with the result it expects; the numbered comments in the test mark where each step
// starts.
package session_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	identityapi "pkgsilo/feature/identity/api"
	sessionapi "pkgsilo/feature/session/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
)

// The problems of the session endpoints and the middleware in front of them, written out independently of the
// code: clients tell problems apart by them, so a changed slug, title or status must fail these tests.
var (
	sessionNotFound    = envelope.DefineProblemType("session-not-found", "Session not found", http.StatusNotFound)
	crossOriginRequest = envelope.DefineProblemType("cross-origin-request", "Cross-origin request",
		http.StatusForbidden)
	identityNotFound = envelope.DefineProblemType("identity-not-found", "Identity not found", http.StatusNotFound)
	forbidden        = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}
	unauthorized     = envelope.UnauthorizedProblem.New(envelope.Occurrence{})
)

// The tool errors of the session tools, written out independently of the code: agents tell errors apart by their
// codes and act on their messages, so a changed code or message must fail these tests.
var (
	errSessionNotFound = mcpserver.DefineError("session_not_found",
		"The identity has no session with this ID, the session has expired, or the policies do not allow you to read it.")
	errIdentityNotFound = mcpserver.DefineError("identity_not_found",
		"The identity does not exist, or the policies do not allow you to read it.")
)

const (
	sessionsPath = "/api/v1/sessions"
	currentPath  = "/api/v1/sessions/current"
	// mySessionsPath is the path of the caller's own sessions.
	mySessionsPath = "/api/v1/identities/me/sessions"
	adaPassword    = "correct horse"
	// expiredCookie is the Set-Cookie header of a logout.
	expiredCookie = "__Host-session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Strict"
)

type (
	session         = sessionapi.CurrentSessionResponse
	identitySession = sessionapi.SessionResponse
	identity        = identityapi.IdentityResponse
)

// newAda creates the identity ada with the password adaPassword through the client admin and returns it.
func newAda(admin *apitest.Client) identity {
	ada, _ := apptest.NewIdentity(admin, "ada")
	apptest.SetPassword(admin, ada.ID, adaPassword)

	return ada
}

// sessionsPathOf returns the path of the sessions of the identity with the given ID.
func sessionsPathOf(id uuid.UUID) string {
	return "/api/v1/identities/" + id.String() + "/sessions"
}

// sessionIDs returns the IDs of the sessions at path that the client may read, in order.
func sessionIDs(client *apitest.Client, path string) []uuid.UUID {
	sessions := client.Get(path).DecodeCollection[identitySession](http.StatusOK).Data
	ids := make([]uuid.UUID, len(sessions))
	for i, s := range sessions {
		ids[i] = s.ID
	}

	return ids
}

// addPolicy creates a policy with the given name and source through the client admin.
func addPolicy(admin *apitest.Client, name, source string) {
	admin.Post("/api/v1/policies", `{"name":`+strconv.Quote(name)+`,"source":`+strconv.Quote(source)+`}`).
		AssertStatus(http.StatusCreated)
}

// assertUnauthorized asserts the 401 of a request with a rejected or no session cookie, which challenges only
// for API keys, since cookies have no scheme.
func assertUnauthorized(t *testing.T, resp *apitest.Response) {
	t.Helper()

	resp.AssertProblem(unauthorized)
	assert.Equal(t, []string{`ApiKey realm="pkgsilo"`}, resp.Header().Values("WWW-Authenticate"))
}

// TestSessions_LogInAndOut takes ada through a login, a request, her current session and a logout:
//
//  1. Log in as ada: 201 with the session and the cookie __Host-session, Secure, HttpOnly, SameSite=Strict,
//     which expires with the session, so that it outlasts a restart of the browser.
//  2. With the cookie alone, get ada: 200, so the session authenticates as her.
//  3. Get the current session: the session of the login.
//  4. Log out: 204, and the cookie expires.
//  5. Get the current session with the old cookie: 401.
func TestSessions_LogInAndOut(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	ada := newAda(api)

	// 1. Log in.
	resp := api.Anonymous().Post(sessionsPath, `{"username":"ada","password":"correct horse"}`)
	created := resp.DecodeResource[session](http.StatusCreated)
	assert.Equal(t, currentPath, resp.Header().Get("Location"))
	assert.Equal(t, ada.ID, created.IdentityID.Value)
	assert.WithinDuration(t, time.Now(), created.CreatedAt.Value, time.Minute)
	assert.Equal(t, created.CreatedAt.Value.Add(24*time.Hour), created.ExpiresAt.Value)
	setCookies := resp.Header().Values("Set-Cookie")
	require.Len(t, setCookies, 1)
	assert.Regexp(t, `^__Host-session=pss_[A-Z2-7]{52}; Path=/; Max-Age=86400; HttpOnly; Secure; SameSite=Strict$`,
		setCookies[0], "the cookie must last as long as the session at most, counted by the browser's clock")
	asAda := api.Anonymous().WithHeader("Cookie", apptest.SessionCookie(t, resp))

	// 2. Get ada.
	assert.Equal(t, ada.ID, asAda.Get("/api/v1/identities/" + ada.ID.String()).DecodeResource[identity](http.StatusOK).ID)

	// 3. Get the current session.
	assert.Equal(t, created, asAda.Get(currentPath).DecodeResource[session](http.StatusOK))

	// 4. Log out.
	logout := asAda.Delete(currentPath)
	logout.AssertNoContent()
	assert.Equal(t, []string{expiredCookie}, logout.Header().Values("Set-Cookie"))

	// 5. Use the old cookie.
	assertUnauthorized(t, asAda.Get(currentPath))
}

// TestSessions_RejectedLogins logs in with credentials that aren't accepted, which all get the same 401
// without a cookie, whatever the reason:
//
//  1. Log in with a username that no identity has.
//  2. Log in as ada with a wrong password.
//  3. Log in as grace, who has no password.
//  4. Compare the responses: they're identical but for their request IDs, and none sets a cookie or a
//     challenge.
func TestSessions_RejectedLogins(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)
	apptest.NewIdentity(api, "grace")

	// 1.–3. Log in.
	var responses []*apitest.Response
	for _, body := range []string{
		`{"username":"nobody","password":"correct horse"}`,
		`{"username":"ada","password":"correct horse "}`,
		`{"username":"grace","password":"correct horse"}`,
	} {
		responses = append(responses, api.Anonymous().Post(sessionsPath, body))
	}

	// 4. Compare, but for the request IDs.
	for _, resp := range responses {
		resp.AssertProblem(unauthorized)
		resp.Header().Del("X-Request-ID")
		assert.Equal(t, responses[0].Header(), resp.Header())
		assert.Equal(t, responses[0].Body.String(), resp.Body.String())
		assert.Empty(t, resp.Header().Values("Set-Cookie"))
		assert.Empty(t, resp.Header().Values("WWW-Authenticate"))
	}
}

// TestSessions_LoginEndsPresentedSession logs in with a session cookie, as after a cookie was planted in the
// browser:
//
//  1. Log in as ada: the first session.
//  2. Log in again, carrying the first session's cookie: a second session.
//  3. Use the first cookie: 401, since the second login ended its session.
//  4. Use the second cookie: 200.
func TestSessions_LoginEndsPresentedSession(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)

	// 1. Log in.
	_, first := apptest.LogIn(t, api, "ada", adaPassword)

	// 2. Log in with the first cookie.
	resp := first.Post(sessionsPath, `{"username":"ada","password":"correct horse"}`)
	resp.AssertStatus(http.StatusCreated)
	second := api.Anonymous().WithHeader("Cookie", apptest.SessionCookie(t, resp))

	// 3. Use the first cookie.
	assertUnauthorized(t, first.Get(currentPath))

	// 4. Use the second cookie.
	second.Get(currentPath).AssertStatus(http.StatusOK)
}

// TestSessions_CrossSiteRequests sends requests that a browser marks as cross-site, which a cookie must not
// authenticate:
//
//  1. Log in as ada.
//  2. With her cookie, create an identity cross-site: 403 cross-origin-request, and nothing is created.
//  3. Log out cross-site: 403 cross-origin-request, and the session still works.
//  4. Log in cross-site: 403 cross-origin-request, without a cookie.
func TestSessions_CrossSiteRequests(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)

	// 1. Log in.
	_, asAda := apptest.LogIn(t, api, "ada", adaPassword)
	crossSite := asAda.WithHeader("Sec-Fetch-Site", "cross-site")

	// 2. Create an identity.
	crossSite.Post("/api/v1/identities", `{"username":"mallory","displayName":"Mallory"}`).
		AssertProblemType(crossOriginRequest)
	assert.Len(t, api.Get("/api/v1/identities").DecodeCollection[identity](http.StatusOK).Data, 2)

	// 3. Log out.
	crossSite.Delete(currentPath).AssertProblemType(crossOriginRequest)
	asAda.Get(currentPath).AssertStatus(http.StatusOK)

	// 4. Log in.
	resp := api.Anonymous().WithHeader("Sec-Fetch-Site", "cross-site").
		Post(sessionsPath, `{"username":"ada","password":"correct horse"}`)
	resp.AssertProblemType(crossOriginRequest)
	assert.Empty(t, resp.Header().Values("Set-Cookie"))
}

// TestSessions_Expiry ages sessions in the database past the default lifetimes, so that no step depends on how
// long the steps before it took:
//
//  1. Idle timeout: log in, and use the session at once: 200. Set its last use back by the idle timeout and use
//     it: 401.
//  2. Maximum age: log in, and use the session at once: 200. Set its expiry to now and use it: 401.
func TestSessions_Expiry(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// age is the statement that sets a time of the session with the ID $1 to $2.
		age string
		to  time.Time
	}{
		{
			name: "idle timeout",
			age:  `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`,
			to:   time.Now().Add(-apptest.DefaultSessionLifetimes.IdleTimeout),
		},
		{name: "maximum age", age: `UPDATE sessions SET expires_at = $2 WHERE id = $1`, to: time.Now()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, db := apptest.NewWithDB(t)
			newAda(api)

			// 1., 2. Log in, use, age and use again.
			created, asAda := apptest.LogIn(t, api, "ada", adaPassword)
			asAda.Get(currentPath).AssertStatus(http.StatusOK)
			_, err := db.ExecContext(t.Context(), tt.age, created.ID, tt.to)
			require.NoError(t, err)
			assertUnauthorized(t, asAda.Get(currentPath))
		})
	}
}

// TestSessions_APIKeyWins sends requests that carry both an API key and a session cookie:
//
//  1. Log in as ada.
//  2. With admin's API key and ada's cookie, get the current session: 404 session-not-found, since the API key
//     authenticates the request.
//  3. With the same, log out: 404 session-not-found, and ada's session still works.
func TestSessions_APIKeyWins(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)

	// 1. Log in.
	_, asAda := apptest.LogIn(t, api, "ada", adaPassword)
	both := api.WithHeader("Cookie", asAda.Header().Get("Cookie"))

	// 2. Get the current session.
	both.Get(currentPath).AssertProblemType(sessionNotFound)

	// 3. Log out.
	both.Delete(currentPath).AssertProblemType(sessionNotFound)
	asAda.Get(currentPath).AssertStatus(http.StatusOK)
}

// TestSessions_NotOnMCP sends ada's session cookie to the MCP endpoint, which takes API keys only:
//
//  1. Log in as ada.
//  2. Ping /mcp with her cookie alone: 401.
func TestSessions_NotOnMCP(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)

	// 1. Log in.
	_, asAda := apptest.LogIn(t, api, "ada", adaPassword)

	// 2. Ping /mcp.
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	assertUnauthorized(t, asAda.Do(req))
}

// TestSessions_ListAndEnd takes ada, whom only the seeded policies allow anything, through her sessions:
//
//  1. Log in twice as ada, as from a laptop and a phone.
//  2. From the laptop, list her sessions by "me" and by her ID: both, oldest first, with the client of each login,
//     and no token.
//  3. Page through them one by one: the laptop's with a next page, then the phone's.
//  4. From the laptop, get and end the phone's session: 200, 204. The phone's cookie stops working at once, and the
//     session is gone: 404 session-not-found to get or end it again.
//  5. From the laptop, end its own session: 204, and its cookie stops working too.
func TestSessions_ListAndEnd(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	ada := newAda(api)

	// 1. Log in twice.
	logInWith := func(userAgent string) (session, *apitest.Client) {
		resp := api.Anonymous().WithHeader("User-Agent", userAgent).
			Post(sessionsPath, `{"username":"ada","password":"correct horse"}`)
		return resp.DecodeResource[session](http.StatusCreated),
			api.Anonymous().WithHeader("Cookie", apptest.SessionCookie(t, resp))
	}
	first, laptop := logInWith("Laptop/1.0")
	second, phone := logInWith("Phone/2.0")
	phonePath := mySessionsPath + "/" + second.ID.String()

	// 2. List.
	resp := laptop.Get(mySessionsPath)
	assert.NotContains(t, resp.Body.String(), "pss_")
	assert.NotContains(t, strings.ToLower(resp.Body.String()), "token")
	listed := resp.DecodeCollection[identitySession](http.StatusOK).Data
	require.Len(t, listed, 2)
	for i, want := range []struct {
		session   session
		userAgent string
	}{{first, "Laptop/1.0"}, {second, "Phone/2.0"}} {
		assert.Equal(t, identitySession{
			ID:         want.session.ID,
			IdentityID: envelope.Visible(ada.ID),
			CreatedAt:  want.session.CreatedAt,
			// Written at most once a minute, so still the time of the login.
			LastSeenAt:     want.session.CreatedAt,
			ExpiresAt:      want.session.ExpiresAt,
			ClientIP:       envelope.Visible(new("192.0.2.1")),
			UserAgent:      envelope.Visible(want.userAgent),
			AllowedActions: envelope.Visible([]sessionapi.SessionAction{"session:delete"}),
		}, listed[i])
	}
	assert.Equal(t, []uuid.UUID{first.ID, second.ID}, sessionIDs(laptop, sessionsPathOf(ada.ID)))

	// 3. Page.
	page := laptop.Get(mySessionsPath + "?limit=1").DecodeCollection[identitySession](http.StatusOK)
	assert.Equal(t, listed[:1], page.Data)
	assert.Equal(t, new(1), page.Pagination.NextOffset)
	page = laptop.Get(mySessionsPath + "?limit=1&offset=1").DecodeCollection[identitySession](http.StatusOK)
	assert.Equal(t, listed[1:], page.Data)
	assert.Nil(t, page.Pagination.NextOffset)

	// 4. End the phone's session.
	assert.Equal(t, listed[1], laptop.Get(phonePath).DecodeResource[identitySession](http.StatusOK))
	laptop.Delete(phonePath).AssertNoContent()
	assertUnauthorized(t, phone.Get(currentPath))
	laptop.Get(phonePath).AssertProblemType(sessionNotFound)
	laptop.Delete(phonePath).AssertProblemType(sessionNotFound)

	// 5. End the laptop's own session.
	laptop.Delete(mySessionsPath + "/" + first.ID.String()).AssertNoContent()
	assertUnauthorized(t, laptop.Get(currentPath))
}

// TestSessions_OthersSessions checks what an identity may do to the sessions of another:
//
//  1. Log in as ada, and create grace, whom only the seeded policies allow anything.
//  2. As grace, list, get and end ada's sessions: 404 identity-not-found, since she may not read ada.
//  3. As grace, get and end ada's session under her own ID: 404 session-not-found.
//  4. Let grace read identities, but not sessions: ada's list is empty, and her session 404 session-not-found.
//  5. Let grace read sessions, but no IP address: the list has ada's session without it and without allowed actions,
//     and ending it is 403 Forbidden.
//  6. As admin, end ada's session: 204, and her cookie stops working.
func TestSessions_OthersSessions(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	ada := newAda(api)

	// 1. Log in as ada, and create grace.
	created, asAda := apptest.LogIn(t, api, "ada", adaPassword)
	_, asGrace := apptest.NewIdentity(api, "grace")
	adaSessions := sessionsPathOf(ada.ID)
	adaSession := adaSessions + "/" + created.ID.String()

	// 2. A hidden identity.
	asGrace.Get(adaSessions).AssertProblemType(identityNotFound)
	asGrace.Get(adaSession).AssertProblemType(identityNotFound)
	asGrace.Delete(adaSession).AssertProblemType(identityNotFound)

	// 3. The session of another identity.
	asGrace.Get(mySessionsPath + "/" + created.ID.String()).AssertProblemType(sessionNotFound)
	asGrace.Delete(mySessionsPath + "/" + created.ID.String()).AssertProblemType(sessionNotFound)

	// 4. A hidden session of a readable identity.
	addPolicy(api, "read-identities", `permit (principal, action == Action::"identity:read", resource);`)
	assert.Empty(t, sessionIDs(asGrace, adaSessions))
	asGrace.Get(adaSession).AssertProblemType(sessionNotFound)
	asGrace.Delete(adaSession).AssertProblemType(sessionNotFound)

	// 5. A readable session.
	addPolicy(api, "read-sessions", `permit (principal, action in [Action::"session:read", Action::"session:readFields"],
		resource) unless { action == Action::"session:read:clientIp" };`)
	listed := asGrace.Get(adaSessions).DecodeCollection[identitySession](http.StatusOK).Data
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID)
	assert.True(t, listed[0].UserAgent.Visible)
	assert.False(t, listed[0].ClientIP.Visible, "the IP address is hidden")
	assert.Equal(t, envelope.Visible([]sessionapi.SessionAction{}), listed[0].AllowedActions)
	asGrace.Delete(adaSession).AssertProblemType(forbidden)
	asAda.Get(currentPath).AssertStatus(http.StatusOK)

	// 6. As admin.
	api.Delete(adaSession).AssertNoContent()
	assertUnauthorized(t, asAda.Get(currentPath))
}

// TestSessions_ExpiredAreMissing checks that a session that has expired, but is still stored, is answered like a
// missing one:
//
//  1. Log in three times as ada. Age the first session past the idle timeout and the second past the maximum age.
//  2. From the third, list her sessions: only the third.
//  3. Get and end the others: 404 session-not-found.
func TestSessions_ExpiredAreMissing(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)
	newAda(api)

	// 1. Log in and age.
	idle, _ := apptest.LogIn(t, api, "ada", adaPassword)
	tooOld, _ := apptest.LogIn(t, api, "ada", adaPassword)
	live, asAda := apptest.LogIn(t, api, "ada", adaPassword)
	_, err := db.ExecContext(t.Context(), `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, idle.ID,
		time.Now().Add(-apptest.DefaultSessionLifetimes.IdleTimeout))
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE sessions SET expires_at = $2 WHERE id = $1`, tooOld.ID, time.Now())
	require.NoError(t, err)

	// 2. List.
	assert.Equal(t, []uuid.UUID{live.ID}, sessionIDs(asAda, mySessionsPath))

	// 3. Get and end.
	for _, id := range []uuid.UUID{idle.ID, tooOld.ID} {
		asAda.Get(mySessionsPath + "/" + id.String()).AssertProblemType(sessionNotFound)
		asAda.Delete(mySessionsPath + "/" + id.String()).AssertProblemType(sessionNotFound)
	}
}

// TestSessions_PoliciesDoNotBlockLogout checks that a policy that forbids everything on sessions governs neither
// logging in nor the current session:
//
//  1. Forbid every action on sessions to everyone.
//  2. Log in as ada: 201.
//  3. List her sessions: empty.
//  4. Get the current session: 200. Log out: 204, and the cookie stops working.
func TestSessions_PoliciesDoNotBlockLogout(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	newAda(api)

	// 1. Forbid.
	addPolicy(api, "no-sessions", `forbid (principal, action, resource is Session);`)

	// 2. Log in.
	created, asAda := apptest.LogIn(t, api, "ada", adaPassword)

	// 3. List.
	assert.Empty(t, sessionIDs(asAda, mySessionsPath))

	// 4. Get the current session and log out.
	assert.Equal(t, created, asAda.Get(currentPath).DecodeResource[session](http.StatusOK))
	asAda.Delete(currentPath).AssertNoContent()
	assertUnauthorized(t, asAda.Get(currentPath))
}

// TestSessions_MCP reviews and ends a session of ada through the session tools, as admin:
//
//  1. Log in as ada.
//  2. List her sessions with session_list: that session alone, as the API lists it, without its token, and without a
//     nextOffset.
//  3. As ada, with an API key, list admin's sessions with session_list: identity_not_found, since she may not read
//     admin.
//  4. End her session with session_delete: an empty output, and her cookie stops working.
//  5. End it again: session_not_found. List her sessions: none.
func TestSessions_MCP(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	mcp := apptest.MCP(t, api)
	ada, adaWithKey := apptest.NewIdentity(api, "ada")
	apptest.SetPassword(api, ada.ID, adaPassword)
	listArgs := `{"identityId":"` + ada.ID.String() + `"}`

	// 1. Log in.
	created, asAda := apptest.LogIn(t, api, "ada", adaPassword)
	sessionArgs := `{"identityId":"` + ada.ID.String() + `","id":"` + created.ID.String() + `"}`

	// 2. List. Decoding fails on a token or its hash in the output, which has no member for them.
	type page struct {
		Items      []identitySession `json:"items"`
		NextOffset *int              `json:"nextOffset"`
	}
	listed := api.Get(sessionsPathOf(ada.ID)).DecodeCollection[identitySession](http.StatusOK).Data
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID)
	assert.Equal(t, page{Items: listed}, mcp.Call("session_list", listArgs).Decode[page]())

	// 3. A hidden identity.
	admin := api.Get("/api/v1/identities/me").DecodeResource[identity](http.StatusOK)
	apptest.MCP(t, adaWithKey).Call("session_list", `{"identityId":"`+admin.ID.String()+`"}`).
		AssertToolError(errIdentityNotFound)

	// 4. End the session.
	mcp.Call("session_delete", sessionArgs).AssertOutput(`{}`)
	assertUnauthorized(t, asAda.Get(currentPath))

	// 5. End and list again.
	mcp.Call("session_delete", sessionArgs).AssertToolError(errSessionNotFound)
	mcp.Call("session_list", listArgs).AssertOutput(`{"items":[]}`)
}
