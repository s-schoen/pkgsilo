---
name: release
description: Publish a new release of pkgsilo, or a candidate for one.
argument-hint: "[version | rc]"
disable-model-invocation: true
---

# Release

Pushing a version tag publishes a release without another approval, and a published release can't be changed.
So steps 1 to 4 stay local, step 5 asks the user once, and only then does anything leave this machine.
The arguments may name the version, or ask for a candidate with `rc`; without any, propose one.

`<last>` is the latest stable release, `gh release view --json tagName --jq .tagName`, and `<tag>` is the new one.

## 1. Check master

Run `git fetch origin master --tags`, then check each of these:

- The checkout is on master, clean, and at `origin/master`.
- `git log <last>..HEAD` has something to release: a `feat`, `fix`, `perf` or breaking commit, or an updated dependency that the binary or the images ship.
- Every run on the commit succeeded; wait for one that's still running:

  ```sh
  gh run list --commit "$(git rev-parse HEAD)" --branch master --json workflowName,status,conclusion
  ```

- Released migrations are untouched, since databases have already applied them: every line of `git diff --name-status <last> HEAD -- 'migrations/*.sql'` is an added file, with a newer timestamp than all of `<last>`'s.
- No open alert reaches the thresholds of `SECURITY.md`: both commands succeed and print nothing.

  ```sh
  gh api --paginate 'repos/{owner}/{repo}/code-scanning/alerts?state=open' --jq '.[]
    | select(.tool.name != "CodeQL" or (.rule.security_severity_level | IN("high", "critical")))
    | select(.tool.name != "govulncheck" or .rule.severity == "error")
    | [.tool.name, .rule.id, .html_url] | @tsv'
  gh api --paginate 'repos/{owner}/{repo}/dependabot/alerts?state=open' --jq '.[]
    | select(.security_advisory.severity != "low")
    | [.security_advisory.severity, .dependency.package.name, .html_url] | @tsv'
  ```

  govulncheck reports no severity, but `error` means that pkgsilo calls the vulnerable code, so each of those counts.
  An alert that doesn't affect pkgsilo is dismissed on GitHub with its reason, which is the user's decision: propose it, but never dismiss one yourself.

Done when all five hold.
Otherwise, stop and tell the user which one doesn't and what would fix it.

## 2. Find what changed for users

Read every commit since `<last>` with its body, then the diff since `<last>` of what users depend on:

| Path | What to look for |
| --- | --- |
| `.env.example`, `packaging/deb/pkgsilo.env`, `core/config/` | New, renamed or required settings, and changed defaults |
| `migrations/` | Migrations that delete data, or run long on a large table |
| `app/testdata/openapi.json` | Removed or changed routes and members |
| `app/testdata/schema.cedarschema` | Renamed types and actions, which break existing policies |
| `feature/*/tools/` | Renamed MCP tools and changed inputs |
| `packaging/deb/`, `Dockerfile` | Paths, the user, ports, dependencies |
| `docs/operators.md`, `docs/clients.md` | New instructions for existing installations |

A breaking change counts whether or not its commit has a `!`.

Done when every commit and every row is accounted for, and you have a list of the breaking changes, each with what the user of it has to do.

## 3. Choose the version

- **Form:** the tag is `vX.Y.Z`, or `vX.Y.Z-rc.N` for a candidate.
  File names, image tags and `pkgsilo --version` have no `v`.
- **Number:** a breaking change or a `feat` raises the minor version, and anything else the patch version.
  Until `1.0.0`, a minor version may break things; from then on, a breaking change raises the major version.
- **Candidate or stable:** propose a candidate first if `release.yml`, `docker.yml`, `.goreleaser.yaml`, `Dockerfile`, `packaging/` or `migrations/` changed in a way that only a real release shows.
- **Candidate's number:** one above the highest ever used, deleted ones included, which the workflow's runs still name:

  ```sh
  gh run list --workflow release.yml --limit 100 --json headBranch --jq '.[].headBranch'
  ```

If the user named a lower version than these rules give, keep theirs and say so in step 5.

## 4. Prepare the release

