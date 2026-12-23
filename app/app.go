// Package app assembles the HTTP API of pkgsilo from its features.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"pkgsilo/core/authn"
	"pkgsilo/core/authz"
	"pkgsilo/core/blobstore"
	"pkgsilo/core/blobstore/filesystem"
	"pkgsilo/core/database"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/middleware"
	"pkgsilo/core/openapi"
	"pkgsilo/core/openpgp"
	"pkgsilo/core/packagefile"
	"pkgsilo/core/router"
	"pkgsilo/core/secretbox"
	"pkgsilo/core/spa"
	apikeyapi "pkgsilo/feature/apikey/api"
	apikeyrepo "pkgsilo/feature/apikey/repository"
	apikeyservice "pkgsilo/feature/apikey/service"
	apikeytools "pkgsilo/feature/apikey/tools"
	groupapi "pkgsilo/feature/group/api"
	grouprepo "pkgsilo/feature/group/repository"
	groupservice "pkgsilo/feature/group/service"
	grouptools "pkgsilo/feature/group/tools"
	healthapi "pkgsilo/feature/health/api"
	healthrepo "pkgsilo/feature/health/repository"
	healthservice "pkgsilo/feature/health/service"
	identityapi "pkgsilo/feature/identity/api"
	identityservice "pkgsilo/feature/identity/service"
	identitytools "pkgsilo/feature/identity/tools"
	indexapi "pkgsilo/feature/index/api"
	indexrepo "pkgsilo/feature/index/repository"
	indexservice "pkgsilo/feature/index/service"
	indextools "pkgsilo/feature/index/tools"
	packageapi "pkgsilo/feature/package/api"
	packagerepo "pkgsilo/feature/package/repository"
	packageservice "pkgsilo/feature/package/service"
	packagetools "pkgsilo/feature/package/tools"
	passwordapi "pkgsilo/feature/password/api"
	passwordrepo "pkgsilo/feature/password/repository"
	passwordservice "pkgsilo/feature/password/service"
	passwordtools "pkgsilo/feature/password/tools"
	permissionapi "pkgsilo/feature/permission/api"
	permissionservice "pkgsilo/feature/permission/service"
	permissiontools "pkgsilo/feature/permission/tools"
	policyapi "pkgsilo/feature/policy/api"
	policyrepo "pkgsilo/feature/policy/repository"
	policyservice "pkgsilo/feature/policy/service"
	policytools "pkgsilo/feature/policy/tools"
	repositoryapi "pkgsilo/feature/repository/api"
	repositoryrepo "pkgsilo/feature/repository/repository"
	repositoryservice "pkgsilo/feature/repository/service"
	repositorytools "pkgsilo/feature/repository/tools"
	sessionapi "pkgsilo/feature/session/api"
	sessionrepo "pkgsilo/feature/session/repository"
	sessionservice "pkgsilo/feature/session/service"
	sessiontools "pkgsilo/feature/session/tools"
	signingkeyapi "pkgsilo/feature/signingkey/api"
	signingkeyrepo "pkgsilo/feature/signingkey/repository"
	signingkeyservice "pkgsilo/feature/signingkey/service"
	signingkeytools "pkgsilo/feature/signingkey/tools"
	"pkgsilo/ui"
)

const (
	// apiPath is the path under which the API is mounted.
	apiPath = "/api/v1"
	// healthPath is the path of the health check, under apiPath, like the paths of the other features below.
	healthPath     = "/health"
	identitiesPath = "/identities"
	apiKeysPath    = "/identities/{identityID}/api-keys"
	passwordPath   = "/identities/{identityID}/password"
	permissionPath = "/identities/{identityID}/permissions"
	sessionsPath   = "/sessions"
	// identitySessionsPath is the path of the sessions of an identity, which policies govern, unlike sessionsPath.
	identitySessionsPath = "/identities/{identityID}/sessions"
	groupsPath           = "/groups"
	policiesPath         = "/policies"
	repositoriesPath     = "/repositories"
	packagesPath         = "/repositories/{repositoryID}/packages"
	// packageOverviewPath is the path of the overview of the packages of all repositories.
	packageOverviewPath = "/packages"
	indexPath           = "/repositories/{repositoryID}/distributions/{name}/index"
	signingKeysPath     = "/signing-keys"
	// specPath is the path of the OpenAPI document, under apiPath.
	specPath = "/openapi.json"
	// mcpPath is the path of the MCP endpoint, at the root, outside apiPath.
	mcpPath = "/mcp"
	// reposPath is the path under which package clients read the repositories, at the root, outside apiPath.
	reposPath = "/repos"
	// uiPath is the pattern of the web UI, which gets every path that no other route takes.
	uiPath = "/*"
)

