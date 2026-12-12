#!/bin/sh
# Writes what createrepo_c, the tool that builds Fedora's and RHEL's repositories, makes of the rpm fixtures in
# core/packagefile/rpm/testdata, so that the tests can compare Render's output with it. Run it from anywhere: it
# starts itself again in a Fedora container.
#
# Each case is a directory under createrepo_c/ with repomd.xml and the decompressed primary.xml, filelists.xml and
# other.xml: "fixtures" of hello, greeting and toolbox, and "empty" without packages. The packages' files get the
# time 1767225600, and repomd.xml the revision 7 and its timestamps.
set -eu

image=fedora:43

if [ "${IN_CONTAINER:-}" != 1 ]; then
	dir=$(cd "$(dirname "$0")" && pwd)
	exec docker run --rm -e IN_CONTAINER=1 -v "$dir:/work:Z" -v "$dir/../../../packagefile/rpm/testdata:/fixtures:ro,Z" \
		-w /work "$image" sh /work/createrepo.sh
fi

dnf install -q -y createrepo_c >/dev/null

# createrepo <case> <fixture>...: runs createrepo_c on a directory of the fixtures.
createrepo() {
	repo=/tmp/repos/$1
	shift
	mkdir -p "$repo"
	for fixture in "$@"; do
		cp "/fixtures/$fixture" "$repo/"
		touch -d @1767225600 "$repo/$fixture"
	done
	createrepo_c --quiet --general-compress-type=gz --no-database --revision 7 --set-timestamp-to-revision "$repo"

	out=createrepo_c/$(basename "$repo")
	rm -rf "$out"
	mkdir -p "$out"
	cp "$repo/repodata/repomd.xml" "$out/"
	for kind in primary filelists other; do
		gzip -d -c "$repo"/repodata/*-"$kind".xml.gz >"$out/$kind.xml"
	done
}

createrepo fixtures hello.rpm greeting.rpm toolbox.rpm
createrepo empty

createrepo_c --version >createrepo_c/VERSION
chown -R "$(stat -c %u:%g /work)" /work/createrepo_c
