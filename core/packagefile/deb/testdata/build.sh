#!/bin/sh
# Builds the .deb fixtures in this directory with the real dpkg-deb, so that the parser's tests prove it against the
# tool that builds Debian's packages. Run it from anywhere: it starts itself again in a Debian container.
#
# The valid fixtures hold the same package, one per control archive compression, and hello.control holds what
# `dpkg-deb --field` prints for it. The broken and hostile fixtures are named after what's wrong with them.
set -eu

image=debian:trixie-slim

if [ "${IN_CONTAINER:-}" != 1 ]; then
	dir=$(cd "$(dirname "$0")" && pwd)
	exec docker run --rm -e IN_CONTAINER=1 -v "$dir:/work:Z" -w /work "$image" sh /work/build.sh
fi

export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -qq -y --no-install-recommends binutils >/dev/null

# Fixed times, so that rebuilding changes no bytes.
export SOURCE_DATE_EPOCH=1767225600
build=$(mktemp -d)

# package <dir> <control>: creates a package tree with the control file and a small data file.
package() {
	mkdir -p "$1/DEBIAN" "$1/usr/share/doc/hello"
	printf '%s\n' "$2" >"$1/DEBIAN/control"
	printf 'Hello, world.\n' >"$1/usr/share/doc/hello/README"
	touch -d "@$SOURCE_DATE_EPOCH" "$1/DEBIAN/control" "$1/usr/share/doc/hello/README"
}

control='Package: hello
Version: 1:2.10-3
Architecture: amd64
Maintainer: Jane Doe <jane@example.org>
Depends: libc6 (>= 2.34)
Section: devel
Priority: optional
Homepage: https://example.org/hello
Description: greets the world
 The hello program prints a friendly greeting.
 .
 It is a test fixture.'

package "$build/hello" "$control"
for compression in none gzip xz zstd; do
	dpkg-deb --root-owner-group -Z"$compression" --build "$build/hello" "hello_$compression.deb" >/dev/null
done
dpkg-deb --field hello_gzip.deb >hello.control

# Broken: not an ar archive at all.
printf 'This is not a Debian package.\n' >not-ar.deb

# Broken: debian-binary and the data archive, but no control archive.
mkdir "$build/members"
(cd "$build/members" && ar x /work/hello_xz.deb && ar rcD /work/no-control.deb debian-binary data.tar.xz)

# Hostile: names that dpkg-deb only builds without its checks.
package "$build/bad-name" "$(printf '%s\n' "$control" | sed 's/^Package: .*/Package: Hello_World/')"
dpkg-deb --root-owner-group --nocheck --build "$build/bad-name" bad-name.deb >/dev/null
package "$build/path-name" "$(printf '%s\n' "$control" | sed 's|^Package: .*|Package: ../../etc/passwd|')"
dpkg-deb --root-owner-group --nocheck --build "$build/path-name" path-name.deb >/dev/null

# Hostile: a control archive that decompresses past deb.MaxControlSize (4 MiB).
package "$build/oversized" "$control"
head -c 5242880 /dev/zero >"$build/oversized/DEBIAN/padding"
touch -d "@$SOURCE_DATE_EPOCH" "$build/oversized/DEBIAN/padding"
dpkg-deb --root-owner-group -Zgzip --build "$build/oversized" oversized-control.deb >/dev/null

# Hostile: a control archive with more entries than deb.MaxControlEntries (1024).
package "$build/entries" "$control"
i=0
while [ "$i" -lt 1024 ]; do
	touch -d "@$SOURCE_DATE_EPOCH" "$build/entries/DEBIAN/f$i"
	i=$((i + 1))
done
dpkg-deb --root-owner-group -Zgzip --build "$build/entries" too-many-entries.deb >/dev/null

chown "$(stat -c %u:%g /work)" /work/*.deb /work/hello.control