// NewHandler returns the HTTP API: the routes of every feature, backed by db and storage, mounted under /api/v1
// on the router that opts configures, the MCP endpoint at /mcp, which serves the tools of the
// features to agents, and the repositories' files under /repos, which package clients read with an API key, as
// the password of Basic authentication or in X-API-Key, or with a session cookie, or without credentials where a
// policy permits the anonymous principal. Every other path serves the web UI of package ui, which needs no
// authentication. The OpenAPI document of the API is at /api/v1/openapi.json. All routes but the health check,
// the document, the UI and /repos need an authenticated request. The routes under /api/v1 reject state-changing
// requests that a browser sends from another origin, and no response is stored unless its handler says so.
// API keys are hashed under secrets.APIKeyPepper, and private signing keys sealed with secrets.SigningKeys. A
// login with a password creates a session, whose cookie authenticates the routes under /api/v1 and /repos, but
// not /mcp, until it exceeds sessionLifetimes. Requests and errors
// are logged to logger, and metrics are recorded with meterProvider: every request but a health check is
// measured, and so are authentications and authorization decisions. Every request but a health check gets a
// server span from tracerProvider. It panics if the web UI can't be read, a bug of the build.
func NewHandler(
	opts router.Options, db *sqlx.DB, storage Storage, secrets Secrets, sessionLifetimes sessionservice.Lifetimes,
	logger *slog.Logger, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) http.Handler {
	authorizer := authz.New(db, meterProvider, tracerProvider)
	owners := authz.NewOwners(db, identityservice.Actions().Read())
	health := newHealthService(db, storage)
	groups := groupservice.NewGroupService(grouprepo.NewPostgresGroupRepository(db), authorizer, logger)
	apiKeys := apikeyservice.NewAPIKeyService(apikeyrepo.NewPostgresAPIKeyRepository(db), authorizer, owners,
		secrets.APIKeyPepper, logger)
	passwordRepo := passwordrepo.NewPostgresPasswordRepository(db)
	sessions := sessionservice.NewSessionService(sessionrepo.NewPostgresSessionRepository(db),
		passwordservice.NewVerifier(passwordRepo), authorizer, owners, sessionLifetimes)
	// The verifier, then the sessions, then the passwords and the identities, which end the sessions of an identity
	// whose password changes or that's disabled.
	identities := newIdentityService(db, sessions, authorizer, logger)
	passwords := passwordservice.NewPasswordService(passwordRepo, authorizer, owners, sessions, logger)
	policies := policyservice.NewPolicyService(policyrepo.NewPostgresPolicyRepository(db), authorizer, schema(), logger)
	signingKeys := signingkeyservice.NewSigningKeyService(signingkeyrepo.NewPostgresRepository(db),
		openpgp.NewKeys(tracerProvider), secrets.SigningKeys, authorizer, logger)
	// The signing keys before the repositories, which check the keys that they link.
	repositories, packages := newPackaging(db, storage, secrets, signingKeys, authorizer, logger, meterProvider,
		tracerProvider)
	permissions := permissionservice.NewPermissionService(typeActions(), authorizer, owners)
	// After the repositories, which decide what a client may pull and who may read an index.
	clients, indexes := newIndexReaders(db, storage, secrets, repositories, logger, meterProvider, tracerProvider)

	opts.UnmeasuredPaths = slices.Concat(opts.UnmeasuredPaths, []string{apiPath + healthPath})
	// API keys first, so that an API key wins when a request carries a session cookie too. Only the API takes
	// the cookie: MCP clients aren't browsers.
	authenticateMCP := authn.Require(logger, meterProvider, tracerProvider, apikeyapi.NewAuthenticator(apiKeys))
	authenticate := authn.Require(logger, meterProvider, tracerProvider,
		apikeyapi.NewAuthenticator(apiKeys), sessionapi.NewAuthenticator(sessions))
	// Package clients send Basic credentials, scripts X-API-Key, and the web UI links to the files with its
	// session. The routes only read, so the cookie can't change anything. A request without credentials acts as
	// the anonymous actor, which only the policies that name it let pull a distribution; only these routes admit
	// it.
	authenticateRepos := authn.RequireOrAnonymous(logger, meterProvider, tracerProvider,
		apikeyapi.NewAuthenticator(apiKeys), apikeyapi.NewBasicAuthenticator(apiKeys),
		sessionapi.NewAuthenticator(sessions))
	logins := authn.NewLoginRecorder(meterProvider, tracerProvider, "password")
	r := router.New(opts, logger, meterProvider, tracerProvider)
	r.With(authenticateMCP).Handle(mcpPath, mcpserver.NewHandler(logger, meterProvider, tracerProvider,
		identitytools.New(identities), grouptools.New(groups), policytools.New(policies),
		apikeytools.New(apiKeys), passwordtools.New(passwords), permissiontools.New(permissions),
		repositorytools.New(repositories), packagetools.New(packages), signingkeytools.New(signingKeys),
		indextools.New(indexes), sessiontools.New(sessions),
	))
	r.Route(apiPath, func(r chi.Router) {
		// Only the API: MCP clients aren't browsers, and the session cookie authenticates only the API.
		r.Use(middleware.CrossOriginProtection)
		r.Mount(healthPath, healthapi.NewHandler(health, logger).Routes())
		r.Get(specPath, Docs().ServeHTTP)
		mountSessions(r, sessionapi.NewHandler(sessions, logins, logger), authenticate)
		r.Group(func(r chi.Router) {
			r.Use(authenticate)
			r.Mount(identitiesPath, identityapi.NewHandler(identities, logger).Routes())
			r.Mount(apiKeysPath, apikeyapi.NewHandler(apiKeys, logger).Routes())
			r.Mount(passwordPath, passwordapi.NewHandler(passwords, logger).Routes())
			r.Mount(permissionPath, permissionapi.NewHandler(permissions, logger).Routes())
			r.Mount(groupsPath, groupapi.NewHandler(groups, logger).Routes())
			r.Mount(policiesPath, policyapi.NewHandler(policies, logger).Routes())
			r.Mount(repositoriesPath, repositoryapi.NewHandler(repositories, logger).Routes())
			mountPackages(r, packages, logger)
			r.Mount(indexPath, indexapi.NewViewHandler(indexes, logger).Routes())
			r.Mount(signingKeysPath, signingkeyapi.NewHandler(signingKeys, logger).Routes())
		})
	})
	r.With(authenticateRepos).Mount(reposPath, indexapi.NewHandler(clients, logger).Routes())
	// After the API, which keeps the 404 problem of router.New for a path under /api/v1 that it doesn't route.
	mountUI(r)

	return r
}

