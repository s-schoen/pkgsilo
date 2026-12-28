#!/bin/bash
# Installs, runs, reinstalls, removes and purges the Debian package on this machine, and fails on the first thing that's
# wrong. CI runs it on every pull request and on master.
#
# Run it as root on a machine to throw away, with a running systemd, curl, jq and openssl, since it leaves the
# user, the configuration and the stored files behind:
#
#   DATABASE_URL=postgres://… packaging/deb/test.sh <file.deb>
#
# DATABASE_URL is an empty PostgreSQL 18 database, which may still be starting.
set -euo pipefail

env_file=/etc/pkgsilo/pkgsilo.env
default_storage=/var/lib/pkgsilo
moved_storage=/srv/pkgsilo
tls_cert=/etc/pkgsilo/tls.crt
tls_key=/etc/pkgsilo/tls.key
url=http://localhost:8080

step() {
	printf '\n==> %s\n' "$*"
}

fail() {
	echo "FAILED: $*" >&2
	exit 1
}

# Prints the service's journal without API keys and the generated secrets.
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

# set_env <name> <value> changes a variable of the env file, or sets one that's commented out there.
set_env() {
	grep -Eq "^(# )?$1=" "$env_file" || fail "$env_file doesn't have $1"
	sed -Ei "s|^(# )?$1=.*|$1=${2//&/\\&}|" "$env_file"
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

service_pid() {
	systemctl show --property MainPID --value pkgsilo
}

assert_runs_as_pkgsilo() {
	local user
	user=$(ps -o user= -p "$(service_pid)")
	[ "$user" = pkgsilo ] || fail "the service runs as $user"
}

# Checks every capability set of the process, the bounding set included, which limits what it could get.
assert_only_binds_ports() {
	local sets
	sets=$(grep '^Cap' "/proc/$(service_pid)/status")
	# Bit 10 is CAP_NET_BIND_SERVICE.
	[ "$(awk '{ print $2 }' <<<"$sets" | sort --unique)" = 0000000000000400 ] ||
		fail "the service has other capabilities than CAP_NET_BIND_SERVICE: $sets"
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
assert_runs_as_pkgsilo
page=$(curl --silent --show-error --fail --header 'Accept: text/html' "$url/")
[[ $page == *'<div id="root">'* ]] || fail "/ doesn't serve the web UI"

step "Create an administrator"
password=$(openssl rand -hex 16)
# The command for the operator guide, which leaves out --password-stdin: keep the two the same.
output=$(systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
	--property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity create admin --admin \
	--password-stdin <<<"$password")
echo "$output"
[ "$output" = 'Created the identity admin in the group "administrators".' ] || fail "identity create printed something else"

step "Log in and create an API key"
cookies=$(mktemp)
curl --silent --show-error --fail-with-body --cookie-jar "$cookies" --output /dev/null \
	--json "{\"username\": \"admin\", \"password\": \"$password\"}" "$url/api/v1/sessions"
api_key=$(curl --silent --show-error --fail-with-body --cookie "$cookies" --json '{"name": "test"}' \
	"$url/api/v1/identities/me/api-keys" | jq --raw-output '.data.key // empty')
rm "$cookies"
[ -n "$api_key" ] || fail "the response has no API key"

step "Store a package in $default_storage"
assert_stores first "$default_storage"

step "Run pkgsilo migrate status"
# The command for the operator guide: keep the two the same.
status=$(systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
	--property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo migrate status)
echo "$status"
[[ $status == VERSION* ]] || fail "migrate status printed no table"
[[ $status != *pending* ]] || fail "migrations are pending"

step "Serve HTTPS on port 443"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost -addext subjectAltName=DNS:localhost \
	-keyout "$tls_key" -out "$tls_cert"
chown root:pkgsilo "$tls_key"
chmod 0640 "$tls_key"
# Only on 127.0.0.1: some of GitHub's runners have a proxy on 127.0.0.2:443, which blocks :443
# (https://github.com/actions/runner-images/issues/15496).
set_env HTTP_ADDR 127.0.0.1:443
set_env TLS_CERT_FILE "$tls_cert"
set_env TLS_KEY_FILE "$tls_key"
env_checksum=$(sha256sum <"$env_file")
systemctl restart pkgsilo
# For this step and those after it. curl trusts the certificates in CURL_CA_BUNDLE.
url=https://localhost
export CURL_CA_BUNDLE=$tls_cert
wait_healthy
assert_runs_as_pkgsilo
assert_only_binds_ports

step "Reinstall with the service running"
pid=$(service_pid)
install_deb --reinstall
assert_active active
[ "$(service_pid)" != "$pid" ] || fail "the service wasn't restarted"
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
