package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	"pkgsilo/core/openpgp"
	"pkgsilo/core/pagination"
	"pkgsilo/core/secretbox"
	"pkgsilo/feature/signingkey/repository"
	"pkgsilo/feature/signingkey/repository/mocks"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/servicetest"
)

var (
	now     = time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	actor   = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	expires = now.Add(365 * 24 * time.Hour)
	input   = GenerateInput{
		Name:        "releases",
		Description: new("Signs\nreleases"),
		UserID:      UserIDInput{Name: "Releases", Email: new("releases@example.org")},
		ExpiresAt:   &expires,
	}
	// replacement keeps the expiry of stored, so that it changes no key material.
	replacement = SigningKeyReplacement{Name: "nightly", Description: "Signs\nnightlies", ExpiresAt: stored.ExpiresAt}
	patch       = SigningKeyPatch{Name: new("nightly"), Description: new("Signs\nnightlies")}

	// stored is a record as the repository returns it, with a distinct value in every field.
	stored = repository.Record{
		ID:               uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Name:             "public",
		Description:      "Signs\nthe public repositories",
		Fingerprint:      "0123456789ABCDEF0123456789ABCDEF01234567",
		Algorithm:        "rsa4096",
		UserIDs:          []string{"Public <public@example.org>"},
		ExpiresAt:        new(now.Add(24 * time.Hour)),
		Origin:           OriginImported,
		PublicKey:        "-----BEGIN PGP PUBLIC KEY BLOCK-----\n",
		SealedPrivateKey: []byte{1, 2, 3},
		SecretID:         "0123456789abcdef",
		CreatedBy:        uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		UpdatedBy:        uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"),
		CreatedAt:        now.Add(-time.Hour),
		UpdatedAt:        now.Add(-time.Minute),
	}
	// storedKey is stored, translated to the domain model, with every field visible.
	storedKey = SigningKey{
		ID:             stored.ID,
		Name:           authz.Visible("public"),
		Description:    authz.Visible("Signs\nthe public repositories"),
		Fingerprint:    authz.Visible(stored.Fingerprint),
		Algorithm:      authz.Visible("rsa4096"),
		UserIDs:        authz.Visible([]string{"Public <public@example.org>"}),
		ExpiresAt:      authz.Visible(stored.ExpiresAt),
		Origin:         authz.Visible(OriginImported),
		PublicKey:      authz.Visible(stored.PublicKey),
		CreatedBy:      authz.Visible(stored.CreatedBy),
		UpdatedBy:      authz.Visible(stored.UpdatedBy),
		CreatedAt:      authz.Visible(stored.CreatedAt),
		UpdatedAt:      authz.Visible(stored.UpdatedAt),
		AllowedActions: authz.AllowedActions(actions.Allowable()),
	}
	// storedResource is stored as a resource of decisions.
	storedResource = authz.Resource{Type: "SigningKey", ID: stored.ID}

	createName        = authz.NewAction("signingkey:create:name", "signingkey:create")
	createDescription = authz.NewAction("signingkey:create:description", "signingkey:create")
	createUserIDs     = authz.NewAction("signingkey:create:userIds", "signingkey:create")
	createExpiresAt   = authz.NewAction("signingkey:create:expiresAt", "signingkey:create")
	updateName        = authz.NewAction("signingkey:update:name", "signingkey:update")
	updateDescription = authz.NewAction("signingkey:update:description", "signingkey:update")
	updateExpiresAt   = authz.NewAction("signingkey:update:expiresAt", "signingkey:update")
	readName          = authz.NewAction("signingkey:read:name", "read", "signingkey:readFields")
	createActions     = []authz.Action{createName, createDescription, createUserIDs, createExpiresAt}

	errDB = errors.New("connection refused")
)

// fixture returns the armored text of a committed fixture key of core/openpgp, such as rsa2048.asc.
func fixture(t *testing.T, name string) []byte {
	t.Helper()

	armored, err := os.ReadFile(filepath.Join("..", "..", "..", "core", "openpgp", "testdata", name))
	require.NoError(t, err)

	return armored
}

// realKeys are core/openpgp's Keys, which the mock of Keys parses with.
var realKeys = openpgp.NewKeys(tracenoop.NewTracerProvider())

// fixtureKey returns the committed RSA-2048 key of core/openpgp's fixtures, parsed, so that no test spends
// seconds on generating an RSA-4096 key.
func fixtureKey(t *testing.T) *openpgp.Key {
	t.Helper()

	key, err := realKeys.Parse(t.Context(), fixture(t, "rsa2048.asc"), nil)
	require.NoError(t, err)

	return key
}

// expectParse makes the mock of Keys parse with core/openpgp, which takes no time, unlike generating.
func expectParse(keys *MockKeys) {
	keys.EXPECT().Parse(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(realKeys.Parse)
}

// testService is a service under test with its mocks.
type testService struct {
	*signingKeyService

	repo *mocks.MockRepository
	keys *MockKeys
	box  *secretbox.Box
}

// newTestService returns a service that may do everything, on a mock repository and Keys.
func newTestService(t *testing.T) testService {
	t.Helper()

	return newTestServiceWith(t, authz.AllowAll())
}

// newTestServiceWith returns a service that asks authorizer, on a mock repository and Keys, which fail a
// test that they aren't expected to be called in, and a real secret box.
func newTestServiceWith(t *testing.T, authorizer authz.Authorizer) testService {
	t.Helper()

	repo := mocks.NewMockRepository(t)
	keys := NewMockKeys(t)
	box, err := secretbox.New([]byte("0123456789abcdef0123456789abcdef"), tracenoop.NewTracerProvider())
	require.NoError(t, err)

	return testService{
		signingKeyService: newSigningKeyService(repo, keys, box, authorizer, loggertest.Discard(),
			func() time.Time { return now }),
		repo: repo, keys: keys, box: box,
	}
}

// newDeciding returns an authorizer that answers actor's requests with a mock decider.
func newDeciding(t *testing.T) (*authzmocks.MockAuthorizer, *authzmocks.MockDecider) {
	t.Helper()

	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)

	return authorizer, decider
}

// expectReadable makes the repository return stored and the decider allow reading it.
func expectReadable(repo *mocks.MockRepository, decider *authzmocks.MockDecider) {
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
}

// expectAllowed makes the repository return stored and the decider allow reading it and the action on it.
func expectAllowed(repo *mocks.MockRepository, decider *authzmocks.MockDecider, action authz.Action) {
	expectReadable(repo, decider)
	decider.EXPECT().Can(action, storedResource).Return(true, nil)
}

// isReadField reports whether the action is one of reading a field of a signing key.
func isReadField(action authz.Action) bool {
	return slices.ContainsFunc(actions.ReadFields().Actions(), func(a authz.Action) bool {
		return assert.ObjectsAreEqual(a, action)
	})
}

// newRecords returns stored records with the given IDs' last bytes, in order, each named after its byte.
func newRecords(lastBytes ...byte) []repository.Record {
	recs := make([]repository.Record, len(lastBytes))
	for i, lastByte := range lastBytes {
		recs[i] = stored
		recs[i].ID = uuid.UUID{15: lastByte}
		recs[i].Name = fmt.Sprintf("key-%d", lastByte)
	}

	return recs
}

// idsOf returns the IDs' last bytes of the signing keys, in order.
func idsOf(keys []SigningKey) []byte {
	ids := make([]byte, len(keys))
	for i, key := range keys {
		ids[i] = key.ID[15]
	}

	return ids
}

func TestActions(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{
		"signingkey:delete", "signingkey:update:name", "signingkey:update:description",
		"signingkey:update:expiresAt", "signingkey:export", "signingkey:use",
	}, actions.Allowable())
	assert.Equal(t, []string{"name", "description", "userIds", "expiresAt"}, actions.CreateFields().Fields())
	assert.Equal(t, []string{"name", "description", "expiresAt"}, actions.UpdateFields().Fields())
	assert.Equal(t, []string{
		"name", "description", "fingerprint", "algorithm", "userIds", "expiresAt", "origin", "publicKey",
		"createdBy", "updatedBy", "createdAt", "updatedAt",
	}, actions.ReadFields().Fields())
	// Reading everything never exports the private key or uses the key.
	assert.Equal(t, authz.NewAction("signingkey:export"), actionExport)
	assert.Equal(t, authz.NewAction("signingkey:use"), actionUse)
}

func TestRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		rules   []validation.Rule
		value   any
		wantErr bool
	}{
		{name: "name", rules: NameRules, value: "team-a.releases_v2"},
		{name: "name longest", rules: NameRules, value: string(slices.Repeat([]byte("a"), MaxNameLength))},
		{name: "name empty", rules: NameRules, value: "", wantErr: true},
		{name: "name too long", rules: NameRules, value: string(slices.Repeat([]byte("a"), MaxNameLength+1)), wantErr: true},
		{name: "name upper case", rules: NameRules, value: "Releases", wantErr: true},
		{name: "name double separator", rules: NameRules, value: "team--a", wantErr: true},
		{name: "description", rules: DescriptionRules, value: "# Releases\r\n\n* of `main`"},
		{name: "description empty", rules: DescriptionRules, value: ""},
		{name: "description NUL", rules: DescriptionRules, value: "Releases\x00", wantErr: true},
		{name: "user name", rules: UserNameRules, value: "Ada Lovelace, née Byron 🙂"},
		{name: "user name longest", rules: UserNameRules, value: string(slices.Repeat([]rune("ä"), MaxUserNameLength))},
		{name: "user name empty", rules: UserNameRules, value: "", wantErr: true},
		{name: "user name blank", rules: UserNameRules, value: "  ", wantErr: true},
		{
			name: "user name too long", rules: UserNameRules,
			value: string(slices.Repeat([]rune("ä"), MaxUserNameLength+1)), wantErr: true,
		},
		{name: "user name line break", rules: UserNameRules, value: "Ada\nLovelace", wantErr: true},
		{name: "user name angle bracket", rules: UserNameRules, value: "Ada <ada@example.org>", wantErr: true},
		{name: "user name parenthesis", rules: UserNameRules, value: "Ada (releases)", wantErr: true},
		{name: "user email", rules: UserEmailRules, value: "releases@example.org"},
		{name: "user email pointer", rules: UserEmailRules, value: new("releases"), wantErr: true},
		{name: "user email empty", rules: UserEmailRules, value: "", wantErr: true},
		{name: "user email no at", rules: UserEmailRules, value: "releases", wantErr: true},
		{name: "user email with name", rules: UserEmailRules, value: "Ada <ada@example.org>", wantErr: true},
		{
			name: "user email too long", rules: UserEmailRules,
			value: string(slices.Repeat([]byte("a"), MaxUserEmailLength)) + "@example.org", wantErr: true,
		},
		{name: "expiry in the future", rules: ExpiresAtRules, value: time.Now().Add(time.Hour)},
		{name: "expiry in the past", rules: ExpiresAtRules, value: time.Now().Add(-time.Hour), wantErr: true},
		{name: "expiry zero", rules: ExpiresAtRules, value: time.Time{}, wantErr: true},
		{name: "expiry pointer", rules: ExpiresAtRules, value: new(time.Now().Add(time.Hour))},
		{name: "expiry pointer in the past", rules: ExpiresAtRules, value: new(time.Now().Add(-time.Hour)), wantErr: true},
		{name: "expiry never", rules: ExpiresAtRules, value: (*time.Time)(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validation.Validate(tt.value, tt.rules...)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestSigningKeyService_Generate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		in              GenerateInput
		wantParams      openpgp.GenerateParams
		wantDescription string
	}{
		{
			name: "all", in: input,
			wantParams: openpgp.GenerateParams{
				Name: "Releases", Email: "releases@example.org", ExpiresAt: &expires,
			},
			wantDescription: "Signs\nreleases",
		},
		{
			name: "only required", in: GenerateInput{Name: "releases", UserID: UserIDInput{Name: "Releases"}},
			wantParams: openpgp.GenerateParams{Name: "Releases"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := newTestService(t)
			logger, logs := loggertest.NewJSON()
			svc.logger = logger
			key := fixtureKey(t)
			svc.keys.EXPECT().Generate(mock.Anything, tt.wantParams).Return(key, nil)
			var inserted repository.Record
			svc.repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)

			got, err := svc.Generate(t.Context(), actor, tt.in)
			require.NoError(t, err)

			assert.Equal(t, byte(4), inserted.ID[6]>>4, "ID must be a version 4 UUID")
			publicKey, err := key.PublicKey()
			require.NoError(t, err)
			assert.Equal(t, repository.Record{
				ID:               inserted.ID,
				Name:             "releases",
				Description:      tt.wantDescription,
				Fingerprint:      key.Fingerprint(),
				Algorithm:        "rsa2048",
				UserIDs:          key.UserIDs(),
				ExpiresAt:        key.ExpiresAt(),
				Origin:           OriginGenerated,
				PublicKey:        string(publicKey),
				SealedPrivateKey: inserted.SealedPrivateKey,
				SecretID:         svc.box.ID(),
				CreatedBy:        actor,
				UpdatedBy:        actor,
				CreatedAt:        now,
				UpdatedAt:        now,
			}, inserted)
			// The private key is sealed, bound to the row's ID.
			privateKey, err := key.PrivateKey()
			require.NoError(t, err)
			assert.NotContains(t, string(inserted.SealedPrivateKey), "PRIVATE KEY")
			opened, err := svc.box.Open(t.Context(), inserted.SealedPrivateKey, inserted.ID[:])
			require.NoError(t, err)
			assert.Equal(t, string(privateKey), string(opened))
			_, err = svc.box.Open(t.Context(), inserted.SealedPrivateKey, stored.ID[:])
			require.ErrorIs(t, err, secretbox.ErrOpen, "the private key must open only in its own row")
			// The key as stored is returned, not the one sent to the repository.
			assert.Equal(t, storedKey, got)

			entries := loggertest.Entries(t, logs)
			require.Len(t, entries, 1)
			assert.Equal(t, "INFO", entries[0]["level"])
			assert.Equal(t, "generated signing key", entries[0]["msg"])
			assert.Equal(t, actor.String(), entries[0]["identity_id"])
			assert.Equal(t, stored.ID.String(), entries[0]["signing_key_id"])
			assert.Equal(t, stored.Fingerprint, entries[0]["fingerprint"])
		})
	}
}

func TestSigningKeyService_Generate_GeneratesUniqueIDs(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	svc.keys.EXPECT().Generate(mock.Anything, mock.Anything).Return(fixtureKey(t), nil)
	ids := map[uuid.UUID]bool{}
	svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, rec repository.Record) (repository.Record, error) {
			ids[rec.ID] = true
			return rec, nil
		},
	).Times(2)

	for range 2 {
		_, err := svc.Generate(t.Context(), actor, input)
		require.NoError(t, err)
	}

	assert.Len(t, ids, 2)
}

// TestSigningKeyService_Generate_KeyErrors checks that the generator's refusals of the input are domain errors
// that keep their reason, and that nothing is stored.
func TestSigningKeyService_Generate_KeyErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		keyErr   error
		wantErr  error
		wantText string
	}{
		{
			name: "user ID", keyErr: fmt.Errorf("%w: the name is empty", openpgp.ErrInvalidUserID),
			wantErr: ErrInvalidUserID, wantText: "the name is empty",
		},
		{
			name: "expiry", keyErr: fmt.Errorf("%w: the expiry isn't in the future", openpgp.ErrInvalidExpiry),
			wantErr: ErrInvalidExpiry, wantText: "the expiry isn't in the future",
		},
		{name: "unexpected", keyErr: assert.AnError, wantErr: assert.AnError, wantText: assert.AnError.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The repository mock fails the test if anything is stored.
			svc := newTestService(t)
			svc.keys.EXPECT().Generate(mock.Anything, mock.Anything).Return(nil, tt.keyErr)

			_, err := svc.Generate(t.Context(), actor, input)

			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, tt.wantText)
		})
	}
}

