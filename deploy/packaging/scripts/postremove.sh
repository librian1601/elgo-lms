#!/bin/sh
#
# Runs after the files of the package were removed.
#   .deb: remove, purge, upgrade, ...   .rpm: 0 (removal) or 1 (upgrade)
set -e

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
fi

case "${1:-}" in
  remove | purge | 0)
    # Never deleted here, not even by purge: the data of the institution.
    if [ -d /var/lib/elgo-lms ]; then
      echo "elgo-lms: the configuration and the uploaded files stay in /var/lib/elgo-lms."
      echo "elgo-lms: delete that directory, the user elgo and the database yourself if you no longer need them."
    fi
    ;;
  *) ;;
esac
