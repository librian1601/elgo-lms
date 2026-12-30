#!/usr/bin/env bash
#
# Builds the .deb and the .rpm of one architecture from a compiled program.
#
#   deploy/packaging/build-packages.sh <version> <amd64|arm64> <program> <output directory>
#
# Needs nfpm; NFPM names another command, for example
#   NFPM="go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2"
# The release workflow runs this script, and it works the same on Linux and macOS.

set -euo pipefail

die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

[ $# -eq 4 ] || die "usage: build-packages.sh <version> <amd64|arm64> <program> <output directory>"
version="$1"
arch="$2"
program="$3"
output="$4"

[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "the version must be a tag such as v2.0.0, not $version"
case "$arch" in amd64 | arm64) ;; *) die "the architecture must be amd64 or arm64, not $arch" ;; esac
[ -f "$program" ] || die "$program does not exist"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
program="$(cd "$(dirname "$program")" && pwd)/$(basename "$program")"
mkdir -p "$output"
output="$(cd "$output" && pwd)"

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
install -m 0755 "$program" "$stage/elgo-lms"

# The unit of deploy/systemd with the paths of a package: the program is in
# /usr/bin, and /etc/elgo-lms/env may hold settings.
sed -e '/^#$/,/^$/{/^$/!d;}' \
  -e 's|^ExecStart=/usr/local/bin/elgo-lms$|ExecStart=/usr/bin/elgo-lms|' \
  -e 's|^# EnvironmentFile=-/etc/elgo-lms/env$|EnvironmentFile=-/etc/elgo-lms/env|' \
  -e 's|^# Optional: uncomment to override|# Optional: create this file to override|' \
  "$root/deploy/systemd/elgo-lms.service" >"$stage/elgo-lms.service"
for line in 'ExecStart=/usr/bin/elgo-lms' 'EnvironmentFile=-/etc/elgo-lms/env' '[Unit]' 'ProtectSystem=strict'; do
  grep -qxF -- "$line" "$stage/elgo-lms.service" ||
    die "deploy/systemd/elgo-lms.service has changed: the unit of the package lacks $line"
done

cd "$root"
export VERSION="$version" ARCH="$arch" STAGE="$stage"
for packager in deb rpm; do
  # shellcheck disable=SC2086 # NFPM may be a command with arguments
  ${NFPM:-nfpm} package --config deploy/packaging/nfpm.yaml --packager "$packager" \
    --target "$output/elgo-lms_${version}_linux_${arch}.$packager"
done
