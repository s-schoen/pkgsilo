#!/bin/sh
# Builds the .rpm fixtures in this directory with the real rpmbuild, so that the parser's tests prove it against the
# tool that builds RPM's packages. Run it from anywhere: it starts itself again in a Fedora container.
#
# The valid fixtures are hello (x86_64, with an epoch), greeting (noarch), hello-signed (hello signed with a
# throwaway key) and toolbox (x86_64, with directories, a ghost, a symlink, every kind of dependency, scriptlets and
# more changelog entries than createrepo_c keeps); hello.query, greeting.query and toolbox.query hold what
# `rpm --query` prints for them. The broken and hostile
# fixtures are named after what's wrong with them; those that rpmbuild refuses to build are patched copies of hello.
#
# Rebuilding changes the signed fixture's bytes, since its key and signature are new each time; the others stay the
# same.
set -eu

image=fedora:43

if [ "${IN_CONTAINER:-}" != 1 ]; then
	dir=$(cd "$(dirname "$0")" && pwd)
	exec docker run --rm -e IN_CONTAINER=1 -v "$dir:/work:Z" -w /work "$image" sh /work/build.sh
fi

dnf install -q -y rpm-build rpm-sign gnupg2 python3 >/dev/null

# Fixed times and host, so that rebuilding changes no bytes.
export SOURCE_DATE_EPOCH=1767225600
cat >"$HOME/.rpmmacros" <<'EOF'
%_topdir /tmp/rpmbuild
%_buildhost fixtures.pkgsilo
%use_source_date_epoch_as_buildtime 1
%clamp_mtime_to_source_date_epoch 1
%_binary_payload w9.gzdio
EOF
mkdir -p /tmp/rpmbuild/SPECS

# spec <name> <extra preamble>: writes a spec of a package that installs one text file.
spec() {
	cat >"/tmp/rpmbuild/SPECS/$1.spec" <<EOF
Name: $1
Version: 2.10
Release: 3
$2
Summary: greets the world
License: MIT
URL: https://example.org/$1
Packager: Jane Doe <jane@example.org>

%description
The $1 program prints a friendly greeting.

It is a test fixture.

%install
mkdir -p %{buildroot}/usr/share/doc/$1
echo 'Hello, world.' >%{buildroot}/usr/share/doc/$1/README

%files
/usr/share/doc/$1/README
EOF
}

query='NAME=%{NAME}\nEPOCH=%{EPOCH}\nVERSION=%{VERSION}\nRELEASE=%{RELEASE}\nARCH=%{ARCH}\nSUMMARY=%{SUMMARY}\nPACKAGER=%{PACKAGER}\nURL=%{URL}\nSOURCERPM=%{SOURCERPM}\nDESCRIPTION=%{DESCRIPTION}\n'

spec hello 'Epoch: 1'
rpmbuild -bb --quiet --target x86_64 /tmp/rpmbuild/SPECS/hello.spec
cp /tmp/rpmbuild/RPMS/x86_64/hello-2.10-3.x86_64.rpm hello.rpm
rpm --query --package --queryformat "$query" hello.rpm >hello.query

spec greeting 'BuildArch: noarch'
rpmbuild -bb --quiet /tmp/rpmbuild/SPECS/greeting.spec
cp /tmp/rpmbuild/RPMS/noarch/greeting-2.10-3.noarch.rpm greeting.rpm
rpm --query --package --queryformat "$query" greeting.rpm >greeting.query

# toolbox: the metadata that the repository indexes list beyond the common fields.
cat >/tmp/rpmbuild/SPECS/toolbox.spec <<'EOF'
Name: toolbox
Version: 3.1
Release: 2
Epoch: 2
Summary: tools & <things>
License: MIT AND Apache-2.0
Group: Applications/System
Vendor: Exämple Corp
URL: https://example.org/toolbox
Packager: Jane Doe <jane@example.org>
BuildArch: x86_64
Provides: toolkit = 3.1-2
Provides: toolbox-cli
Requires: hello >= 1:2.10
Requires: greeting < 3
Requires: /usr/bin/toolbox
Requires: /usr/share/toolbox/data
Requires(pre): shadow-utils
Requires(post): coreutils
Requires(preun): grep
Conflicts: oldtools <= 1.0-5
Obsoletes: toolkit < 3
Recommends: hello-doc
Suggests: fancy-themes >= 2
Supplements: (hello and greeting)
Enhances: greeting

%description
Toolbox holds tools & <more> tools.

%install
mkdir -p %{buildroot}/usr/bin %{buildroot}/etc/toolbox %{buildroot}/usr/share/toolbox %{buildroot}/usr/lib/toolbox \
	%{buildroot}/opt/toolbox/sbin %{buildroot}/var/log
printf '#!/bin/sh\necho tool\n' >%{buildroot}/usr/bin/toolbox
printf '#!/bin/sh\necho help\n' >%{buildroot}/opt/toolbox/sbin/helper
echo 'a=1' >%{buildroot}/etc/toolbox/toolbox.conf
echo 'data' >%{buildroot}/usr/share/toolbox/data
touch %{buildroot}/var/log/toolbox.log
ln -s ../../bin/toolbox %{buildroot}/usr/lib/toolbox/run

%pre
true

%post
true