// newHealthService returns the health service that checks db and storage.
func newHealthService(db *sqlx.DB, storage Storage) healthservice.HealthService {
	return healthservice.NewHealthService(healthrepo.NewPostgresHealthRepository(db),
		healthrepo.NewBlobStorageRepository(storage.Files))
}

// mountSessions mounts the routes of h on r: the login, which is public, and those of the current session and of the
// sessions of an identity, behind authenticate.
func mountSessions(r chi.Router, h *sessionapi.Handler, authenticate func(http.Handler) http.Handler) {
	r.Mount(sessionsPath, h.Routes(authenticate))
	r.With(authenticate).Mount(identitySessionsPath, h.IdentityRoutes())
}

// mountPackages mounts the routes of packages on r: those on the packages of one repository, and the overview of the
// packages of all repositories. They log to logger.
func mountPackages(r chi.Router, packages packageservice.PackageService, logger *slog.Logger) {
	h := packageapi.NewHandler(packages, logger)
	r.Mount(packagesPath, h.Routes())
	r.Mount(packageOverviewPath, h.OverviewRoutes())
}

// newPackaging returns the repository and package services on db and storage, which ask authorizer, whose changes
// rebuild the indexes of the distributions in their transactions. The repositories check the keys that they link
// with signingKeys. They log to logger, and the packages and the indexes are measured with meterProvider and
// traced with tracerProvider.
func newPackaging(
	db *sqlx.DB, storage Storage, secrets Secrets, signingKeys signingkeyservice.SigningKeyService,
	authorizer authz.Authorizer, logger *slog.Logger, meterProvider metric.MeterProvider,
	tracerProvider trace.TracerProvider,
) (repositoryservice.RepositoryService, packageservice.PackageService) {
	packageFiles := packagerepo.NewBlobFileRepository(storage.Files)
	tx := database.NewPostgresTransactor(db)
	// The indexes before the repositories and the packages, whose changes rebuild them: they read both through
	// services of their own.
	indexes := newIndexService(db, storage, secrets, logger, meterProvider, tracerProvider)
	repositories := repositoryservice.NewRepositoryService(repositoryrepo.NewPostgresRepository(db),
		repositoryservice.Dependencies{
			Transactor:  tx,
			Files:       packageservice.NewRepositoryFiles(packageFiles),
			Indexer:     indexservice.NewRepositoryIndexer(indexes),
			SigningKeys: signingKeys,
		}, authorizer, logger)
	packages := packageservice.NewPackageService(packagerepo.NewPostgresPackageRepository(db), packageFiles,
		packageservice.Dependencies{
			Transactor: tx, Repositories: repositories, Indexer: indexservice.NewPackageIndexer(indexes),
		}, authorizer, packagefile.NewParser(tracerProvider), storage.MaxPackageSize, logger, meterProvider)

	return repositories, packages
}

