#!/bin/sh
# Runs before the files are removed. On an upgrade, it leaves the service running, and postinst restarts it.
set -e

if [ "$1" = remove ]; then
	if [ -d /run/systemd/system ]; then
		deb-systemd-invoke stop pkgsilo.service || true
	fi
	# Only removes links, so it works without a running systemd too.
	systemctl disable pkgsilo.service || true
fi
