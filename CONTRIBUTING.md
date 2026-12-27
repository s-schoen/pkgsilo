# Contributing to pkgsilo

Bug reports, questions and changes are welcome.

## Bugs and questions

Open a [GitHub issue](https://github.com/s-schoen/pkgsilo/issues).
For a bug, include:

- the version, which `pkgsilo --version` prints and the server logs when it starts;
- how you installed it: the Debian package, the binary or a container image;
- the steps that lead to the bug, what you expected and what happened instead;
- the server's logs from that time, without passwords, API keys and other secrets.

**Never report a vulnerability in a public issue**: [SECURITY.md](SECURITY.md) says how to report it privately.

## Changes

Changes come as pull requests to `master`.
Before you start on a larger one, such as a new feature or a change of the API, open an issue, so that we agree on the approach first.

[Build from source](README.md#build-from-source) lists the tools you need, and [Development](README.md#development) the tasks.
Install the git hooks once per clone:

```sh
mise install
task hooks:install
```

### Requirements

A pull request is accepted when:

- the [prek](https://prek.j178.dev) hooks pass; they run on every commit, and `task hooks:run` runs them on all files;
- CI passes;
- its commit messages are [Conventional Commits](https://www.conventionalcommits.org), such as `fix(ui): keep the filter after a reload`, which a hook checks with `cog`;
- it has the tests that the next section asks for;
- it updates the documentation of what it changes.

The coding style is what the tools enforce, all of them run by the hooks:

- Go: golangci-lint, which also formats with gofumpt;
- the web UI: oxlint, oxfmt and stylelint;
- Markdown: rumdl.

### Tests

New or changed behaviour comes with automated tests in the same pull request, and a bug fix with a test that fails without the fix.

| Command           | What it runs                                               | Needs                                            |
| ----------------- | ---------------------------------------------------------- | ------------------------------------------------ |
| `task test`       | every Go test, on real PostgreSQL databases, with coverage | Docker                                           |
| `task test:short` | the Go tests that need no database                         | -                                                |
| `task ui:test`    | the web UI's tests and stories                             | Node and pnpm; it downloads Chromium when needed |

CI runs all of them on every pull request and on every commit to `master`, and once more before a release is published.
A branch without a pull request gets no CI.

### Dependencies

Add a dependency only when it saves more than it costs: prefer the standard library and what the project already uses, then maintained projects whose license lets pkgsilo stay MIT.
The check `dependency-review` fails a pull request that adds a dependency with another license, or with a known vulnerability of moderate severity or higher; `.github/dependency-review-config.yml` lists the licenses it accepts.

They come from the public registries of their ecosystems, and their versions are tracked in the repository:

- `go.mod` and `go.sum` hold the Go modules, with their checksums;
- `ui/package.json` and `ui/pnpm-lock.yaml` hold the packages of the web UI, which are installed from the lockfile only;
- `mise.toml` holds the exact versions of the development tools.

[Renovate](https://docs.renovatebot.com) opens the pull requests that update them (`.github/renovate.json5`).
It waits until a release has been public for 3 days, in case it was hijacked, but proposes the fix of a known vulnerability at once.

### Secrets

Never commit a password, key or token, not even an expired one.
Only tests and their `testdata/` may hold throwaway keys, generated for that purpose.
If a secret got into a commit that you pushed, revoke it first, since removing the commit isn't enough.

CI has no stored secrets: its workflows use only the token that GitHub issues for each run, and OIDC.
Keep it that way in a change to `.github/workflows/`.

## License

pkgsilo is under the [MIT license](LICENSE), and by contributing you agree that your contribution is too.
