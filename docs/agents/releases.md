# Releases

Pushing a version tag publishes a release: `release.yml` builds the files and images and makes them public without another approval.
So push, move or delete a tag only when the maintainer asks for exactly that.

## Versions

- A release is an annotated tag `vX.Y.Z` on master, and a candidate for it `vX.Y.Z-rc.N`.
  File names, image tags and `pkgsilo --version` have no `v`.
- Until `1.0.0`, a minor version may break things, so a breaking change raises the minor version.
- Only the latest release gets fixes, as a new version from master; there are no maintenance branches.

## Make a release

1. Fetch master and the tags, and check out the commit to release:

   ```sh
   git fetch origin master --tags
   git switch --detach origin/master
   ```

2. Choose the version: `cog bump --auto --dry-run` proposes one from the commits since the last release.
   Without `--dry-run`, it commits and tags by itself.
   It proposes too little for some commits: a patch version for a breaking `fix!`, and nothing for a breaking `refactor!` or for `perf`.
   So list the breaking changes yourself, and raise the minor version if there are any (from `1.0.0` on, the major one):

   ```sh
   git log --oneline --extended-regexp --grep='^[a-z]+(\([^)]+\))?!:' <last release>..HEAD
   ```

3. Write the tag's message into a file outside the repository.
   The first line is the version, then comes an **empty line**, then the release notes in Markdown: highlights, and what to do before or after the upgrade.
   Without the empty line, git takes the notes for the subject and the release has none.
   The workflow adds the list of commits since the last stable release below them; the first stable release has no list.
4. Tag the commit.
   `--cleanup=whitespace` keeps the headings, which git otherwise drops as comments:

   ```sh
   git tag -a v0.2.0 --cleanup=whitespace -F <file>
   ```

5. Check the tag, and that the notes are complete:

   ```sh
   packaging/release/check-tag.sh v0.2.0
   git tag -l --format='%(contents:body)' v0.2.0
   ```

6. Push only this tag: `git push origin v0.2.0`.
7. Follow the run with `gh run watch`.
   The release is done once `gh release view v0.2.0` shows two binaries, two debs and `checksums.txt`, and no draft.

A candidate takes the same steps.
Make one when the workflow, the packaging or the migrations changed in a way that only a real release shows.

## What the workflow does

`check` (the script of step 5) → `ci` → `files` and `images` at the same time, then `attest-images` → `publish`.

- `files` uploads to a **draft** release, and `images` pushes only the exact version's tags.
- `publish` moves the tags `X.Y`, `X` (from `1.0.0` on) and `latest`, if this is the newest stable version, and then publishes the draft as its last step.
- A candidate becomes a pre-release and moves no tag.
- A published release never changes: `check` refuses its tag.

One release runs at a time and a second one waits.
A third one cancels the waiting one, which can then be rerun.

## When it fails

- **The check refuses the tag:** its error says what to do.
- **A flaky step or an outage:** rerun with `gh run rerun <run-id> --failed`, or the whole run without `--failed`.
  It replaces the draft.
  Never rerun the job `images` alone once the release is published: it would push the exact tags again.
- **The commit needs a fix:** merge the fix to master first.
  Then take the next `rc.N` for a candidate.
  For a stable version that isn't published, delete the tag and tag the fixed commit anew:

  ```sh
  git push --delete origin v0.2.0
  git tag -d v0.2.0
  ```

  The new run replaces the draft and the images.
- **A published release is broken:** release a new patch version.

## Delete a candidate

1. Delete the release with its tag, then the local tag:

   ```sh
   gh release delete v0.2.0-rc.1 --cleanup-tag
   git tag -d v0.2.0-rc.1
   ```

2. Delete the versions tagged `0.2.0-rc.1` and `0.2.0-rc.1-trixie` on the [versions page](https://github.com/s-schoen/pkgsilo/pkgs/container/pkgsilo/versions) of the image.

Take a new number for the next candidate instead of reusing a deleted one.
