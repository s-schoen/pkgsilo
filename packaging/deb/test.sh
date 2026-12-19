#!/bin/bash
# Installs, runs, reinstalls, removes and purges the Debian package on this machine, and fails on the first thing that's
# wrong. CI runs it on every push.
#
# Run it as root on a machine to throw away, with a running systemd, curl and jq, since it leaves the user, the
# configuration and the stored files behind:
#
#   DATABASE_URL=postgres://… packaging/deb/test.sh <file.deb>
#
# DATABASE_URL is an empty PostgreSQL 18 database, which may still be starting.
set -euo pipefail

env_file=/etc/pkgsilo/pkgsilo.env
default_storage=/var/lib/pkgsilo
moved_storage=/srv/pkgsilo
url=http://localhost:8080

step() {
	printf '\n==> %s\n' "$*"
}

fail() {
	echo "FAILED: $*" >&2
	exit 1
}

# Prints the service's journal without the bootstrap key and the generated secrets.
print_journal() {
	local script='s/psk_[A-Za-z0-9_-]+/psk_REDACTED/g' secret
	if [ -e "$env_file" ]; then
		while IFS= read -r secret; do
			script+=";s/$secret/REDACTED/g" # Hex digits, so nothing to escape.
		done < <(sed -nE 's/^(API_KEY_PEPPER|SIGNING_KEY_SECRET)=([0-9a-f]+)$/\2/p' "$env_file")
	fi
	journalctl --sync || true
	journalctl --unit pkgsilo --no-pager | sed -E "$script"
}

on_exit() {
	local code=$?
	if [ "$code" -ne 0 ]; then
		printf '\n==> Failed. The journal of the service:\n' >&2
		print_journal >&2 || true
	fi
	exit "$code"
}

# set_env <name> <value> changes a variable of the env file.
set_env() {
	grep -q "^$1=" "$env_file" || fail "$env_file doesn't set $1"
	sed -i "s|^$1=.*|$1=${2//&/\\&}|" "$env_file"
}

install_deb() {
	apt-get install --yes "$@" "$deb"
}

# is-active and is-enabled exit with an error for every other state than active and enabled.
assert_active() {
	local state
	state=$(systemctl is-active pkgsilo || true)
	[ "$state" = "$1" ] || fail "the service is $state, not $1"
}

assert_enabled() {
	local state
	state=$(systemctl is-enabled pkgsilo || true)
	[ "$state" = "$1" ] || fail "the service is $state, not $1"
}

assert_env_file_unchanged() {
	[ "$(sha256sum <"$env_file")" = "$env_checksum" ] || fail "$env_file has changed"
}

wait_healthy() {
	local body
	for _ in $(seq 30); do
		if body=$(curl --silent --fail --max-time 5 "$url/api/v1/health") &&
			jq --exit-status '.status == "healthy"' <<<"$body" >/dev/null; then
			return
		fi
		sleep 1
	done
	fail "the service isn't healthy after 30 seconds"
}

# api <curl arguments> calls the API as admin.
api() {
	curl --silent --show-error --fail-with-body --header "X-API-Key: $api_key" "$@"
}

# assert_stores <repository> <directory> uploads the package into a new repository, and looks for it in the directory.
assert_stores() {
	local id
	id=$(api --json "{\"name\": \"$1\", \"format\": \"deb\"}" "$url/api/v1/repositories" | jq --raw-output .data.id)
	api --header 'Content-Type: application/octet-stream' --data-binary "@$deb" \
		"$url/api/v1/repositories/$id/packages" >/dev/null
	[ -n "$(find "$2" -type f -size "$(stat --format %s "$deb")c")" ] || fail "the uploaded package isn't in $2"
}

[ $# -eq 1 ] || fail "usage: DATABASE_URL=… $0 <file.deb>"
[ -n "${DATABASE_URL:-}" ] || fail "DATABASE_URL isn't set"
[ "$(id -u)" -eq 0 ] || fail "not run as root"
[ -d /run/systemd/system ] || fail "systemd isn't running"
# Never tests on a machine that uses pkgsilo.
for path in "$env_file" "$default_storage" "$moved_storage" /usr/bin/pkgsilo; do
	[ ! -e "$path" ] || fail "$path exists already"
done
deb=$(realpath "$1") # apt takes a path with a slash for a file.
export DEBIAN_FRONTEND=noninteractive
trap on_exit EXIT

step "Install"
install_deb
assert_enabled disabled
assert_active inactive
[ "$(stat --format '%a %U:%G' "$env_file")" = "600 root:root" ] || fail "other users can access $env_file"

step "Configure and start"
set_env DATABASE_URL "$DATABASE_URL"
env_checksum=$(sha256sum <"$env_file")
systemctl enable --now pkgsilo
wait_healthy
assert_enabled enabled
user=$(ps -o user= -p "$(systemctl show --property MainPID --value pkgsilo)")
[ "$user" = pkgsilo ] || fail "the service runs as $user"
page=$(curl --silent --show-error --fail --header 'Accept: text/html' "$url/")
[[ $page == *'<div id="root">'* ]] || fail "/ doesn't serve the web UI"

step "Store a package in $default_storage"
journalctl --sync
api_key=$(journalctl --unit pkgsilo --output cat | jq --raw-input --raw-output 'fromjson? | .api_key? // empty')
[ -n "$api_key" ] || fail "the journal has no bootstrap key"
assert_stores first "$default_storage"

step "Run pkgsilo migrate status"
# The command for the operator guide: keep the two the same.
status=$(systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
	--property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo migrate status)
echo "$status"
[[ $status == VERSION* ]] || fail "migrate status printed no table"
[[ $status != *pending* ]] || fail "migrations are pending"

step "Reinstall with the service running"
pid=$(systemctl show --property MainPID --value pkgsilo)
install_deb --reinstall
assert_active active
[ "$(systemctl show --property MainPID --value pkgsilo)" != "$pid" ] || fail "the service wasn't restarted"
wait_healthy
assert_enabled enabled
assert_env_file_unchanged

step "Reinstall with the service stopped"
systemctl stop pkgsilo
install_deb --reinstall
assert_active inactive
assert_env_file_unchanged

step "Store a package in $moved_storage"
install --directory --owner pkgsilo --group pkgsilo --mode 0750 "$moved_storage"
set_env STORAGE_DIR "$moved_storage"
env_checksum=$(sha256sum <"$env_file")
systemctl start pkgsilo
wait_healthy
assert_stores second "$moved_storage"

step "Remove"
apt-get remove --yes pkgsilo
assert_active inactive
! pgrep --exact pkgsilo || fail "pkgsilo still runs"
[ ! -e /usr/bin/pkgsilo ] || fail "/usr/bin/pkgsilo is still there"
assert_env_file_unchanged

step "Purge"
output=$(apt-get purge --yes pkgsilo)
echo "$output"
for path in "$env_file" "$default_storage"; do
	[ -e "$path" ] || fail "purge deleted $path"
	[[ $output == *"kept $path"* ]] || fail "purge doesn't say that it kept $path"
done
assert_env_file_unchanged

step "Passed"