// TestSigningKeyService_Generate_ChecksFields checks that generating needs the action of each field that the
// input sets, on the key to be created, and that a denial generates and stores nothing.
func TestSigningKeyService_Generate_ChecksFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		in         GenerateInput
		denied     []authz.Action
		wantChecks []authz.Action
		wantDenied []string
	}{
		{name: "all allowed", in: input, wantChecks: createActions},
		{
			name: "only required", in: GenerateInput{Name: "releases", UserID: UserIDInput{Name: "Releases"}},
			denied:     []authz.Action{createDescription, createExpiresAt},
			wantChecks: []authz.Action{createName, createUserIDs},
		},
		{
			name: "name denied", in: input, denied: []authz.Action{createName},
			wantChecks: createActions, wantDenied: []string{"name"},
		},
		{
			name: "user IDs denied", in: input, denied: []authz.Action{createUserIDs},
			wantChecks: createActions, wantDenied: []string{"userIds"},
		},
		{
			name: "expiry denied", in: input, denied: []authz.Action{createExpiresAt, createDescription},
			wantChecks: createActions, wantDenied: []string{"description", "expiresAt"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			var checks []authz.Action
			var checked []authz.Resource
			for _, action := range createActions {
				decider.EXPECT().Can(action, mock.Anything).RunAndReturn(
					func(action authz.Action, resource authz.Resource) (bool, error) {
						checks = append(checks, action)
						checked = append(checked, resource)
						return !slices.ContainsFunc(tt.denied, func(a authz.Action) bool {
							return assert.ObjectsAreEqual(a, action)
						}), nil
					},
				).Maybe()
			}
			var inserted repository.Record
			if tt.wantDenied == nil {
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil)
				decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(false, nil)
				svc.keys.EXPECT().Generate(mock.Anything, mock.Anything).Return(fixtureKey(t), nil)
				svc.repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
			}

			_, err := svc.Generate(t.Context(), actor, tt.in)

			assert.Equal(t, tt.wantChecks, checks)
			if tt.wantDenied == nil {
				require.NoError(t, err)
				for _, resource := range checked {
					assert.Equal(t, authz.Resource{Type: "SigningKey", ID: inserted.ID}, resource,
						"the checks must be on the key to be created")
				}
				return
			}
			// The mocks fail the test if a key is generated or stored.
			var denied *authz.FieldsDeniedError
			require.ErrorAs(t, err, &denied)
			assert.Equal(t, tt.wantDenied, denied.Fields)
		})
	}
}

// TestSigningKeyService_Generate_ReadableFields checks that the new key is returned with the fields that the
// actor may read and the actions that it may do, and with only its ID if it may not read the key.
func TestSigningKeyService_Generate_ReadableFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		canRead  bool
		readable []string
		allowed  []string
		want     SigningKey
	}{
		{
			name: "all", canRead: true, readable: actions.ReadFields().Fields(), allowed: actions.Allowable(),
			want: storedKey,
		},
		{
			name: "some", canRead: true, readable: []string{"fingerprint"}, allowed: []string{"signingkey:use"},
			want: SigningKey{
				ID: stored.ID, Fingerprint: authz.Visible(stored.Fingerprint),
				AllowedActions: authz.AllowedActions{"signingkey:use"},
			},
		},
		{name: "unreadable key", canRead: false, want: SigningKey{ID: stored.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			for _, action := range createActions {
				decider.EXPECT().Can(action, mock.Anything).Return(true, nil).Once()
			}
			decider.EXPECT().Can(actions.Read(), mock.Anything).Return(tt.canRead, nil).Once()
			if tt.canRead {
				for i, action := range actions.ReadFields().Actions() {
					decider.EXPECT().Can(action, mock.Anything).
						Return(slices.Contains(tt.readable, actions.ReadFields().Fields()[i]), nil).Once()
				}
				servicetest.ExpectAllowedActions(decider, actions, mock.Anything, tt.allowed...)
			}
			svc.keys.EXPECT().Generate(mock.Anything, mock.Anything).Return(fixtureKey(t), nil)
			svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, nil)

			got, err := svc.Generate(t.Context(), actor, input)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

// importInput imports the passphrase-protected fixture key.
func importInput(t *testing.T) ImportInput {
	t.Helper()

	return ImportInput{
		Name:        "releases",
		Description: new("Signs\nreleases"),
		PrivateKey:  fixture(t, "passphrase.asc"),
		Passphrase:  []byte("correct horse battery staple"),
	}
}

func TestSigningKeyService_Import(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		in              ImportInput
		wantDescription string
	}{
		{name: "with a passphrase", in: importInput(t), wantDescription: "Signs\nreleases"},
		{
			name: "only required", in: ImportInput{Name: "releases", PrivateKey: fixture(t, "rsa4096-subkey.asc")},
		},
		// An expired key is imported, so that its expiry can be extended.
		{name: "expired", in: ImportInput{Name: "releases", PrivateKey: fixture(t, "expired.asc")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := newTestService(t)
			logger, logs := loggertest.NewJSON()
			svc.logger = logger
			expectParse(svc.keys)
			var inserted repository.Record
			svc.repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
			passphrase := slices.Clone(tt.in.Passphrase)

			got, err := svc.Import(t.Context(), actor, tt.in)
			require.NoError(t, err)

			key, err := realKeys.Parse(t.Context(), tt.in.PrivateKey, passphrase)
			require.NoError(t, err)
			assert.Equal(t, byte(4), inserted.ID[6]>>4, "ID must be a version 4 UUID")
			publicKey, err := key.PublicKey()
			require.NoError(t, err)
			assert.Equal(t, repository.Record{
				ID:               inserted.ID,
				Name:             "releases",
				Description:      tt.wantDescription,
				Fingerprint:      key.Fingerprint(),
				Algorithm:        key.Algorithm(),
				UserIDs:          key.UserIDs(),
				ExpiresAt:        key.ExpiresAt(),
				Origin:           OriginImported,
				PublicKey:        string(publicKey),
				SealedPrivateKey: inserted.SealedPrivateKey,
				SecretID:         svc.box.ID(),
				CreatedBy:        actor,
				UpdatedBy:        actor,
				CreatedAt:        now,
				UpdatedAt:        now,
			}, inserted)
			// The private key is sealed unencrypted, bound to the row's ID, and parses without the passphrase.
			opened, err := svc.box.Open(t.Context(), inserted.SealedPrivateKey, inserted.ID[:])
			require.NoError(t, err)
			privateKey, err := key.PrivateKey()
			require.NoError(t, err)
			assert.Equal(t, string(privateKey), string(opened))
			reopened, err := realKeys.Parse(t.Context(), opened, nil)
			require.NoError(t, err)
			assert.Equal(t, key.Fingerprint(), reopened.Fingerprint())
			assert.Equal(t, key.UserIDs(), reopened.UserIDs())
			// The passphrase is used once, and gone from memory after.
			assert.Zero(t, bytes.Count(tt.in.Passphrase, []byte{0})-len(tt.in.Passphrase))
			// The key as stored is returned, not the one sent to the repository.
			assert.Equal(t, storedKey, got)

			entries := loggertest.Entries(t, logs)
			require.Len(t, entries, 1)
			assert.Equal(t, "INFO", entries[0]["level"])
			assert.Equal(t, "imported signing key", entries[0]["msg"])
			assert.Equal(t, actor.String(), entries[0]["identity_id"])
			assert.Equal(t, stored.ID.String(), entries[0]["signing_key_id"])
			assert.Equal(t, stored.Fingerprint, entries[0]["fingerprint"])
			if len(passphrase) > 0 {
				assert.NotContains(t, logs.String(), string(passphrase))
			}
		})
	}
}

// TestSigningKeyService_Import_InvalidKeys checks that every key that can't sign repositories is an
// *InvalidSigningKeyError whose reason says why, and that nothing is stored.
func TestSigningKeyService_Import_InvalidKeys(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		file       string
		passphrase string
		wantReason string
	}{
		"not armored": {file: "", wantReason: "no armored OpenPGP block"},
		"two keys":    {file: "two-keys.asc", wantReason: "more than one key"},
		"v6":          {file: "v6.asc", wantReason: "v6 key"},
		"public only": {file: "public-only.asc", wantReason: "a private key is needed"},
		"revoked":     {file: "revoked.asc", wantReason: "revoked"},
		"DSA":         {file: "dsa.asc", wantReason: "dsa"},
		"NIST P-256":  {file: "p256.asc", wantReason: "ecdsa-p256"},
		// GnuPG makes Ed448 keys as v5 keys.
		"Ed448":              {file: "ed448.asc", wantReason: "v5 key"},
		"missing passphrase": {file: "passphrase.asc", wantReason: "none was given"},
		"wrong passphrase":   {file: "passphrase.asc", passphrase: "wrong", wantReason: "doesn't decrypt"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The repository mock fails the test if anything is stored.
			svc := newTestService(t)
			expectParse(svc.keys)
			in := ImportInput{Name: "releases", PrivateKey: []byte("not a key"), Passphrase: []byte(tt.passphrase)}
			if tt.file != "" {
				in.PrivateKey = fixture(t, tt.file)
			}

			_, err := svc.Import(t.Context(), actor, in)

			require.ErrorIs(t, err, ErrInvalidSigningKey)
			invalid, ok := errors.AsType[*InvalidSigningKeyError](err)
			require.True(t, ok, "the error must be an *InvalidSigningKeyError")
			assert.Contains(t, invalid.Reason, tt.wantReason)
			assert.NotErrorIs(t, err, openpgp.ErrInvalid, "core/openpgp's errors must be translated")
		})
	}
}

