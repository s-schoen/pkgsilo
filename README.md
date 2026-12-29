# pkgsilo

Self-hosted APT and DNF repositories for Debian and RPM packages.
API-first, built for automation and AI agents, and simple enough for a small team.

[![CI](https://github.com/s-schoen/pkgsilo/actions/workflows/ci.yml/badge.svg)](https://github.com/s-schoen/pkgsilo/actions/workflows/ci.yml) [![codecov](https://codecov.io/gh/s-schoen/pkgsilo/branch/master/graph/badge.svg)](https://codecov.io/gh/s-schoen/pkgsilo) [![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/s-schoen/pkgsilo/badge)](https://scorecard.dev/viewer/?uri=github.com/s-schoen/pkgsilo) [![OpenSSF Best Practices](https://www.bestpractices.dev/projects/18873/badge)](https://www.bestpractices.dev/projects/18873) [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/dl/) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[Install](#install) · [Quickstart](#quickstart) · [Usage](#usage) · [Package clients](#package-clients) · [Configuration](#configuration) · [Development](#development)

## What it is

Small and medium organizations often build their own `.deb` and `.rpm` packages and need a place to publish them.
pkgsilo is that place: a single service that serves signed repositories to apt, dnf, yum and zypper, managed through an API, a web UI and MCP tools.

Instead of a general-purpose artifact platform, pkgsilo keeps to operating system packages and an API-first design, so that a script or an AI agent configures it as naturally as a person does.
A caching proxy for upstream repositories, as a modern alternative to apt-cacher-ng, is planned for later.

## Features

- **Repositories for apt, dnf, yum and zypper** - every publish, unpublish or delete builds the distribution's index anew, signs it and makes it live in the same transaction, served under `/repos/` with by-hash files for apt and gzip repodata that EL7's yum reads.
- **Private and public repositories** - package clients authenticate with an API key over HTTP Basic, and a policy for the anonymous principal makes a distribution public.
- **Policy-based authorization** - every request is decided by a policy; objects the caller may not read answer like missing ones.
- **Identities, groups and policies** - users and agents, group membership, and reusable rules for actions and fields.
- **API keys and password sessions** - hashed API keys for automation, and a `__Host-` session cookie for the web UI.
- **REST API with an OpenAPI document** - mounted at `/api/v1`, with RFC 9457 Problem Details and a document at `/api/v1/openapi.json`.
- **Repositories and packages** - deb and rpm repositories with their distributions, and `.deb` and `.rpm` uploads into a repository's pool, parsed, checked and never overwritten, then published into any of its distributions, such as `testing` and later `stable`, without uploading them again, one at a time or in a batch.
- **Limited versions** - a distribution can keep only the highest versions of each package: every publish removes the older ones past the limit, and deletes those that no other distribution holds.
- **Signing keys** - OpenPGP keys that sign the repositories they're linked to, generated as RSA-4096 keys or imported, with their private keys encrypted at rest under `SIGNING_KEY_SECRET`.
- **MCP tools** - identities, groups, policies, API keys, passwords, sessions, repositories, packages, signing keys and indexes are also manageable through `/mcp`; packages are uploaded and downloaded, and signing keys imported and exported, over the REST API only.
- **Embedded web UI** - a React interface in English and German, served from the same origin as the API.
- **PostgreSQL, metrics and traces** - tested against PostgreSQL 18, with Prometheus metrics and OTLP/HTTP spans.

## Install

pkgsilo runs on Linux, on amd64 and arm64, and needs a PostgreSQL 18 database.
The [releases page](https://github.com/s-schoen/pkgsilo/releases) has a Debian package and a plain binary for each architecture, and every release has container images too.
All of them embed the web UI.

The commands below install version 1.0.0 on amd64:

```sh
VERSION=1.0.0
ARCH=amd64 # or arm64
```

### Debian package

For Debian, Ubuntu and their derivatives with systemd:

```sh
curl -fLO "https://github.com/s-schoen/pkgsilo/releases/download/v${VERSION}/pkgsilo_${VERSION}_linux_${ARCH}.deb"
sudo apt install "./pkgsilo_${VERSION}_linux_${ARCH}.deb"
```

The package installs a systemd service, which starts only once you have set its database: [Debian package](docs/operators.md#debian-package) in the operator guide has the next steps, upgrades included.

### Binary

Download the binary with the checksums, check it, and install it:

```sh
curl -fLO "https://github.com/s-schoen/pkgsilo/releases/download/v${VERSION}/pkgsilo_${VERSION}_linux_${ARCH}"
curl -fLO "https://github.com/s-schoen/pkgsilo/releases/download/v${VERSION}/checksums.txt"
sha256sum --check --ignore-missing checksums.txt
sudo install -m 0755 "pkgsilo_${VERSION}_linux_${ARCH}" /usr/local/bin/pkgsilo
```

It's static and has no dependencies, and reads its [configuration](#configuration) from the environment.

### Container images

`ghcr.io/s-schoen/pkgsilo` has two variants, each for `linux/amd64` and `linux/arm64`:

- Distroless, with no shell, as user and group 65532.
- Debian 13 with bash, as the same user and group; its tags end in `-trixie`.
  `docker exec -it <container> bash` opens the shell; `docker exec -it -u 0 <container> bash` opens it as root.

| Tag                | With bash                 | What it is                                                             |
| ------------------ | ------------------------- | ---------------------------------------------------------------------- |
| `1.0.0`            | `1.0.0-trixie`            | Exactly that release.                                                  |
| `1.0`              | `1.0-trixie`              | The newest `1.0.x` release.                                            |
| `1`                | `1-trixie`                | The newest `1.x.y` release.                                            |
| `latest`           | `latest-trixie`           | The newest release.                                                    |
| `edge`             | `edge-trixie`             | The newest commit on master, not released yet.                         |
| `<short-commit>`   | `<short-commit>-trixie`   | Exactly that commit on master.                                         |

Pin an exact version for a deployment that changes only when you update it.
Only a major version breaks things, so read the release notes before you move to one.

The server creates and upgrades its database schema when it starts, so all it needs is an empty PostgreSQL database that the container reaches (on Linux, `--network host` reaches `localhost`):

```sh
export DATABASE_URL='postgres://pkgsilo:pkgsilo@localhost:5432/pkgsilo?sslmode=disable'
# Once; reuse the same value on every start, since changing it invalidates every API key.
export API_KEY_PEPPER="$(openssl rand -hex 32)"
# Once as well; keep it with your backups, since the private signing keys are lost without it.
export SIGNING_KEY_SECRET="$(openssl rand -hex 32)"

docker run --rm --network host \
  -e DATABASE_URL="$DATABASE_URL" \
  -e API_KEY_PEPPER="$API_KEY_PEPPER" \
  -e SIGNING_KEY_SECRET="$SIGNING_KEY_SECRET" \
  -v pkgsilo-data:/var/lib/pkgsilo \
  ghcr.io/s-schoen/pkgsilo:latest
```

The packages are stored in `/var/lib/pkgsilo` (`STORAGE_DIR`), which belongs to user and group 65532.
Mount a named volume or a directory owned by 65532 there: without one, the packages are lost with the container.

On a new database, create an administrator, who logs in with the password that this asks for:

```sh
docker exec -it <container> pkgsilo identity create admin --admin
```

The API and the web UI are on port 8080, and `/metrics` is on 9090.
With a database outside the host, drop `--network host`, publish the ports with `-p 8080:8080 -p 9090:9090`, and use the database's address in `DATABASE_URL`.
The image needs the same [configuration](#configuration) as the binary.
Before an upgrade, read [Migrations](docs/operators.md#migrations) in the operator guide.

### Verify a download

The files and the images of a release carry a signed attestation that this repository's release workflow built them.
The [GitHub CLI](https://cli.github.com), logged in, checks it, for a file and for an image:

```sh
gh attestation verify "pkgsilo_${VERSION}_linux_${ARCH}.deb" --repo s-schoen/pkgsilo
gh attestation verify "oci://ghcr.io/s-schoen/pkgsilo:${VERSION}" --repo s-schoen/pkgsilo
```

The images of `edge` and of single commits have no attestation.

Every release after 1.0.0 lists what it contains in SBOMs, in SPDX format:

| SBOM                                             | What it lists                                                     |
| ------------------------------------------------ | ----------------------------------------------------------------- |
| `pkgsilo_<version>_linux_<arch>.spdx.json`       | The Go modules of the binary, which the Debian package has too.   |
| `pkgsilo_<version>_ui.spdx.json`                 | The npm packages of the embedded web UI.                          |
| `pkgsilo_<version>_all.spdx.json`                | Both of these, for both architectures, in one file.               |
| Attached to each image, for each platform        | The Go modules and the Debian packages of the image.              |

The files are on the releases page, and `gh attestation verify` checks them like the others.
Docker with Buildx prints the SBOM of an image:

```sh
docker buildx imagetools inspect "ghcr.io/s-schoen/pkgsilo:${VERSION}" \
  --format "{{ json (index .SBOM \"linux/${ARCH}\").SPDX }}"
```

It doesn't list the npm packages of the web UI: they're in `pkgsilo_<version>_ui.spdx.json`.

### Build from source

Building needs:

- Go 1.27 or later;
- [Task](https://taskfile.dev) and the tools pinned in `mise.toml`, installed with `mise install`;
- Docker, for the development database that `task db:up` starts, unless you have PostgreSQL elsewhere;
- Node 26 and pnpm 12, only for the web UI.

```sh
git clone https://github.com/s-schoen/pkgsilo.git
cd pkgsilo
task build
```

This writes `build/pkgsilo` without the web UI; `task build:prod` builds it with the web UI.

## Quickstart

The shortest path from a checkout, with the tools of [Build from source](#build-from-source), uses the PostgreSQL container from `docker-compose.dev.yaml`; the commands assume Linux or WSL.

```sh
cp .env.example .env
sed -i "s/^API_KEY_PEPPER=.*/API_KEY_PEPPER=$(openssl rand -hex 32)/" .env
sed -i "s/^SIGNING_KEY_SECRET=.*/SIGNING_KEY_SECRET=$(openssl rand -hex 32)/" .env
task db:up
task run
```

On its first start, pkgsilo migrates the empty database, and warns that nobody can log in yet:

```text
{"level":"WARN","msg":"nobody can log in, since there are no identities: create an administrator with `pkgsilo identity create <username> --admin`"}
{"level":"INFO","msg":"server started","server":"api","addr":"[::]:8080","tls":false}
```

Leave it running, and create the administrator `admin` in another terminal; the command asks for a password:

```sh
task run -- identity create admin --admin
```

Check that the server is up:

```sh
curl http://localhost:8080/api/v1/health
```

```json
{"status":"healthy","service":"pkgsilo","components":[{"name":"database","status":"healthy"},{"name":"storage","status":"healthy"}]}
```

Log in as `admin` with curl and [jq](https://jqlang.org), and create an API key, here in bash or zsh.
The password is typed without echo and reaches curl through pipes, so it stays out of the shell history and the process list:

```bash
printf 'Password: '; read -rs PASSWORD; echo
export PKGSILO_KEY=$(printf '%s' "$PASSWORD" | jq -Rs '{username: "admin", password: .}' |
  curl -sS --fail-with-body -o /dev/null -c - --json @- http://localhost:8080/api/v1/sessions |
  curl -sS --fail-with-body -b - --json '{"name":"quickstart"}' http://localhost:8080/api/v1/identities/me/api-keys |
  jq -r '.data.key // empty')
unset PASSWORD
```

`PKGSILO_KEY` now holds the key, which pkgsilo shows only this once, for the commands under [Usage](#usage).
The [operator guide](docs/operators.md#first-start) has more on creating administrators.

`task run` builds without the web UI, so `/` shows a placeholder page.
To use the UI, run `task build:prod` and start `build/pkgsilo` instead.

Stop the database with `task db:down`.

## Usage

The API lives under `/api/v1`.
API keys go in the `X-API-Key` header; a browser uses the session cookie from `POST /api/v1/sessions`.
Errors are RFC 9457 Problem Details.
The full API is described by the OpenAPI document at `/api/v1/openapi.json`.

Create an identity, with the API key from the [quickstart](#quickstart) in `PKGSILO_KEY`:

```sh
curl -s -X POST http://localhost:8080/api/v1/identities \
  -H "X-API-Key: $PKGSILO_KEY" \
  -H "Content-Type: application/json" \
  -d '{"username":"deploy-bot","displayName":"Deploy Bot"}'
```

```json
{"data":{"id":"…","username":"deploy-bot","displayName":"Deploy Bot","disabled":false,"disabledAt":null,"createdBy":"…","updatedBy":"…","createdAt":"2026-11-22T17:38:04Z","updatedAt":"2026-11-22T17:38:04Z"}}
```

Upload a package into a repository, as the raw request body, and publish it into its distribution `testing`.
The repository's format decides how the file is parsed; uploading the same file again answers with the existing package:

```sh
curl -s -X POST "http://localhost:8080/api/v1/repositories/$REPOSITORY_ID/packages?distribution=testing" \
  -H "X-API-Key: $PKGSILO_KEY" \
  -H 'Content-Type: application/octet-stream' \
  --data-binary @hello_2.10-3_amd64.deb
```

Without the `Content-Type` header, `curl --data-binary` sends `application/x-www-form-urlencoded`, which the upload refuses with a 415.
Promote the package into `stable` later, with the ID from the upload's response:

```sh
curl -s -X PUT "http://localhost:8080/api/v1/repositories/$REPOSITORY_ID/packages/$PACKAGE_ID/distributions/stable" \
  -H "X-API-Key: $PKGSILO_KEY"
```

Replace a package in `stable` with a newer one in one step, which builds one new index:

```sh
curl -s -X POST "http://localhost:8080/api/v1/repositories/$REPOSITORY_ID/packages/publications" \
  -H "X-API-Key: $PKGSILO_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"distribution":"stable","publish":["'"$NEW_ID"'"],"unpublish":["'"$OLD_ID"'"]}'
```

Download the OpenAPI document for a client generator:

```sh
curl -s http://localhost:8080/api/v1/openapi.json > openapi.json
```

## Package clients

Every distribution is served under `/repos/{repository}/`, where apt, dnf, yum and zypper read it with an API key as the password of HTTP Basic authentication.
The "Use" tab of a distribution's page in the web UI shows the setup for your server; for the repository `internal` with its distribution `stable` on apt:

```sh
sudo install -d -m 0755 /etc/apt/keyrings
sudo curl -fsSL -u 'token:<API key>' -o /etc/apt/keyrings/internal.asc https://pkgs.example.com/repos/internal/key.asc

sudo tee /etc/apt/sources.list.d/internal.sources >/dev/null <<'SOURCE'
Types: deb
URIs: https://pkgs.example.com/repos/internal
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/internal.asc
SOURCE

sudo install -m 0600 /dev/null /etc/apt/auth.conf.d/internal.conf
sudo tee /etc/apt/auth.conf.d/internal.conf >/dev/null <<'AUTH'
machine https://pkgs.example.com/repos/internal/
login token
password <API key>
AUTH

sudo apt update
```

and on dnf or yum, `/etc/yum.repos.d/internal-stable.repo`, readable by root only:

```ini
[internal-stable]
name=internal stable
baseurl=https://pkgs.example.com/repos/internal/dists/stable/
enabled=1
gpgcheck=0
repo_gpgcheck=1
gpgkey=https://pkgs.example.com/repos/internal/key.asc
username=token
password=<API key>
```

The [client guide](docs/clients.md) covers zypper, public distributions, unsigned repositories and what changing a repository's key means for its clients.

## Configuration

pkgsilo reads its configuration from the environment; `task run` loads `.env`.
These are the settings most deployments touch:

| Variable                       | Default | Purpose                                                          |
| ------------------------------ | ------- | ---------------------------------------------------------------- |
| `ENV`                          | `prod`  | `dev` enables human-friendly, colored logs.                      |
| `HTTP_ADDR`                    | `:8080` | Address of the API and web UI.                                   |
| `TLS_CERT_FILE`                | -       | Path of the PEM certificate chain; with the key, serves HTTPS.   |
| `TLS_KEY_FILE`                 | -       | Path of the certificate's PEM private key.                       |
| `HSTS_MAX_AGE`                 | -       | How long browsers use only HTTPS for the host; needs TLS.        |
| `DATABASE_URL`                 | -       | PostgreSQL connection string, required.                          |
| `API_KEY_PEPPER`               | -       | Secret for API key hashes, at least 32 characters, required.     |
| `SIGNING_KEY_SECRET`           | -       | Secret of the signing keys, at least 32 characters, required.    |
| `STORAGE_DIR`                  | -       | Package directory, required; the images and the deb set it.       |
| `MAX_PACKAGE_SIZE`             | 1 GiB   | Largest package an upload accepts, in bytes.                     |
| `LOG_LEVEL`                    | `info`  | Minimum log level.                                               |
| `METRICS_ADDR`                 | `:9090` | Address of `/metrics`; an empty value turns metrics off.         |
| `OTEL_EXPORTER_OTLP_ENDPOINT`  | -       | OTLP/HTTP endpoint for traces; unset turns tracing off.          |
| `SESSION_IDLE_TIMEOUT`         | `1h`    | How long a session survives without a request.                   |
| `SESSION_MAX_AGE`              | `24h`   | How long a session survives after its login.                     |

`.env.example` documents every variable, including `DATABASE_MAX_CONNS` and `TRUSTED_PROXIES`.
The [operator guide](docs/operators.md) covers first start, TLS, storage and backups, passwords and sessions, and serving repositories.

## Development

- `task test` runs every test on real PostgreSQL databases; Docker is required.
- `task test:short` runs the tests that need no database.
- `task lint` runs golangci-lint, and `task generate` regenerates the mocks.
- `task ui:dev` serves the UI with a proxy to `task run`; `task ui:dev:mock` needs no backend.
- `task ui:test` and `task ui:lint` test and lint the web UI.
- `task build:prod` builds the binary with the embedded UI.
- `task release:snapshot` builds the files of a release into `build/release`, without publishing them.

Read [`docs/agents/`](docs/agents/) before changing layer code, authorization, MCP tools or the OpenAPI document.
[`ui/AGENTS.md`](ui/AGENTS.md) covers the web UI.

Report a bug or ask a question in a [GitHub issue](https://github.com/s-schoen/pkgsilo/issues), and a vulnerability as the [security policy](SECURITY.md) says.
[`CONTRIBUTING.md`](CONTRIBUTING.md) says what a bug report should hold and what a pull request needs to be accepted.

## Documentation

- [Client guide](docs/clients.md) - apt, dnf, yum and zypper, authentication, public and unsigned repositories.
- [Operator guide](docs/operators.md) - the Debian package, first start, lost passwords, TLS, storage and backups, passwords and sessions, serving repositories behind a proxy.
- [Contributing](CONTRIBUTING.md) - how to report a bug, propose a change, and what a change needs to be accepted.
- [Security policy](SECURITY.md) - supported versions, how to report a vulnerability, and when it gets fixed.
- `GET /api/v1/openapi.json` - every endpoint of the API.

## License

MIT - see [LICENSE](LICENSE).