Write the tag's message into a file in the scratchpad: `<tag>` on the first line, an **empty line**, then the notes in Markdown.
Without the empty line, git takes the notes for the subject, and the release has none.

- Write for the people who run and use pkgsilo: what they can do now, or what no longer goes wrong.
  The workflow adds the list of commits below the notes, so pick the highlights instead of repeating it.
- Take the style from the last notes, `git tag -l --format='%(contents:body)' <last>`, and start from the candidate's if this version had one.
- `## Highlights` comes first, then `## Upgrade` with what to do before and after it: every breaking change of step 2, and new settings, which an upgrade never adds to an existing `/etc/pkgsilo/pkgsilo.env`.
  If there's nothing special to do, say that the usual upgrade is enough, and link to "Upgrading" in `docs/operators.md`.
- Put each paragraph and list item on a single line, unlike in the repository's Markdown: GitHub shows every line break of release notes.
- Link to files at the tag, as in `https://github.com/s-schoen/pkgsilo/blob/<tag>/docs/operators.md#upgrading`.

For a stable version, also replace the last version in the docs: the install commands and the table of image tags (`X.Y.Z` and `X.Y`) in `README.md`, and the file name in `docs/operators.md`.
Leave the change uncommitted.

Done when every breaking change has its instructions in the notes, and for a stable version, `git grep -nF '<last, without the v>' README.md docs/operators.md` prints nothing.

## 5. Ask the user

Show in one message:

- the version, why it's that one, and whether it's a candidate;
- the commit, with its subject;
- the notes in full;
- the diff of the docs.

Then ask whether to publish it, naming what that does: open a pull request with the docs and merge it once its checks pass (stable only), then push the tag, which makes the release public.
After a change to any of it, show the new state and ask again.

Done when the user has approved exactly what you're about to push.

## 6. Publish

1. For a stable version, bring the docs to master through a pull request, which the approval of step 5 covers:

   ```sh
   git switch -c release/X.Y.Z
   git commit -am 'docs(install): update the version to X.Y.Z'
   git push -u origin release/X.Y.Z
   gh pr create --base master --fill
   gh pr checks --watch
   ```

   Right after the pull request is opened, `gh pr checks` may find no checks yet: run it again.
   Once all of them have passed, run `git fetch origin master`.
   If `origin/master` is no longer the approved commit, master has moved: close the pull request, delete its branch, and start again at step 1.
   Otherwise merge it, and go to the merged commit:

   ```sh
   gh pr merge --rebase
   git switch master
   git pull --ff-only origin master
   ```

   If a check fails, stop and tell the user: a fix changes what they approved.
2. Tag the approved commit, which for a stable version is the merged one, `gh pr view release/X.Y.Z --json mergeCommit --jq .mergeCommit.oid`.
   Its parent has to be the commit of step 5; otherwise something else got merged in between, so ask the user again.
   `--cleanup=whitespace` keeps the headings, which git otherwise drops as comments:

   ```sh
   git tag -a <tag> --cleanup=whitespace -F <file> <commit>
   ```

3. Check the tag, and that the notes are the approved ones:

   ```sh
   packaging/release/check-tag.sh <tag>
   git tag -l --format='%(contents:body)' <tag>
   ```

4. Push only this tag: `git push origin <tag>`.

## 7. Follow the run

It takes about 10 minutes, so watch it in the background:

```sh
gh run list --workflow release.yml --branch <tag> --limit 1 --json databaseId --jq '.[].databaseId'
gh run watch <run-id> --exit-status --compact
```

If it fails, read its log with `gh run view <run-id> --log-failed` and follow "When it fails" in [workflow.md](workflow.md).
Ask before you delete or push a tag again: the approval of step 5 was for this one.

Done when `gh release view <tag>` shows two binaries, two debs, four SBOMs (`_linux_amd64.spdx.json`, `_linux_arm64.spdx.json`, `_ui.spdx.json` and `_all.spdx.json`) and `checksums.txt`, no draft, and a pre-release only for a candidate.
Give the user the link.
After a candidate, say what to try on it; after a stable version, offer to delete its candidates ("Delete a candidate" in [workflow.md](workflow.md)).