// Storage is where NewHandler stores files, and how large they may be.
type Storage struct {
	// Files holds the files, such as the uploaded packages.
	Files blobstore.Store
	// MaxPackageSize is the size of the largest package that an upload may hold, in bytes.
	MaxPackageSize int64
}

// Secrets are the operator's secrets that NewHandler uses.
type Secrets struct {
	// APIKeyPepper is the secret key of the API key hashes.
	APIKeyPepper []byte
	// SigningKeys encrypts the private signing keys at rest.
	SigningKeys *secretbox.Box
}

// mountUI mounts the web UI on r, for every path that no other route takes. The UI's own 404 is the problem of
// r's NotFoundHandler, and r answers the other methods with its 405. It panics if the web UI can't be read, a bug
// of the build.
func mountUI(r *chi.Mux) {
	webUI, err := spa.Handler(ui.FS(), r.NotFoundHandler())
	if err != nil {
		// The UI is embedded in the binary, so it can't be read only if the build is broken.
		panic(fmt.Sprintf("app: %v", err))
	}
	r.Method(http.MethodGet, uiPath, webUI)
	r.Method(http.MethodHead, uiPath, webUI)
}

// CheckSigningKeySecret checks that the private signing keys in db are sealed under the secret of box, so that
// pkgsilo refuses to start, rather than fail at the first signature, after SIGNING_KEY_SECRET changed. It returns
// an error that wraps signingkeyservice.ErrSecretChanged then, which says that rotating the secret isn't
// supported.
func CheckSigningKeySecret(ctx context.Context, db *sqlx.DB, box *secretbox.Box) error {
	if err := signingkeyservice.CheckSecret(ctx, signingkeyrepo.NewPostgresRepository(db), box); err != nil {
		return fmt.Errorf("signing keys: %w", err)
	}

	return nil
}