// TestSigningKeyService_Import_UnexpectedParseError checks that a parser failure that isn't about the key stays
// an unexpected error.
func TestSigningKeyService_Import_UnexpectedParseError(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	svc.keys.EXPECT().Parse(mock.Anything, mock.Anything, mock.Anything).Return(nil, assert.AnError)

	_, err := svc.Import(t.Context(), actor, importInput(t))

	require.ErrorIs(t, err, assert.AnError)
	assert.NotErrorIs(t, err, ErrInvalidSigningKey)
}

// TestSigningKeyService_Import_ChecksFields checks that importing needs the create action of each field that the
// input sets, on the key to be created, and that a denial parses and stores nothing.
func TestSigningKeyService_Import_ChecksFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		in         ImportInput
		denied     []authz.Action
		wantChecks []authz.Action
		wantDenied []string
	}{
		{name: "all allowed", in: importInput(t), wantChecks: []authz.Action{createName, createDescription}},
		{
			name: "only required", in: ImportInput{Name: "releases", PrivateKey: fixture(t, "rsa2048.asc")},
			denied: []authz.Action{createDescription}, wantChecks: []authz.Action{createName},
		},
		{
			name: "name denied", in: importInput(t), denied: []authz.Action{createName},
			wantChecks: []authz.Action{createName, createDescription}, wantDenied: []string{"name"},
		},
		{
			name: "description denied", in: importInput(t), denied: []authz.Action{createDescription},
			wantChecks: []authz.Action{createName, createDescription}, wantDenied: []string{"description"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			var checks []authz.Action
			var checked []authz.Resource
			for _, action := range createActions {
				decider.EXPECT().Can(action, mock.Anything).RunAndReturn(
					func(action authz.Action, resource authz.Resource) (bool, error) {
						checks = append(checks, action)
						checked = append(checked, resource)
						return !slices.ContainsFunc(tt.denied, func(a authz.Action) bool {
							return assert.ObjectsAreEqual(a, action)
						}), nil
					},
				).Maybe()
			}
			var inserted repository.Record
			if tt.wantDenied == nil {
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil)
				decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(false, nil)
				expectParse(svc.keys)
				svc.repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
			}

			_, err := svc.Import(t.Context(), actor, tt.in)

			assert.Equal(t, tt.wantChecks, checks)
			if tt.wantDenied == nil {
				require.NoError(t, err)
				for _, resource := range checked {
					assert.Equal(t, authz.Resource{Type: "SigningKey", ID: inserted.ID}, resource,
						"the checks must be on the key to be created")
				}
				return
			}
			// The mocks fail the test if a key is parsed or stored.
			var denied *authz.FieldsDeniedError
			require.ErrorAs(t, err, &denied)
			assert.Equal(t, tt.wantDenied, denied.Fields)
		})
	}
}

// TestSigningKeyService_Import_ReadableFields checks that the imported key is returned with only its ID if the
// actor may not read it.
func TestSigningKeyService_Import_ReadableFields(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	decider.EXPECT().Can(createName, mock.Anything).Return(true, nil).Once()
	decider.EXPECT().Can(createDescription, mock.Anything).Return(true, nil).Once()
	decider.EXPECT().Can(actions.Read(), mock.Anything).Return(false, nil).Once()
	expectParse(svc.keys)
	svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, nil)

	got, err := svc.Import(t.Context(), actor, importInput(t))
	require.NoError(t, err)

	assert.Equal(t, SigningKey{ID: stored.ID}, got)
}

func TestSigningKeyService_Get(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, actions.ReadFields().Fields()...)
	servicetest.ExpectAllowedActions(decider, actions, storedResource, actions.Allowable()...)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, storedKey, got)
}

// TestSigningKeyService_Get_HiddenFields checks that only the fields that the actor may read are visible, and
// the ID always, and that only the actions that it may do are allowed.
func TestSigningKeyService_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name", "publicKey")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "signingkey:use", "signingkey:export")

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, SigningKey{
		ID:             stored.ID,
		Name:           authz.Visible("public"),
		PublicKey:      authz.Visible(stored.PublicKey),
		AllowedActions: authz.AllowedActions{"signingkey:export", "signingkey:use"},
	}, got)
}

// TestSigningKeyService_Get_NeverExpires checks that a key without an expiry has a visible nil one.
func TestSigningKeyService_Get_NeverExpires(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	rec := stored
	rec.ExpiresAt = nil
	svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	expiresAt, visible := got.ExpiresAt.Get()
	assert.True(t, visible)
	assert.Nil(t, expiresAt)
}

func TestSigningKeyService_List_Pages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		offset, limit int
		wantIDs       []byte
		wantHasMore   bool
	}{
		{name: "first page", offset: 0, limit: 2, wantIDs: []byte{2, 4}, wantHasMore: true},
		{name: "full last page, with hidden rows after it", offset: 2, limit: 2, wantIDs: []byte{6, 8}},
		{name: "short last page", offset: 3, limit: 2, wantIDs: []byte{8}},
		{name: "past the end", offset: 4, limit: 2, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3, 4, 5, 6, 7, 8, 9), nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					assert.Equal(t, "SigningKey", resource.Type)
					return resource.ID[15]%2 == 0, nil
				},
			).Times(9)
			fieldChecks := map[byte]int{}
			decider.EXPECT().Can(mock.MatchedBy(isReadField), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					fieldChecks[resource.ID[15]]++
					return true, nil
				},
			).Maybe()
			hints := map[byte]int{}
			decider.EXPECT().Hint(mock.Anything, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					hints[resource.ID[15]]++
					return true, nil
				},
			).Maybe()

			got, err := svc.List(t.Context(), actor, ListFilter{}, tt.offset, tt.limit)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, idsOf(got.Items))
			assert.Equal(t, tt.wantHasMore, got.HasMore)
			wantFieldChecks, wantHints := map[byte]int{}, map[byte]int{}
			for _, id := range tt.wantIDs {
				wantFieldChecks[id] = len(actions.ReadFields().Fields())
				wantHints[id] = len(actions.Allowable())
			}
			assert.Equal(t, wantFieldChecks, fieldChecks, "the fields of the rows on the page must be checked, and only those")
			assert.Equal(t, wantHints, hints, "the actions of the rows on the page must be checked, and only those")
		})
	}
}

func TestSigningKeyService_List_TranslatesRecords(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	svc.repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[SigningKey]{Items: []SigningKey{storedKey}}, got)
}

func TestSigningKeyService_List_Empty(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	svc.repo.EXPECT().ListAll(mock.Anything).Return(nil, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

// TestSigningKeyService_List_Name checks that the name filter keeps only the key with the name, and only if the
// actor may read both the key and its name. It checks the name of every readable key, so that the time it takes
// doesn't reveal whether the name exists.
func TestSigningKeyService_List_Name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                   string
		filter                 string
		readable, nameReadable []byte
		wantIDs                []byte
	}{
		{name: "match", filter: "key-4", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 4, 6}, wantIDs: []byte{4}},
		{name: "no match", filter: "key-9", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{
			name: "hidden key", filter: "key-3",
			readable: []byte{2, 4, 6}, nameReadable: []byte{2, 3, 4, 6}, wantIDs: []byte{},
		},
		{name: "hidden name", filter: "key-4", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 6}, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3, 4, 5, 6, 7), nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					return slices.Contains(tt.readable, resource.ID[15]), nil
				},
			).Times(7)
			var nameChecks []byte
			decider.EXPECT().Can(readName, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					nameChecks = append(nameChecks, resource.ID[15])
					return slices.Contains(tt.nameReadable, resource.ID[15]), nil
				},
			)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			got, err := svc.List(t.Context(), actor, ListFilter{Name: &tt.filter}, 0, 5)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, idsOf(got.Items))
			assert.False(t, got.HasMore)
			// The name of every readable key is checked once by the filter, and again for the row on the page.
			assert.Equal(t, slices.Concat(tt.readable, tt.wantIDs), nameChecks)
		})
	}
}

func TestSigningKeyService_Replace(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(updateName, storedResource).Return(true, nil)
	decider.EXPECT().Can(updateDescription, storedResource).Return(true, nil)
	decider.EXPECT().Can(updateExpiresAt, storedResource).Return(true, nil)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "signingkey:delete")
	// The expiry is the stored one, so the key isn't opened, and its material is kept.
	svc.repo.EXPECT().Update(mock.Anything, repository.Update{
		ID: stored.ID, Name: "nightly", Description: "Signs\nnightlies", UpdatedBy: actor, UpdatedAt: now,
	}).Return(repository.Written{Record: stored}, nil)

	got, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
	require.NoError(t, err)

	// The response to a write is masked like a read, with the actions as they were before it.
	assert.Equal(t, SigningKey{
		ID: stored.ID, Name: authz.Visible("public"), AllowedActions: authz.AllowedActions{"signingkey:delete"},
	}, got)
}

