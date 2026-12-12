#!/bin/sh
# Builds the packages that the package clients of clients_test.go install, with the real dpkg-deb and rpmbuild, so that
# the clients accept them. Run it from anywhere: it starts itself again in a Debian and a Rocky Linux container.
#
# Each format has hello in two versions, 1.0-1 and 1.1-1, for the swap between two index versions. They are
# architecture-independent and depend on nothing, so that every client installs them on any host without another
# repository. Each installs /usr/share/hello/version, which holds its version. The rpms have a gzip payload, which
# EL7's rpm reads too.
set -eu

dir=$(cd "$(dirname "$0")" && pwd)

case "${IN_CONTAINER:-}" in
deb)
	export SOURCE_DATE_EPOCH=1767225600
	for version in 1.0-1 1.1-1; do
		root=$(mktemp -d)
		mkdir -p "$root/DEBIAN" "$root/usr/share/hello"
		cat >"$root/DEBIAN/control" <<CONTROL
Package: hello
Version: $version
Architecture: all
Maintainer: Jane Doe <jane@example.org>
Section: misc
Priority: optional
Description: greets the world
 A test fixture of pkgsilo's package client tests.
CONTROL
		echo "$version" >"$root/usr/share/hello/version"
		touch -d "@$SOURCE_DATE_EPOCH" "$root/DEBIAN/control" "$root/usr/share/hello/version"
		dpkg-deb --root-owner-group -Zxz --build "$root" "/work/hello_${version}_all.deb" >/dev/null
	done
	chown "$(stat -c %u:%g /work)" /work/*.deb
	exit
	;;
rpm)
	dnf install -q -y rpm-build >/dev/null
	export SOURCE_DATE_EPOCH=1767225600
	cat >"$HOME/.rpmmacros" <<'MACROS'
%_topdir /tmp/rpmbuild
%_buildhost fixtures.pkgsilo
%use_source_date_epoch_as_buildtime 1
%clamp_mtime_to_source_date_epoch 1
%_binary_payload w9.gzdio
MACROS
	mkdir -p /tmp/rpmbuild/SPECS
	for version in 1.0 1.1; do
		cat >/tmp/rpmbuild/SPECS/hello.spec <<SPEC
Name: hello
Version: $version
Release: 1
Summary: greets the world
License: MIT
BuildArch: noarch

%description
A test fixture of pkgsilo's package client tests.

%install
mkdir -p %{buildroot}/usr/share/hello
echo '$version-1' >%{buildroot}/usr/share/hello/version

%files
/usr/share/hello/version
SPEC
		rpmbuild -bb --quiet /tmp/rpmbuild/SPECS/hello.spec
		cp "/tmp/rpmbuild/RPMS/noarch/hello-$version-1.noarch.rpm" /work/
	done
	chown "$(stat -c %u:%g /work)" /work/*.rpm
	exit
	;;
esac

docker run --rm -e IN_CONTAINER=deb -v "$dir:/work:Z" -w /work debian:trixie-slim sh /work/build.sh
docker run --rm -e IN_CONTAINER=rpm -v "$dir:/work:Z" -w /work rockylinux/rockylinux:9 sh /work/build.sh
