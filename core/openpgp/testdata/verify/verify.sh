#!/bin/sh
# Verifies the signatures in each directory of /work/keys, as apt runs gpgv and sqv, against the directory's own key
# and against /work/other's, and shows each key with gpg. Each directory holds the key, armored as key.asc and
# binary as key.gpg, Release, its clearsigned InRelease and its detached Release.gpg.
#
# It prints a line `result <dir> <check> <own|other> <exit code>` per check, followed by the check's output prefixed
# with `log `, and gpg's colon listing of each key prefixed with `show <dir> `. It ends with `done`.
set -u

# check <dir> <check> <trust> <command>...: runs the command and prints its result.
check() {
	dir=$1 name=$2 trust=$3
	shift 3
	# sqv writes the verified text of InRelease to /tmp/verified, and refuses to overwrite a file.
	rm -f /tmp/verified
	"$@" >/tmp/output 2>&1
	echo "result $dir $name $trust $?"
	sed 's/^/log /' /tmp/output
}

for path in /work/keys/*; do
	dir=$(basename "$path")
	for trust in own other; do
		keys=$path
		[ "$trust" = other ] && keys=/work/other
		check "$dir" gpgv-clearsigned "$trust" gpgv --keyring "$keys/key.gpg" "$path/InRelease"
		check "$dir" gpgv-detached "$trust" gpgv --keyring "$keys/key.gpg" "$path/Release.gpg" "$path/Release"
		check "$dir" sqv-clearsigned "$trust" sqv --keyring "$keys/key.asc" --cleartext --output /tmp/verified \
			"$path/InRelease"
		check "$dir" sqv-detached "$trust" sqv --keyring "$keys/key.asc" --signature-file "$path/Release.gpg" \
			"$path/Release"
	done
	gpg --batch --with-colons --show-keys "$path/key.asc" 2>/dev/null | sed "s/^/show $dir /"
done
echo done