// TestSigningKeyService_Replace_FieldsDenied checks that replacing needs every update action, even for a value
// that doesn't change, and that a denial writes nothing.
func TestSigningKeyService_Replace_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The repository mock fails the test on a write.
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(updateName, storedResource).Return(false, nil)
	decider.EXPECT().Can(updateDescription, storedResource).Return(true, nil)
	decider.EXPECT().Can(updateExpiresAt, storedResource).Return(false, nil)

	_, err := svc.Replace(t.Context(), actor, stored.ID, SigningKeyReplacement{Name: stored.Name})

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"name", "expiresAt"}, denied.Fields)
}

func TestSigningKeyService_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		patch      SigningKeyPatch
		wantChecks []authz.Action
	}{
		{name: "both", patch: patch, wantChecks: []authz.Action{updateName, updateDescription}},
		{name: "name", patch: SigningKeyPatch{Name: new("nightly")}, wantChecks: []authz.Action{updateName}},
		{
			name: "description", patch: SigningKeyPatch{Description: new("")},
			wantChecks: []authz.Action{updateDescription},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			expectReadable(svc.repo, decider)
			for _, action := range tt.wantChecks {
				decider.EXPECT().Can(action, storedResource).Return(true, nil).Once()
			}
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, actions.ReadFields().Fields()...)
			servicetest.ExpectAllowedActions(decider, actions, storedResource, actions.Allowable()...)
			svc.repo.EXPECT().Patch(mock.Anything, repository.Patch{
				ID: stored.ID, Name: tt.patch.Name, Description: tt.patch.Description, UpdatedBy: actor, UpdatedAt: now,
			}).Return(repository.Written{Record: stored}, nil)

			got, err := svc.Patch(t.Context(), actor, stored.ID, tt.patch)
			require.NoError(t, err)

			assert.Equal(t, storedKey, got)
		})
	}
}

// replacing returns rec as a write that replaced the name and the description of old returns it.
func replacing(rec, old repository.Record) repository.Written {
	return repository.Written{Record: rec, OldName: old.Name, OldDescription: old.Description}
}

// TestSigningKeyService_LogsChanges checks that a changed name or description logs one line, and a write that changes
// neither logs none. What counts is what the write replaced, and not what the service read before, which another actor
// may have changed since.
func TestSigningKeyService_LogsChanges(t *testing.T) {
	t.Parallel()
	renamed, described := stored, stored
	renamed.Name = "nightly"
	described.Description = "Signs\nnightlies"
	tests := []struct {
		name     string
		written  repository.Written
		writeErr error
		wantName string
	}{
		{name: "name", written: replacing(renamed, stored), wantName: "nightly"},
		{name: "description", written: replacing(described, stored), wantName: "public"},
		{name: "unchanged", written: replacing(stored, stored)},
		{name: "changed by another", written: replacing(renamed, renamed)},
		{name: "reverts another's change", written: replacing(stored, renamed), wantName: "public"},
		{name: "fails", writeErr: errDB},
	}
	for _, tt := range tests {
		for _, method := range []string{"replace", "patch"} {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				svc := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)

				var err error
				if method == "replace" {
					svc.repo.EXPECT().Update(mock.Anything, mock.Anything).Return(tt.written, tt.writeErr)
					_, err = svc.Replace(t.Context(), actor, stored.ID, replacement)
				} else {
					svc.repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(tt.written, tt.writeErr)
					_, err = svc.Patch(t.Context(), actor, stored.ID, patch)
				}
				require.ErrorIs(t, err, tt.writeErr)

				if tt.wantName == "" {
					assert.Empty(t, logs.String())
					return
				}
				assert.Equal(t, []map[string]any{{
					"level": "INFO", "msg": "changed signing key", "identity_id": actor.String(),
					"signing_key_id": stored.ID.String(), "fingerprint": stored.Fingerprint, "name": tt.wantName,
				}}, loggertest.Untimed(t, logs))
			})
		}
	}
}

// TestSigningKeyService_Patch_Empty checks that a patch that sets no field writes nothing and returns the key.
func TestSigningKeyService_Patch_Empty(t *testing.T) {
	t.Parallel()
	// The repository mock fails the test on a write.
	svc := newTestService(t)
	svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)

	got, err := svc.Patch(t.Context(), actor, stored.ID, SigningKeyPatch{})
	require.NoError(t, err)

	assert.Equal(t, storedKey, got)
}

func TestSigningKeyService_Patch_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The repository mock fails the test on a write.
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(updateName, storedResource).Return(false, nil)

	_, err := svc.Patch(t.Context(), actor, stored.ID, SigningKeyPatch{Name: new("nightly")})

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"name"}, denied.Fields)
}

func TestSigningKeyService_Delete(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	expectAllowed(svc.repo, decider, actions.Delete())
	svc.repo.EXPECT().Delete(mock.Anything, stored.ID).Return(nil)

	require.NoError(t, svc.Delete(t.Context(), actor, stored.ID))

	entries := loggertest.Entries(t, logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "INFO", entries[0]["level"])
	assert.Equal(t, "deleted signing key", entries[0]["msg"])
	assert.Equal(t, actor.String(), entries[0]["identity_id"])
	assert.Equal(t, stored.ID.String(), entries[0]["signing_key_id"])
	assert.Equal(t, stored.Fingerprint, entries[0]["fingerprint"])
}

// sealedRecord returns stored with the private key of the fixture key sealed by the box of svc, as the service
// seals it, and that private key.
func sealedRecord(t *testing.T, svc testService) (rec repository.Record, privateKey []byte) {
	t.Helper()

	privateKey, err := fixtureKey(t).PrivateKey()
	require.NoError(t, err)

	return sealed(t, svc, privateKey), privateKey
}

// sealed returns stored with privateKey sealed by the box of svc, as the service seals it.
func sealed(t *testing.T, svc testService, privateKey []byte) repository.Record {
	t.Helper()

	rec := stored
	rec.SealedPrivateKey = svc.box.Seal(t.Context(), privateKey, stored.ID[:])

	return rec
}

// withKey returns rec with the key material of key, or as it is for nil.
func withKey(rec repository.Record, key *repository.KeyMaterial) repository.Record {
	if key == nil {
		return rec
	}
	rec.ExpiresAt, rec.PublicKey = key.ExpiresAt, key.PublicKey
	rec.SealedPrivateKey, rec.SecretID = key.SealedPrivateKey, key.SecretID

	return rec
}

// changeExpiry returns a call of Replace or Patch, by its method's name, that changes the expiry of stored to
// expiresAt, nil for never, and keeps its name and description. It makes the repository return the record that it
// writes, with written set to the key material written.
func changeExpiry(
	t *testing.T, method string, expiresAt *time.Time, written **repository.KeyMaterial,
) func(svc testService, rec repository.Record) (SigningKey, error) {
	t.Helper()

	return func(svc testService, rec repository.Record) (SigningKey, error) {
		if method == "replace" {
			svc.repo.EXPECT().Update(mock.Anything, mock.Anything).RunAndReturn(
				func(_ context.Context, update repository.Update) (repository.Written, error) {
					assert.Equal(t, repository.Update{
						ID: rec.ID, Name: rec.Name, Description: rec.Description, Key: update.Key,
						UpdatedBy: actor, UpdatedAt: now,
					}, update)
					*written = update.Key
					return replacing(withKey(rec, update.Key), rec), nil
				})
			in := SigningKeyReplacement{Name: rec.Name, Description: rec.Description, ExpiresAt: expiresAt}
			return svc.Replace(t.Context(), actor, rec.ID, in)
		}

		svc.repo.EXPECT().Patch(mock.Anything, mock.Anything).RunAndReturn(
			func(_ context.Context, patch repository.Patch) (repository.Written, error) {
				assert.Equal(t, repository.Patch{ID: rec.ID, Key: patch.Key, UpdatedBy: actor, UpdatedAt: now}, patch)
				*written = patch.Key
				return replacing(withKey(rec, patch.Key), rec), nil
			})
		return svc.Patch(t.Context(), actor, rec.ID, SigningKeyPatch{ExpiresAt: new(expiresAt)})
	}
}

