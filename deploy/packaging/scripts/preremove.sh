#!/bin/sh
#
# Runs before the files of the package are removed.
#   .deb: remove, upgrade, ...   .rpm: 0 (removal) or 1 (upgrade)
set -e

case "${1:-}" in
  remove | 0)
    if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
      # The service may be disabled, stopped or masked already.
      systemctl disable --now elgo-lms.service || true
    fi
    ;;
  # An upgrade keeps the service running; postinstall.sh restarts it.
  *) ;;
esac
