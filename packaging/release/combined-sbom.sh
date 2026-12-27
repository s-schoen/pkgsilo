#!/bin/bash
# Writes one SBOM of everything that a release's binaries contain, for both architectures: the Go modules, and the npm
# packages of the embedded web UI. GoReleaser runs it in its dist directory, where the binaries are:
#
#   packaging/release/combined-sbom.sh 0.2.0 pkgsilo_0.2.0_all.spdx.json
set -euo pipefail

if [ $# -ne 2 ]; then
	echo "usage: $0 <version> <file>" >&2
	exit 1
fi
version=$1
document=$2
ui=$(realpath "$(dirname "$0")/../../ui")

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

cp "pkgsilo_${version}_linux_amd64" "pkgsilo_${version}_linux_arm64" "$dir"
# Syft could read the lockfile itself, but would list the development dependencies too. So it reads pnpm's SBOM.
pnpm --dir="$ui" sbom --sbom-format=spdx --sbom-type=application --lockfile-only --prod >"$dir/ui.spdx.json"

syft scan "dir:$dir" --override-default-catalogers go-module-binary-cataloger,sbom-cataloger \
	--source-name pkgsilo --source-version "$version" --output "spdx-json=$document"
