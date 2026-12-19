#!/bin/sh
# Runs after the files are removed, and again on a purge.
set -e

case $1 in
remove)
	if [ -d /run/systemd/system ]; then
		systemctl daemon-reload || true
	fi
	;;
purge)
	# Kept, since the database may live on, and its private signing keys are lost without SIGNING_KEY_SECRET.
	for path in /etc/pkgsilo/pkgsilo.env /var/lib/pkgsilo; do
		if [ -e "$path" ]; then
			echo "pkgsilo: kept $path, delete it yourself once you don't need it or its database anymore"
		fi
	done
	;;
esac