// expectChangeExpiry makes the mock of Keys parse and change the expiry with core/openpgp.
func expectChangeExpiry(keys *MockKeys) {
	expectParse(keys)
	keys.EXPECT().ChangeExpiry(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(realKeys.ChangeExpiry)
}

// TestSigningKeyService_ChangeExpiry checks that replacing or patching the expiry re-issues the self-signatures of
// the key under the same fingerprint, stores its resealed private key, its new public key and the expiry in the
// same write, and logs the change.
func TestSigningKeyService_ChangeExpiry(t *testing.T) {
	t.Parallel()
	inAMonth := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)
	tests := []struct {
		name      string
		expiresAt *time.Time
		wantLog   string
	}{
		{name: "expiry", expiresAt: &inAMonth, wantLog: inAMonth.Format(time.RFC3339)},
		{name: "never", wantLog: "never"},
	}
	for _, tt := range tests {
		for _, method := range []string{"replace", "patch"} {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				svc := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				rec, _ := sealedRecord(t, svc)
				svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
				expectChangeExpiry(svc.keys)
				var written *repository.KeyMaterial

				got, err := changeExpiry(t, method, tt.expiresAt, &written)(svc, rec)
				require.NoError(t, err)

				require.NotNil(t, written)
				assert.Equal(t, tt.expiresAt, written.ExpiresAt)
				assert.Equal(t, svc.box.ID(), written.SecretID)
				privateKey, err := svc.box.Open(t.Context(), written.SealedPrivateKey, stored.ID[:])
				require.NoError(t, err, "the private key must be sealed for its row")
				changed, err := realKeys.Parse(t.Context(), privateKey, nil)
				require.NoError(t, err)
				assert.Equal(t, fixtureKey(t).Fingerprint(), changed.Fingerprint())
				assert.Equal(t, tt.expiresAt, changed.ExpiresAt())
				publicKey, err := changed.PublicKey()
				require.NoError(t, err)
				assert.Equal(t, string(publicKey), written.PublicKey)
				assert.Equal(t, authz.Visible(tt.expiresAt), got.ExpiresAt)
				assert.Equal(t, authz.Visible(written.PublicKey), got.PublicKey)

				entries := loggertest.Entries(t, logs)
				require.Len(t, entries, 1)
				assert.Equal(t, "INFO", entries[0]["level"])
				assert.Equal(t, "changed signing key expiry", entries[0]["msg"])
				assert.Equal(t, actor.String(), entries[0]["identity_id"])
				assert.Equal(t, stored.ID.String(), entries[0]["signing_key_id"])
				assert.Equal(t, stored.Fingerprint, entries[0]["fingerprint"])
				assert.Equal(t, tt.wantLog, entries[0]["expires_at"])
				assert.NotContains(t, logs.String(), "PRIVATE KEY")
			})
		}
	}
}

// TestSigningKeyService_UnchangedExpiry checks that the key's current expiry, to the second, even a past one,
// re-issues nothing: the key isn't opened, its material is kept, and nothing is logged.
func TestSigningKeyService_UnchangedExpiry(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		stored    *time.Time
		expiresAt *time.Time
	}{
		{name: "same second", stored: new(now.Add(time.Hour)), expiresAt: new(now.Add(time.Hour + 500*time.Millisecond))},
		{
			name: "other zone", stored: new(now.Add(time.Hour)),
			expiresAt: new(now.Add(time.Hour).In(time.FixedZone("", 3600))),
		},
		{name: "past", stored: new(now.Add(-time.Hour)), expiresAt: new(now.Add(-time.Hour))},
		{name: "never", stored: nil, expiresAt: nil},
	}
	for _, tt := range tests {
		for _, method := range []string{"replace", "patch"} {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				// The mock of Keys fails the test if the key is parsed.
				svc := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				rec := stored
				rec.ExpiresAt = tt.stored
				svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
				written := &repository.KeyMaterial{}

				got, err := changeExpiry(t, method, tt.expiresAt, &written)(svc, rec)
				require.NoError(t, err)

				assert.Nil(t, written, "the key material must be kept")
				assert.Equal(t, authz.Visible(tt.stored), got.ExpiresAt)
				assert.Empty(t, loggertest.Entries(t, logs))
			})
		}
	}
}

// TestSigningKeyService_ChangeExpiry_Invalid checks that a new expiry that isn't in the future, and one of a key
// whose primary key holds no secret material, is refused without writing or logging anything, the first without
// even opening the key.
func TestSigningKeyService_ChangeExpiry_Invalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		file      string
		expiresAt time.Time
		wantErr   error
	}{
		{name: "past", expiresAt: now.Add(-time.Second), wantErr: ErrInvalidExpiry},
		{name: "now", expiresAt: now, wantErr: ErrInvalidExpiry},
		{
			name: "primary key a stub", file: "subkeys-only.asc",
			expiresAt: time.Now().Add(24 * time.Hour), wantErr: ErrExpiryUnchangeable,
		},
	}
	for _, tt := range tests {
		for _, method := range []string{"replace", "patch"} {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				// The mocks fail the test on a write, and on parsing a key that isn't expected to be.
				svc := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				rec := stored
				if tt.file != "" {
					rec = sealed(t, svc, fixture(t, tt.file))
					expectChangeExpiry(svc.keys)
				}
				svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)

				var err error
				if method == "replace" {
					in := SigningKeyReplacement{Name: "nightly", ExpiresAt: &tt.expiresAt}
					_, err = svc.Replace(t.Context(), actor, stored.ID, in)
				} else {
					_, err = svc.Patch(t.Context(), actor, stored.ID, SigningKeyPatch{ExpiresAt: new(&tt.expiresAt)})
				}

				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, loggertest.Entries(t, logs))
			})
		}
	}
}

// TestSigningKeyService_ChangeExpiry_Fails checks that a stored key that doesn't open or parse, or whose expiry
// fails to change for another reason, fails the request as an unexpected error, without writing anything: the key
// was valid when it was stored, so no such error answers the caller.
func TestSigningKeyService_ChangeExpiry_Fails(t *testing.T) {
	t.Parallel()
	errChange := errors.New("re-sign user ID: RSA failed")
	tests := []struct {
		name    string
		rec     func(svc testService) repository.Record
		expect  func(keys *MockKeys)
		wantErr error
	}{
		{
			name: "sealed in another row",
			rec: func(svc testService) repository.Record {
				rec, _ := sealedRecord(t, svc)
				other := uuid.NewV4()
				rec.SealedPrivateKey = svc.box.Seal(t.Context(), fixture(t, "rsa2048.asc"), other[:])
				return rec
			},
			expect:  func(*MockKeys) {},
			wantErr: secretbox.ErrOpen,
		},
		{
			name:    "not a key",
			rec:     func(svc testService) repository.Record { return sealed(t, svc, fixture(t, "public-only.asc")) },
			expect:  expectParse,
			wantErr: openpgp.ErrNoSecretKey,
		},
		{
			name: "change",
			rec: func(svc testService) repository.Record {
				rec, _ := sealedRecord(t, svc)
				return rec
			},
			expect: func(keys *MockKeys) {
				expectParse(keys)
				keys.EXPECT().ChangeExpiry(mock.Anything, mock.Anything, mock.Anything).Return(nil, errChange)
			},
			wantErr: errChange,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The repository mock fails the test on a write.
			svc := newTestService(t)
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(tt.rec(svc), nil)
			tt.expect(svc.keys)

			_, err := svc.Patch(t.Context(), actor, stored.ID, SigningKeyPatch{ExpiresAt: new(new(now.Add(time.Hour)))})

			require.ErrorIs(t, err, tt.wantErr)
			require.NotErrorIs(t, err, ErrInvalidExpiry)
			require.NotErrorIs(t, err, ErrExpiryUnchangeable)
			assert.NotErrorIs(t, err, ErrInvalidSigningKey)
		})
	}
}

// TestSigningKeyService_ChangeExpiry_FieldsDenied checks that changing the expiry needs its own action, checked
// before the key is opened.
func TestSigningKeyService_ChangeExpiry_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on a write, or if the key is parsed.
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(updateExpiresAt, storedResource).Return(false, nil)

	_, err := svc.Patch(t.Context(), actor, stored.ID, SigningKeyPatch{ExpiresAt: new((*time.Time)(nil))})

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"expiresAt"}, denied.Fields)
}