// BuildIndexes builds the index of every distribution in db that has none, or one built by an older renderer, for
// the start of the application, before it serves clients: after the migration that adds the indexes, that's every
// distribution. It reads the packages' files from storage and signs with the private keys that secrets.SigningKeys
// opens. A distribution whose build fails, such as for an expired signing key, is logged at error level to logger
// and stays as it was. It returns an error only if the distributions can't be listed. The builds are measured with
// meterProvider and traced with tracerProvider.
func BuildIndexes(
	ctx context.Context, db *sqlx.DB, storage Storage, secrets Secrets, logger *slog.Logger,
	meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) error {
	indexes := newIndexService(db, storage, secrets, logger, meterProvider, tracerProvider)
	if err := indexes.BuildOutdated(ctx); err != nil {
		return fmt.Errorf("indexes: %w", err)
	}

	return nil
}

// newIndexService returns the index service on db and storage. It acts as the system, so it reads the
// repositories, the packages and the signing keys through services of their own that allow everything (see
// newSystemServices).
func newIndexService(
	db *sqlx.DB, storage Storage, secrets Secrets, logger *slog.Logger, meterProvider metric.MeterProvider,
	tracerProvider trace.TracerProvider,
) indexservice.IndexService {
	parser := packagefile.NewParser(tracerProvider)
	system := newSystemServices(db, storage, secrets, parser, logger, meterProvider, tracerProvider)

	return indexservice.NewIndexService(indexrepo.NewPostgresRepository(db),
		indexrepo.NewBlobFileRepository(storage.Files), database.NewPostgresTransactor(db),
		indexservice.Features{
			Repositories: system.repositories, Packages: system.packages, SigningKeys: system.signingKeys,
		}, parser, logger, meterProvider, tracerProvider)
}

// newIndexReaders returns the services that read the indexes on db and storage: that of the files that package
// clients read, and that of the indexes that the API shows. They decide what an actor may pull, and whether it may
// read a repository's distributions, with repositories, built with the application's authorizer. The client
// service reads the packages' files and the public keys as the system (see newSystemServices), since the policies
// of packages and signing keys don't govern what clients read.
func newIndexReaders(
	db *sqlx.DB, storage Storage, secrets Secrets, repositories repositoryservice.RepositoryService,
	logger *slog.Logger, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) (indexservice.ClientService, indexservice.ViewService) {
	system := newSystemServices(db, storage, secrets, packagefile.NewParser(tracerProvider), logger, meterProvider,
		tracerProvider)
	repo := indexrepo.NewPostgresRepository(db)
	clients := indexservice.NewClientService(repo, indexrepo.NewBlobFileRepository(storage.Files),
		indexservice.ClientDependencies{
			Pulls: repositories, Packages: system.packages, SigningKeys: system.signingKeys,
		})

	return clients, indexservice.NewViewService(repo, repositories)
}

// systemServices are the services that the index feature reads through as the system.
type systemServices struct {
	repositories repositoryservice.RepositoryService
	packages     packageservice.PackageService
	signingKeys  signingkeyservice.SigningKeyService
}

// newSystemServices returns the repository, package and signing key services on db and storage that allow
// everything, whatever the actor of a request may do. They only read, so they have no indexer, and changing
// anything through them would panic: the indexes would need the services to be built first.
func newSystemServices(
	db *sqlx.DB, storage Storage, secrets Secrets, parser *packagefile.Parser, logger *slog.Logger,
	meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) systemServices {
	tx := database.NewPostgresTransactor(db)
	packageFiles := packagerepo.NewBlobFileRepository(storage.Files)
	signingKeys := signingkeyservice.NewSigningKeyService(signingkeyrepo.NewPostgresRepository(db),
		openpgp.NewKeys(tracerProvider), secrets.SigningKeys, authz.AllowAll(), logger)
	repositories := repositoryservice.NewRepositoryService(repositoryrepo.NewPostgresRepository(db),
		repositoryservice.Dependencies{
			Transactor: tx, Files: packageservice.NewRepositoryFiles(packageFiles), SigningKeys: signingKeys,
		}, authz.AllowAll(), logger)
	packages := packageservice.NewPackageService(packagerepo.NewPostgresPackageRepository(db), packageFiles,
		packageservice.Dependencies{Transactor: tx, Repositories: repositories}, authz.AllowAll(), parser,
		storage.MaxPackageSize, logger, meterProvider)

	return systemServices{repositories: repositories, packages: packages, signingKeys: signingKeys}
}

