#!/bin/sh
# Builds the key fixtures in this directory with the real gpg, and sq for the v6 key that GnuPG can't make, so that
# the import's checks are proven against keys as the tools that people use make them. Run it from anywhere: it starts
# itself again in a Debian container.
#
# Every key is made at the same faked time, 2024-01-01, so that the expired key's expiry lies in the past and the
# others' in the future. Key material is random: rebuilding changes every file. Each file is named after what the key
# shows; the passphrase of passphrase.asc is in passphrase.txt.
set -eu

image=debian:trixie-slim

if [ "${IN_CONTAINER:-}" != 1 ]; then
	dir=$(cd "$(dirname "$0")" && pwd)
	exec docker run --rm -e IN_CONTAINER=1 -v "$dir:/work:Z" -w /work "$image" sh /work/build.sh
fi

export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -qq -y --no-install-recommends gnupg sq >/dev/null

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
time=20240101T000000

gpg() {
	command gpg --batch --quiet --faked-system-time "$time!" --pinentry-mode loopback "$@"
}

# key <uid> <algo> <usage> <expire> [<passphrase>]: makes a key without a passphrase, or with the given one.
key() {
	gpg --passphrase "${5:-}" --quick-gen-key "$1" "$2" "$3" "$4"
}

# export <uid> <file>: exports the secret key of uid, armored, to file.
export_secret() {
	gpg --passphrase "${3:-}" --armor --export-secret-keys "$1" >"$2"
}

# The accepted algorithms: RSA-2048, Ed25519, and RSA-4096 with a certify-only primary key, a signing subkey that
# expires before it, an encryption subkey and a second user ID.
key 'RSA 2048 <rsa2048@example.org>' rsa2048 sign never
export_secret rsa2048@example.org rsa2048.asc

key 'Ed25519 <ed25519@example.org>' ed25519 sign never
export_secret ed25519@example.org ed25519.asc

key 'RSA 4096 <rsa4096@example.org>' rsa4096 cert 2y
fpr=$(gpg --with-colons --list-keys rsa4096@example.org | awk -F: '$1 == "fpr" { print $10; exit }')
gpg --passphrase '' --quick-add-key "$fpr" rsa4096 sign 1y
gpg --passphrase '' --quick-add-key "$fpr" rsa4096 encr 1y
gpg --passphrase '' --quick-add-uid "$fpr" 'RSA 4096 Second <second@example.org>'
export_secret rsa4096@example.org rsa4096-subkey.asc

# The same key with only its subkeys' secrets: the primary key is a GnuPG stub.
gpg --passphrase '' --armor --export-secret-subkeys rsa4096@example.org >subkeys-only.asc

# The refused algorithms. GnuPG makes Ed448 keys as v5 keys.
key 'DSA <dsa@example.org>' dsa2048 sign never
export_secret dsa@example.org dsa.asc

key 'NIST P-256 <p256@example.org>' nistp256 sign never
export_secret p256@example.org p256.asc

gpg --compliance gnupg --passphrase '' --quick-gen-key 'Ed448 <ed448@example.org>' ed448 sign never
export_secret ed448@example.org ed448.asc

# v6, which GnuPG doesn't make.
sq --batch --time 2024-01-01T00:00:00Z key generate --own-key --without-password --profile rfc9580 \
	--can-sign --cannot-encrypt --cannot-authenticate --expiration never --userid 'V6 <v6@example.org>' \
	--output v6.asc --rev-cert "$GNUPGHOME/v6.rev" --overwrite >/dev/null

# Revoked, with the revocation certificate that GnuPG made with the key.
key 'Revoked <revoked@example.org>' rsa2048 sign never
fpr=$(gpg --with-colons --list-keys revoked@example.org | awk -F: '$1 == "fpr" { print $10; exit }')
sed 's/^:-----BEGIN/-----BEGIN/' "$GNUPGHOME/openpgp-revocs.d/$fpr.rev" | gpg --import
export_secret revoked@example.org revoked.asc

# Expired on 2025-01-01, a year after it was made.
key 'Expired <expired@example.org>' rsa2048 sign 1y
export_secret expired@example.org expired.asc

# Protected with the passphrase in passphrase.txt.
passphrase='correct horse battery staple'
printf '%s' "$passphrase" >passphrase.txt
key 'Passphrase <passphrase@example.org>' rsa2048 sign never "$passphrase"
export_secret passphrase@example.org passphrase.asc "$passphrase"

# No secret material at all.
gpg --armor --export rsa2048@example.org >public-only.asc

# Two keys in one armored block.
gpg --passphrase '' --armor --export-secret-keys rsa2048@example.org ed25519@example.org >two-keys.asc

chown "$(stat -c %u:%g /work)" /work/*.asc /work/passphrase.txt