func TestSigningKeyService_Export(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	rec, privateKey := sealedRecord(t, svc)
	svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	decider.EXPECT().Can(actionExport, storedResource).Return(true, nil)

	got, err := svc.Export(t.Context(), actor, stored.ID)

	require.NoError(t, err)
	assert.Equal(t, privateKey, got)
	exported, err := realKeys.Parse(t.Context(), got, nil)
	require.NoError(t, err)
	assert.Equal(t, fixtureKey(t).Fingerprint(), exported.Fingerprint())

	entries := loggertest.Entries(t, logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "WARN", entries[0]["level"])
	assert.Equal(t, "exported signing key", entries[0]["msg"])
	assert.Equal(t, actor.String(), entries[0]["identity_id"])
	assert.Equal(t, stored.ID.String(), entries[0]["signing_key_id"])
	assert.Equal(t, stored.Fingerprint, entries[0]["fingerprint"])
	assert.NotContains(t, logs.String(), "PRIVATE KEY")
}

// TestSigningKeyService_Export_Denied checks that exporting a readable key that the actor may not export is
// denied, without the private key being opened or anything logged.
func TestSigningKeyService_Export_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on any other decision.
	svc := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(actionExport, storedResource).Return(false, nil)

	got, err := svc.Export(t.Context(), actor, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	require.NotErrorIs(t, err, ErrSigningKeyNotFound)
	assert.Nil(t, got)
	assert.Empty(t, loggertest.Entries(t, logs))
}

// TestSigningKeyService_Export_DoesNotOpen checks that a private key that doesn't open, such as one sealed in
// another row, fails the export, without logging one.
func TestSigningKeyService_Export_DoesNotOpen(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	rec, _ := sealedRecord(t, svc)
	rec.ID = uuid.NewV4()
	svc.repo.EXPECT().Get(mock.Anything, rec.ID).Return(rec, nil)

	got, err := svc.Export(t.Context(), actor, rec.ID)

	require.ErrorIs(t, err, secretbox.ErrOpen)
	assert.Nil(t, got)
	assert.Empty(t, loggertest.Entries(t, logs))
}