// OpenStorage returns the store of the files, such as the packages, in the directory dir, which it creates if
// it's missing. It fails unless dir is writable, so that a misconfigured storage stops the start, and removes the
// files of writes that a crash interrupted. Its operations run in spans from tracerProvider. The caller closes it.
func OpenStorage(ctx context.Context, dir string, tracerProvider trace.TracerProvider) (*filesystem.Store, error) {
	store, err := filesystem.New(ctx, dir, tracerProvider)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	return store, nil
}

// Docs returns the OpenAPI document of the routes of NewHandler under /api/v1, but for the document and its
// UI. It panics if a feature describes its routes wrongly, a bug found when the API is built.
func Docs() *openapi.Document {
	spec := openapi.Spec{
		Info: openapi.Info{
			Title:   "pkgsilo API",
			Version: "v1",
			Description: "The HTTP API of pkgsilo. Responses are JSON, in a resource or collection envelope, and " +
				"problems are RFC 9457 Problem Details. Policies decide what the caller may do: an object that the " +
				"caller may not read is answered like a missing one, and fields that it may not read are absent.",
		},
		Security:             []openapi.SecurityScheme{apikeyapi.SecurityScheme(), sessionapi.SecurityScheme()},
		CrossOriginProtected: true,
	}
	spec.MountPublic(apiPath+healthPath, healthapi.Docs())
	spec.Mount(apiPath+identitiesPath, identityapi.Docs())
	spec.Mount(apiPath+apiKeysPath, apikeyapi.Docs())
	spec.Mount(apiPath+passwordPath, passwordapi.Docs())
	spec.Mount(apiPath+permissionPath, permissionapi.Docs())
	spec.Mount(apiPath+sessionsPath, sessionapi.Docs())
	spec.Mount(apiPath+identitySessionsPath, sessionapi.IdentityDocs())
	spec.Mount(apiPath+groupsPath, groupapi.Docs())
	spec.Mount(apiPath+policiesPath, policyapi.Docs())
	spec.Mount(apiPath+repositoriesPath, repositoryapi.Docs())
	spec.Mount(apiPath+packagesPath, packageapi.Docs())
	spec.Mount(apiPath+packageOverviewPath, packageapi.OverviewDocs())
	spec.Mount(apiPath+indexPath, indexapi.Docs())
	spec.Mount(apiPath+signingKeysPath, signingkeyapi.Docs())

	doc, err := spec.Build()
	if err != nil {
		panic(fmt.Sprintf("app: %v", err))
	}

	return doc
}

// schema returns the Cedar schema that saved policies are validated against: the resource types and
// actions that the features declare.
func schema() string {
	types := typeActions()
	declarations := make([]authz.Declaration, len(types))
	for i, t := range types {
		declarations[i] = t.Declaration()
	}

	return authz.Schema(declarations...)
}

// typeActions returns the resource types that the features declare, with their actions, for the schema and
// for the permissions that an identity may list.
func typeActions() []authz.TypeActions {
	return []authz.TypeActions{
		identityservice.Actions(),
		groupservice.Actions(),
		apikeyservice.Actions(),
		passwordservice.Actions(),
		sessionservice.Actions(),
		policyservice.Actions(),
		repositoryservice.Actions(),
		packageservice.Actions(),
		signingkeyservice.Actions(),
	}
}