%files
%dir /etc/toolbox
%config(noreplace) /etc/toolbox/toolbox.conf
/usr/bin/toolbox
/opt/toolbox
%dir /usr/share/toolbox
/usr/share/toolbox/data
/usr/lib/toolbox
%ghost /var/log/toolbox.log

%changelog
EOF
# 12 entries, newest first, the three newest on the same day.
for i in 12 11 10 9 8 7 6 5 4 3 2 1; do
	day=$((i > 10 ? 10 : i))
	printf '* %s Jane Doe <jane@example.org> - 2:3.1-%s\n- Change %s: fixed the <angle> & ampersand handling.\n- Second line.\n\n' \
		"$(date -u -d "2025-12-$(printf %02d "$day")" '+%a %b %d %Y')" "$i" "$i" >>/tmp/rpmbuild/SPECS/toolbox.spec
done
rpmbuild -bb --quiet --target x86_64 /tmp/rpmbuild/SPECS/toolbox.spec
cp /tmp/rpmbuild/RPMS/x86_64/toolbox-3.1-2.x86_64.rpm toolbox.rpm
# Each line of the query is KIND=fields separated by "|"; changelog texts span lines.
rpm --query --package --queryformat 'EPOCH=%{EPOCH}\nVERSION=%{VERSION}\nRELEASE=%{RELEASE}\nBUILDTIME=%{BUILDTIME}\nLICENSE=%{LICENSE}\nVENDOR=%{VENDOR}\nGROUP=%{GROUP}\nBUILDHOST=%{BUILDHOST}\nSOURCERPM=%{SOURCERPM}\nSIZE=%{LONGSIZE}\nARCHIVESIZE=%{LONGARCHIVESIZE}\n[PROVIDE=%{PROVIDENAME}|%{PROVIDEFLAGS}|%{PROVIDEVERSION}\n][REQUIRE=%{REQUIRENAME}|%{REQUIREFLAGS}|%{REQUIREVERSION}\n][CONFLICT=%{CONFLICTNAME}|%{CONFLICTFLAGS}|%{CONFLICTVERSION}\n][OBSOLETE=%{OBSOLETENAME}|%{OBSOLETEFLAGS}|%{OBSOLETEVERSION}\n][RECOMMEND=%{RECOMMENDNAME}|%{RECOMMENDFLAGS}|%{RECOMMENDVERSION}\n][SUGGEST=%{SUGGESTNAME}|%{SUGGESTFLAGS}|%{SUGGESTVERSION}\n][SUPPLEMENT=%{SUPPLEMENTNAME}|%{SUPPLEMENTFLAGS}|%{SUPPLEMENTVERSION}\n][ENHANCE=%{ENHANCENAME}|%{ENHANCEFLAGS}|%{ENHANCEVERSION}\n][FILE=%{FILENAMES}|%{FILEMODES}|%{FILEFLAGS}\n][CHANGELOG=%{CHANGELOGTIME}|%{CHANGELOGNAME}|%{CHANGELOGTEXT}\n]' \
	toolbox.rpm >toolbox.query

# Signed with a throwaway key.
gpg --batch --quiet --passphrase '' --quick-gen-key 'pkgsilo fixtures <fixtures@example.org>' rsa2048 sign never
cp hello.rpm hello-signed.rpm
rpmsign --quiet --define '_gpg_name pkgsilo fixtures' --addsign hello-signed.rpm

# Broken: not an rpm at all.
printf 'This is not an RPM package.\n' >not-rpm.rpm

# Broken: a source rpm.
rpmbuild -bs --quiet /tmp/rpmbuild/SPECS/hello.spec
cp /tmp/rpmbuild/SRPMS/hello-2.10-3.src.rpm source.rpm

# The rest are copies of hello patched where rpmbuild won't go.
python3 - <<'EOF'
import struct

data = open("hello.rpm", "rb").read()

# The lead, then the signature header padded to 8 bytes, then the header.
sig_count, sig_size = struct.unpack(">II", data[96 + 8:96 + 16])
header = 96 + 16 + 16 * sig_count + sig_size
header += -header % 8
count, size = struct.unpack(">II", data[header + 8:header + 16])
store = header + 16 + 16 * count

def write(name, content):
    open(name, "wb").write(content)

# Broken: the file ends in the middle of the header's data.
write("truncated-header.rpm", data[:store + size // 2])

# Hostile: a NAME of the same length that's a path.
for i in range(count):
    tag, _, offset, _ = struct.unpack(">iIiI", data[header + 16 + 16 * i:header + 32 + 16 * i])
    if tag == 1000:
        name = store + offset
patched = bytearray(data)
patched[name:name + 5] = b"../hi"
write("path-name.rpm", patched)

# Hostile: a header that declares more data than rpm.MaxHeaderSize (16 MiB).
patched = bytearray(data)
patched[header + 12:header + 16] = struct.pack(">I", 16 << 20 | 1)
write("oversized-header.rpm", patched)

# Hostile: a header that declares more entries than rpm.MaxHeaderEntries (4096).
patched = bytearray(data)
patched[header + 8:header + 12] = struct.pack(">I", 4097)
write("too-many-entries.rpm", patched)
EOF

chown "$(stat -c %u:%g /work)" /work/*.rpm /work/*.query
