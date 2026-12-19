#!/bin/bash
# Checks that a tag can be released, and prints what the release workflow needs to know about it:
#
#   packaging/release/check-tag.sh v0.2.0
#
#   version=0.2.0          the version without the v
#   previous-tag=v0.1.0    the last stable release before it, empty if there's none
#   latest=true            whether it's the newest stable version
#   floating-tags=0.2 latest   the image tags that move to it, empty unless it's the newest stable version
#
# The tag and master come from the local clone, whose master is origin/master. The releases come from GitHub, through gh:
# only a published release counts, not a tag whose release failed.
set -euo pipefail

fail() {
	# The prefix shows the message on the summary page of a workflow run.
	echo "${GITHUB_ACTIONS:+::error::}$*" >&2
	exit 1
}

[ $# -eq 1 ] || fail "usage: $0 <tag>"
tag=$1

number='(0|[1-9][0-9]*)'
[[ $tag =~ ^v($number\.$number\.$number)(-rc\.$number)?$ ]] ||
	fail "$tag isn't a version: name the tag vX.Y.Z, or vX.Y.Z-rc.N for a candidate. Delete this one and push a new one."
version=${tag#v}
stable=${BASH_REMATCH[1]} # Of a candidate, the version that it's a candidate for.
major=${BASH_REMATCH[2]}
minor=${BASH_REMATCH[3]}
candidate=${BASH_REMATCH[5]}

type=$(git cat-file -t "refs/tags/$tag" 2>/dev/null) || fail "$tag doesn't exist in this clone: run git fetch --tags."
[ "$type" = tag ] ||
	fail "$tag isn't annotated, so it has no release notes: delete it and create it again with git tag -a."
git rev-parse --verify --quiet refs/remotes/origin/master >/dev/null ||
	fail "This clone has no origin/master: run git fetch origin master."
git merge-base --is-ancestor "refs/tags/$tag^{commit}" refs/remotes/origin/master ||
	fail "The commit of $tag isn't on master: delete the tag, merge the commit, and tag it on master."

# An assignment of its own, so that a failure of gh ends the script.
published=$(gh api --paginate 'repos/{owner}/{repo}/releases?per_page=100' --jq '.[] | select(.draft | not) | .tag_name')
if grep --quiet --line-regexp --fixed-strings -- "$tag" <<<"$published"; then
	fail "$tag is already published, and a published release doesn't change: release a new version instead."
fi

# The published stable versions and this one, oldest first. This one stands at its place even if it's a candidate.
versions=$({ sed -nE 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' <<<"$published" && echo "$stable"; } | sort --version-sort --unique)
previous=$(sed "/^${stable//./\\.}\$/,\$d" <<<"$versions" | tail -n 1)

latest=false
floating=
if [ -z "$candidate" ] && [ "$(tail -n 1 <<<"$versions")" = "$stable" ]; then
	latest=true
	floating="$major.$minor latest"
	# Until 1.0.0, a minor version may break things, so there's no tag 0.
	[ "$major" = 0 ] || floating="$major.$minor $major latest"
fi

echo "version=$version"
echo "previous-tag=${previous:+v$previous}"
echo "latest=$latest"
echo "floating-tags=$floating"
