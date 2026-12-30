#!/bin/sh
#
# Runs before the files of the package are unpacked, on a first installation and
# on an upgrade, from .deb and from .rpm.
set -e

if ! getent group elgo >/dev/null 2>&1; then
  groupadd --system elgo
fi
if ! getent passwd elgo >/dev/null 2>&1; then
  shell=/usr/sbin/nologin
  [ -x "$shell" ] || shell=/sbin/nologin
  useradd --system --gid elgo --home-dir /var/lib/elgo-lms --no-create-home --shell "$shell" elgo
fi

# Configuration, uploads and backups: closed to other users of the server.
install -d -o elgo -g elgo -m 0750 /var/lib/elgo-lms
install -d -o root -g elgo -m 0750 /etc/elgo-lms