func TestSigningKeyService_CheckUse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		expiresAt *time.Time
		wantErr   error
	}{
		{name: "expires later", expiresAt: new(now.Add(time.Second))},
		{name: "never expires"},
		{name: "expires now", expiresAt: &now, wantErr: ErrSigningKeyExpired},
		{name: "expired", expiresAt: new(now.Add(-time.Hour)), wantErr: ErrSigningKeyExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc := newTestServiceWith(t, authorizer)
			rec := stored
			rec.ExpiresAt = tt.expiresAt
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
			decider.EXPECT().Can(actionUse, storedResource).Return(true, nil)

			err := svc.CheckUse(t.Context(), actor, stored.ID)

			if tt.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// TestSigningKeyService_CheckUse_Denied checks that a readable key that the actor may not use is denied, before
// its expiry is looked at.
func TestSigningKeyService_CheckUse_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	rec := stored
	rec.ExpiresAt = new(now.Add(-time.Hour))
	svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	decider.EXPECT().Can(actionUse, storedResource).Return(false, nil)

	err := svc.CheckUse(t.Context(), actor, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	require.NotErrorIs(t, err, ErrSigningKeyExpired)
	assert.NotErrorIs(t, err, ErrSigningKeyNotFound)
}

// expectSign makes the mock of Keys parse and sign with core/openpgp.
func expectSign(keys *MockKeys) {
	expectParse(keys)
	keys.EXPECT().Clearsign(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(realKeys.Clearsign)
	keys.EXPECT().DetachSign(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(realKeys.DetachSign)
}

func TestSigningKeyService_Sign(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	rec, _ := sealedRecord(t, svc)
	svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	decider.EXPECT().Can(actionUse, storedResource).Return(true, nil)
	expectSign(svc.keys)
	message := []byte("Origin: internal\nSuite: stable\n")

	got, err := svc.Sign(t.Context(), actor, stored.ID, message)

	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(got.Clearsigned, []byte("-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA512\n")),
		"%s", got.Clearsigned)
	assert.Contains(t, string(got.Clearsigned), string(message))
	assert.True(t, bytes.HasPrefix(got.Detached, []byte("-----BEGIN PGP SIGNATURE-----")), "%s", got.Detached)
	assert.Equal(t, stored.Fingerprint, got.Fingerprint)
	assert.Equal(t, []byte(stored.PublicKey), got.PublicKey)
}

// TestSigningKeyService_Sign_Expired checks that a key whose record expired, or whose signing key expired before
// it, can't sign, with ErrSigningKeyExpired.
func TestSigningKeyService_Sign_Expired(t *testing.T) {
	t.Parallel()
	t.Run("record", func(t *testing.T) {
		t.Parallel()
		// The mocks fail the test if the key is opened.
		svc := newTestService(t)
		rec := stored
		rec.ExpiresAt = &now
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)

		_, err := svc.Sign(t.Context(), actor, stored.ID, []byte("message"))

		require.ErrorIs(t, err, ErrSigningKeyExpired)
	})
	t.Run("signing key", func(t *testing.T) {
		t.Parallel()
		svc := newTestService(t)
		rec, _ := sealedRecord(t, svc)
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(rec, nil)
		expectParse(svc.keys)
		svc.keys.EXPECT().Clearsign(mock.Anything, mock.Anything, mock.Anything).
			Return(nil, fmt.Errorf("sign: %w", openpgp.ErrKeyExpired))

		_, err := svc.Sign(t.Context(), actor, stored.ID, []byte("message"))

		require.ErrorIs(t, err, ErrSigningKeyExpired)
		assert.ErrorIs(t, err, openpgp.ErrKeyExpired)
	})
}

// TestSigningKeyService_Sign_Denied checks that a readable key that the actor may not use signs nothing.
func TestSigningKeyService_Sign_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test if the key is opened.
	svc := newTestServiceWith(t, authorizer)
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(actionUse, storedResource).Return(false, nil)

	got, err := svc.Sign(t.Context(), actor, stored.ID, []byte("message"))

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.Empty(t, got)
}

// TestSigningKeyService_Sign_DoesNotOpen checks that a private key that doesn't open, such as one sealed in another
// row, fails the signature.
func TestSigningKeyService_Sign_DoesNotOpen(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	rec, _ := sealedRecord(t, svc)
	rec.ID = uuid.NewV4()
	svc.repo.EXPECT().Get(mock.Anything, rec.ID).Return(rec, nil)

	_, err := svc.Sign(t.Context(), actor, rec.ID, []byte("message"))

	require.ErrorIs(t, err, secretbox.ErrOpen)
}

// calls returns a call of each method on stored that checks reading it first, by name.
func calls(t *testing.T) map[string]func(testService) error {
	t.Helper()

	return map[string]func(testService) error{
		"get": func(svc testService) error {
			_, err := svc.Get(t.Context(), actor, stored.ID)
			return err
		},
		"replace": func(svc testService) error {
			_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
			return err
		},
		"patch": func(svc testService) error {
			_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
			return err
		},
		"delete": func(svc testService) error {
			return svc.Delete(t.Context(), actor, stored.ID)
		},
		"export": func(svc testService) error {
			_, err := svc.Export(t.Context(), actor, stored.ID)
			return err
		},
		"checkUse": func(svc testService) error {
			return svc.CheckUse(t.Context(), actor, stored.ID)
		},
		"sign": func(svc testService) error {
			_, err := svc.Sign(t.Context(), actor, stored.ID, []byte("message"))
			return err
		},
	}
}

// TestSigningKeyService_Hidden checks that every method on a key that the actor may not read reports it like a
// missing key, before anything else is checked: whether the actor may do the action would otherwise reveal that
// the key exists.
func TestSigningKeyService_Hidden(t *testing.T) {
	t.Parallel()
	for name, call := range calls(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc := newTestServiceWith(t, authorizer)
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

			err := call(svc)

			require.ErrorIs(t, err, ErrSigningKeyNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

// TestSigningKeyService_Delete_Denied checks that deleting a readable key that the actor may not delete is
// denied, without anything being written or logged.
func TestSigningKeyService_Delete_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on any other decision or on a write.
	svc := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	expectReadable(svc.repo, decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(false, nil)

	err := svc.Delete(t.Context(), actor, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	require.NotErrorIs(t, err, ErrSigningKeyNotFound)
	assert.Empty(t, loggertest.Entries(t, logs))
}

func TestSigningKeyService_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	type call func(ctx context.Context, svc testService, repoErr error) error

	generate := func(ctx context.Context, svc testService, repoErr error) error {
		svc.keys.EXPECT().Generate(mock.Anything, mock.Anything).Return(fixtureKey(t), nil)
		svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repoErr)
		_, err := svc.Generate(ctx, actor, input)
		return err
	}
	importCall := func(ctx context.Context, svc testService, repoErr error) error {
		expectParse(svc.keys)
		svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repoErr)
		_, err := svc.Import(ctx, actor, importInput(t))
		return err
	}
	get := func(ctx context.Context, svc testService, repoErr error) error {
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Get(ctx, actor, stored.ID)
		return err
	}
	list := func(ctx context.Context, svc testService, repoErr error) error {
		svc.repo.EXPECT().ListAll(mock.Anything).Return(nil, repoErr)
		_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)
		return err
	}
	replace := func(ctx context.Context, svc testService, repoErr error) error {
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		svc.repo.EXPECT().Update(mock.Anything, mock.Anything).Return(repository.Written{}, repoErr)
		_, err := svc.Replace(ctx, actor, stored.ID, replacement)
		return err
	}
	patchCall := func(ctx context.Context, svc testService, repoErr error) error {
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		svc.repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(repository.Written{}, repoErr)
		_, err := svc.Patch(ctx, actor, stored.ID, patch)
		return err
	}
	del := func(ctx context.Context, svc testService, repoErr error) error {
		svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		svc.repo.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}
	getFirst := func(method string) call {
		return func(_ context.Context, svc testService, repoErr error) error {
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
			return calls(t)[method](svc)
		}
	}

	tests := []struct {
		name    string
		call    call
		repoErr error
		wantErr error
	}{
		{name: "generate name taken", call: generate, repoErr: repository.ErrDuplicateName, wantErr: ErrSigningKeyNameTaken},
		{
			name: "generate fingerprint taken", call: generate,
			repoErr: repository.ErrDuplicateFingerprint, wantErr: ErrSigningKeyExists,
		},
		// The service sets the origin, so an invalid one is a bug, answered like an unexpected error.
		{
			name: "generate invalid origin", call: generate,
			repoErr: repository.ErrInvalidOrigin, wantErr: repository.ErrInvalidOrigin,
		},
		{name: "generate unexpected", call: generate, repoErr: errDB, wantErr: errDB},
		{name: "import name taken", call: importCall, repoErr: repository.ErrDuplicateName, wantErr: ErrSigningKeyNameTaken},
		{
			name: "import fingerprint taken", call: importCall,
			repoErr: repository.ErrDuplicateFingerprint, wantErr: ErrSigningKeyExists,
		},
		{name: "import unexpected", call: importCall, repoErr: errDB, wantErr: errDB},
		{name: "get not found", call: get, repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound},
		{name: "get unexpected", call: get, repoErr: errDB, wantErr: errDB},
		{name: "list unexpected", call: list, repoErr: errDB, wantErr: errDB},
		{
			name: "replace get not found", call: getFirst("replace"),
			repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{name: "replace get unexpected", call: getFirst("replace"), repoErr: errDB, wantErr: errDB},
		{name: "replace not found", call: replace, repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound},
		{name: "replace name taken", call: replace, repoErr: repository.ErrDuplicateName, wantErr: ErrSigningKeyNameTaken},
		{name: "replace unexpected", call: replace, repoErr: errDB, wantErr: errDB},
		{
			name: "patch get not found", call: getFirst("patch"),
			repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{name: "patch get unexpected", call: getFirst("patch"), repoErr: errDB, wantErr: errDB},
		{name: "patch not found", call: patchCall, repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound},
		{name: "patch name taken", call: patchCall, repoErr: repository.ErrDuplicateName, wantErr: ErrSigningKeyNameTaken},
		{name: "patch unexpected", call: patchCall, repoErr: errDB, wantErr: errDB},
		{
			name: "delete get not found", call: getFirst("delete"),
			repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{name: "delete get unexpected", call: getFirst("delete"), repoErr: errDB, wantErr: errDB},
		{name: "delete not found", call: del, repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound},
		{name: "delete in use", call: del, repoErr: repository.ErrInUse, wantErr: ErrSigningKeyInUse},
		{name: "delete unexpected", call: del, repoErr: errDB, wantErr: errDB},
		{
			name: "export get not found", call: getFirst("export"),
			repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{name: "export get unexpected", call: getFirst("export"), repoErr: errDB, wantErr: errDB},
		{
			name: "check use get not found", call: getFirst("checkUse"),
			repoErr: repository.ErrNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{name: "check use get unexpected", call: getFirst("checkUse"), repoErr: errDB, wantErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := newTestService(t)
			// The repository wraps its errors with context.
			err := tt.call(t.Context(), svc, fmt.Errorf("query: %w", tt.repoErr))

			servicetest.AssertTranslated(t, err, tt.wantErr, tt.repoErr)
		})
	}
}

// TestSigningKeyService_AuthorizationFails checks that failing to decide is an error and never an answer: not
// access, and not a missing key, which would hide a broken policy from the logs.
func TestSigningKeyService_AuthorizationFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")

	all := calls(t)
	all["generate"] = func(svc testService) error {
		_, err := svc.Generate(t.Context(), actor, input)
		return err
	}
	all["import"] = func(svc testService) error {
		_, err := svc.Import(t.Context(), actor, importInput(t))
		return err
	}
	all["list"] = func(svc testService) error {
		_, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
		return err
	}
	all["list by name"] = func(svc testService) error {
		_, err := svc.List(t.Context(), actor, ListFilter{Name: new("public")}, 0, 5)
		return err
	}
	assertFailed := func(t *testing.T, err error) {
		t.Helper()
		require.ErrorIs(t, err, errDecision)
		require.NotErrorIs(t, err, ErrSigningKeyNotFound)
		assert.NotErrorIs(t, err, authz.ErrDenied)
	}

	for name, call := range all {
		t.Run(name+" no decider", func(t *testing.T) {
			t.Parallel()
			authorizer := authzmocks.NewMockAuthorizer(t)
			authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
			// The mocks fail the test if the repository or the generator is called.
			svc := newTestServiceWith(t, authorizer)

			assertFailed(t, call(svc))
		})
		t.Run(name+" no decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(false, errDecision)
			// The mocks fail the test if a key is generated or anything written.
			svc := newTestServiceWith(t, authorizer)
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
			svc.repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil).Maybe()

			assertFailed(t, call(svc))
		})
	}

	// The decisions after the actor was allowed to read the key.
	for _, name := range []string{"replace", "patch", "delete", "export", "sign"} {
		t.Run(name+" no action decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			expectReadable(svc.repo, decider)
			decider.EXPECT().Can(mock.Anything, storedResource).Return(false, errDecision)

			assertFailed(t, all[name](svc))
		})
	}

	t.Run("list by name no name decision", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		svc := newTestServiceWith(t, authorizer)
		svc.repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil)
		decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
		decider.EXPECT().Can(readName, storedResource).Return(false, errDecision)

		assertFailed(t, all["list by name"](svc))
	})

	// The field read decisions, after every other decision allowed the request. They come before any write, and
	// before a key is generated, so that a failed one can't fail a request whose write succeeded.
	for _, name := range []string{"generate", "import", "get", "list", "replace", "patch"} {
		t.Run(name+" no field decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.MatchedBy(isReadField), mock.Anything).Return(false, errDecision)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			// The mocks fail the test if a key is generated or anything written.
			svc := newTestServiceWith(t, authorizer)
			svc.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
			svc.repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil).Maybe()

			assertFailed(t, all[name](svc))
		})
	}
}

func TestCheckSecret(t *testing.T) {
	t.Parallel()
	box := newTestService(t).box
	tests := []struct {
		name      string
		secretIDs []string
		wantErr   error
	}{
		{name: "no keys", secretIDs: []string{}},
		{name: "same secret", secretIDs: []string{box.ID()}},
		{name: "other secret", secretIDs: []string{"0000000000000000"}, wantErr: ErrSecretChanged},
		{name: "both", secretIDs: []string{"0000000000000000", box.ID()}, wantErr: ErrSecretChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := mocks.NewMockRepository(t)
			repo.EXPECT().ListSecretIDs(mock.Anything).Return(tt.secretIDs, nil)

			err := CheckSecret(t.Context(), repo, box)

			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, "rotating it isn't supported")
		})
	}
}

func TestCheckSecret_Fails(t *testing.T) {
	t.Parallel()
	repo := mocks.NewMockRepository(t)
	repo.EXPECT().ListSecretIDs(mock.Anything).Return(nil, errDB)

	err := CheckSecret(t.Context(), repo, newTestService(t).box)

	require.ErrorIs(t, err, errDB)
	assert.NotErrorIs(t, err, ErrSecretChanged)
}
