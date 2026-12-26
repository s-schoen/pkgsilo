# The release workflow

Pushing a version tag publishes a release: `release.yml` builds the files and images and makes them public without another approval.
So push, move or delete a tag only when the maintainer asks for exactly that.

## What the workflow does

`check` (`packaging/release/check-tag.sh`) → `ci` → `files` and `images` at the same time, then `attest-images` → `publish`.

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
- **A published release is broken:** release a new patch version from master.
  Only the latest release gets fixes, as `SECURITY.md` promises; there are no maintenance branches.

## Delete a candidate

1. Delete the release with its tag, then the local tag:

   ```sh
   gh release delete v0.2.0-rc.1 --cleanup-tag
   git tag -d v0.2.0-rc.1
   ```

2. Delete the versions tagged `0.2.0-rc.1` and `0.2.0-rc.1-trixie` on the [versions page](https://github.com/s-schoen/pkgsilo/pkgs/container/pkgsilo/versions) of the image.

Take a new number for the next candidate instead of reusing a deleted one.
