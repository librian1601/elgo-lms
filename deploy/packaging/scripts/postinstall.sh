#!/bin/sh
#
# Runs after the files of the package are in place.
#   .deb: configure [previous version]   .rpm: 1 (new) or 2 (upgrade)
set -e

data=/var/lib/elgo-lms
upgrade=false
case "${1:-}" in
  configure) if [ -n "${2:-}" ]; then upgrade=true; fi ;;
  abort-*) exit 0 ;;
  '' | 0 | 1) ;;
  *) upgrade=true ;;
esac

# Not in containers and other places where systemd does not run.
systemd=false
if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemd=true
  systemctl daemon-reload
fi

if [ -e /etc/systemd/system/elgo-lms.service ]; then
  cat <<'NOTE'
elgo-lms: /etc/systemd/system/elgo-lms.service exists and wins over the unit of
this package. If install.sh wrote it, remove it and /usr/local/bin/elgo-lms, then
run: systemctl daemon-reload && systemctl restart elgo-lms
NOTE
fi

if $upgrade; then
  # The migrations first, with the new program. If they fail, the running server
  # is left alone: it still has the old program in memory.
  if [ -e "$data/elgo.yaml" ]; then
    echo "elgo-lms: applying the database migrations"
    # shellcheck disable=SC2016 # expanded by the inner shell
    if ! runuser -u elgo -- sh -c \
      'cd "$1" && exec env ELGO_CONFIG_PATH="$1/elgo.yaml" /usr/bin/elgo-lms migrate up' sh "$data"; then
      cat >&2 <<'NOTE'
elgo-lms: the migrations failed, so the service was not restarted. Correct the
problem, for example a database that is not running, and then run:
  cd /var/lib/elgo-lms
  sudo -u elgo env ELGO_CONFIG_PATH=/var/lib/elgo-lms/elgo.yaml elgo-lms migrate up
  sudo systemctl restart elgo-lms
On Debian and Ubuntu, "sudo dpkg --configure elgo-lms" does the same.
NOTE
      exit 1
    fi
  elif $systemd && systemctl is-active --quiet elgo-lms; then
    echo "elgo-lms: there is no $data/elgo.yaml. If the settings come from the environment, run \"elgo-lms migrate up\" with them."
  fi
  if $systemd && systemctl is-active --quiet elgo-lms; then
    systemctl restart elgo-lms
    echo "elgo-lms: the service was restarted with the new version"
  fi
  exit 0
fi

cat <<'NOTE'

elgo-lms is installed. It needs PostgreSQL 16+ and Redis 7+, on this server or on
another one, and an empty database.

  1. Start the service:       sudo systemctl enable --now elgo-lms
  2. Read the setup token:    sudo journalctl -u elgo-lms -n 50 --no-pager
  3. Open the web installer:  http://<host>:8080/install

Browsers only keep users signed in over HTTPS, so set up a reverse proxy before
you go on from another computer:
https://github.com/librian1601/elgo-lms/blob/main/docs/DEPLOYMENT.md

NOTE
