#!/bin/sh
# Runs after the files are unpacked, on an install, an upgrade and a reinstall.
set -e

env_dir=/etc/pkgsilo
env_file=$env_dir/pkgsilo.env
template=/usr/share/pkgsilo/pkgsilo.env

# Prints 32 random bytes in hex.
new_secret() {
	od -An -v -N32 -tx1 /dev/urandom | tr -d ' \n'
}

# Creates the configuration from the template, with generated secrets. It appears under its name only once it's
# complete. The secrets pass only through shell builtins, since other users can read the arguments of a process.
create_env_file() {
	mkdir -p "$env_dir"
	tmp=$(mktemp "$env_dir/.pkgsilo.env.XXXXXX") # Only root can read it.
	trap 'rm -f "$tmp"' EXIT

	while IFS= read -r line; do
		case $line in
		API_KEY_PEPPER= | SIGNING_KEY_SECRET=)
			secret=$(new_secret)
			if [ "${#secret}" -ne 64 ]; then
				echo "pkgsilo: can't generate a secret for $env_file" >&2
				exit 1
			fi
			line=$line$secret
			;;
		esac
		printf '%s\n' "$line"
	done <"$template" >"$tmp"

	mv "$tmp" "$env_file"
	trap - EXIT
}

if [ "$1" = configure ]; then
	systemd-sysusers pkgsilo.conf

	# Whether the file exists decides, not the old version in $2, which dpkg also passes for a package that was removed.
	# -L: a symlink that dangles is the admin's too.
	if [ ! -e "$env_file" ] && [ ! -L "$env_file" ]; then
		create_env_file
		cat <<EOF

pkgsilo is installed, but not started yet:
  1. Set DATABASE_URL in $env_file, to a PostgreSQL 18 database.
     The file also holds generated secrets: back it up.
  2. Run: systemctl enable --now pkgsilo
  3. Create an administrator, who logs in with the password that this asks for:
     sudo systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \\
       --property=EnvironmentFile=$env_file /usr/bin/pkgsilo identity create admin --admin

EOF
	fi

	if [ -d /run/systemd/system ]; then
		systemctl daemon-reload || true
		# Restarts only a running service. Its failure is in the journal and doesn't make the package half-installed.
		deb-systemd-invoke try-restart pkgsilo.service || true
	fi
fi
