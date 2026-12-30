#!/usr/bin/env bash
#
# Installs or upgrades elgo-lms on Linux (systemd) or macOS from a release.
#
#   curl -fsSL https://github.com/librian1601/elgo-lms/releases/latest/download/install.sh | sudo bash -s -- --yes
#
# Nothing is compiled: the script downloads the binary of the release, compares
# it with SHA256SUMS.txt and stops before it changes anything if they differ.
# See --help, and docs/DEPLOYMENT.md for the steps done by hand.
#
# It runs with the bash 3.2 of macOS. Everything is in functions, and the last
# line starts them, so a download that breaks off does nothing.

set -euo pipefail

REPO="librian1601/elgo-lms"
VERSION="latest"
BIN_DIR="/usr/local/bin"
DATA_DIR=""
PORT="8080"
DOMAIN=""
MANAGE_DB=true
MANAGE_REDIS=true
WITH_CADDY=false
FROM_SOURCE=false
ASSUME_YES=false
DRY_RUN=false

SERVICE="elgo-lms"
SERVICE_USER="elgo"
DB_NAME="elgo_lms"
DB_USER="elgo"
UNIT_DIR="/etc/systemd/system"
MIN_POSTGRES=16
MIN_REDIS=7
PGDG_POSTGRES=17

OS=""
ARCH=""
PACKAGES=""      # apt, dnf or brew
WORK_DIR=""      # temporary directory of the download
NEW_BINARY=""    # verified, not installed yet
TEMPLATES=""     # deploy/ of the release or of the checkout
DB_PASSWORD=""   # set once this run created the role
DB_NOTE=""
UPGRADE=false
FINISHED=false

usage() {
  cat <<'EOF'
Install or upgrade elgo-lms.

Usage: install.sh [options]

  --yes                 do not ask; accept the defaults
  --dry-run             print what would be done; no download, no change
  --version <tag>       release to install, such as v2.0.0 (default: latest)
  --repo <owner/repo>   GitHub repository of the releases
  --bin-dir <dir>       where the program goes (default: /usr/local/bin)
  --data-dir <dir>      configuration and uploads
                        (default: /var/lib/elgo-lms, on macOS ~/.elgo-lms)
  --port <port>         port of the server (default: 8080)
  --skip-db             use your own PostgreSQL 16+ (external, managed, Docker)
  --skip-redis          use your own Redis 7+
  --domain <host>       public host name of the portal
  --caddy               set up Caddy with automatic HTTPS for --domain (Linux)
  --from-source         for developers: build the checkout this script is in;
                        needs Go, Node.js and make
  --help                show this help

Without --skip-db and --skip-redis, PostgreSQL and Redis are installed with apt,
dnf or Homebrew. A database with a random password is created and shown at the
end. An existing installation keeps its configuration, database and service.

ELGO_RELEASE_BASE_URL names a mirror of https://github.com/<owner/repo>/releases.
EOF
}

say() { printf '%s\n' "$*"; }
step() { printf '\n==> %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}
have() { command -v "$1" >/dev/null 2>&1; }

# run executes a command, or shows it in a dry run.
run() {
  if $DRY_RUN; then
    printf '  would run:'
    printf ' %q' "$@"
    printf '\n'
  else
    "$@"
  fi
}

as_root() {
  if [ "$(id -u)" -eq 0 ]; then run "$@"; else run sudo "$@"; fi
}

# as_owner uses root rights only where the current user may not write.
as_owner() {
  local dir="$1"
  shift
  while [ ! -e "$dir" ]; do dir="$(dirname "$dir")"; done
  if [ -w "$dir" ]; then run "$@"; else as_root "$@"; fi
}

# write_root_file replaces a file with standard input, mode 0644.
write_root_file() {
  local target="$1" content
  content="$(cat)"
  if $DRY_RUN; then
    say "  would write $target"
    return
  fi
  printf '%s\n' "$content" >"$WORK_DIR/file"
  as_root install -o root -g root -m 0644 "$WORK_DIR/file" "$target"
}

# ---- options ----

need_value() {
  if [ "$2" -lt 2 ]; then die "$1 needs a value; see --help"; fi
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --yes | -y) ASSUME_YES=true ;;
      --dry-run) DRY_RUN=true ;;
      --skip-db) MANAGE_DB=false ;;
      --skip-redis) MANAGE_REDIS=false ;;
      --caddy) WITH_CADDY=true ;;
      --from-source) FROM_SOURCE=true ;;
      --version) need_value "$1" $#; VERSION="$2"; shift ;;
      --repo) need_value "$1" $#; REPO="$2"; shift ;;
      --bin-dir) need_value "$1" $#; BIN_DIR="$2"; shift ;;
      --data-dir) need_value "$1" $#; DATA_DIR="$2"; shift ;;
      --port) need_value "$1" $#; PORT="$2"; shift ;;
      --domain) need_value "$1" $#; DOMAIN="$2"; shift ;;
      --help | -h) usage; exit 0 ;;
      *) die "unknown option $1; see --help" ;;
    esac
    shift
  done
}

# matches reports whether a single line matches an extended regular expression.
matches() {
  case "$1" in *$'\n'*) return 1 ;; esac
  printf '%s\n' "$1" | LC_ALL=C grep -Eq "^($2)\$"
}

check_options() {
  matches "$REPO" '[A-Za-z0-9._-]+/[A-Za-z0-9._-]+' || die "--repo must look like owner/repo"
  matches "$VERSION" 'latest|v[0-9][A-Za-z0-9._-]*' || die "--version must be latest or a tag such as v2.0.0"
  matches "$PORT" '[0-9]{1,5}' || die "--port must be a number"
  PORT=$((10#$PORT))
  if [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ]; then
    die "--port must be between 1024 and 65535; use --caddy or another reverse proxy for port 443"
  fi
  if [ -n "$DOMAIN" ]; then
    matches "$DOMAIN" '([A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z0-9-]*[A-Za-z][A-Za-z0-9-]*' ||
      die "--domain must be a host name such as lms.example.edu, without https://"
  fi
  if $WITH_CADDY; then
    [ -n "$DOMAIN" ] || die "--caddy needs --domain"
    [ "$OS" = linux ] || die "--caddy is only supported on Linux"
  fi
  for dir in "$BIN_DIR" "$DATA_DIR"; do
    # The paths end up in the systemd unit, which hides the home directories.
    matches "$dir" '/[A-Za-z0-9._/@+-]+' || die "$dir must be an absolute path of letters, digits and . _ / @ + -"
    [ "$OS" = linux ] || continue
    case "$dir/" in
      /home/* | /root/* | /run/user/* | /tmp/* | /var/tmp/*) die "the service cannot use $dir; choose another directory" ;;
    esac
  done
}

# ---- platform ----

detect_platform() {
  case "$(uname -s)" in
    Linux) OS=linux ;;
    Darwin) OS=darwin ;;
    *) die "$(uname -s) is not supported; on Windows use install.ps1" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "there is no release for $(uname -m); amd64 and arm64 are supported" ;;
  esac
  if [ "$OS" = linux ]; then
    [ -n "$DATA_DIR" ] || DATA_DIR=/var/lib/elgo-lms
    if have apt-get; then PACKAGES=apt; elif have dnf; then PACKAGES=dnf; fi
  else
    [ -n "$DATA_DIR" ] || DATA_DIR="$HOME/.elgo-lms"
    if have brew; then PACKAGES=brew; fi
  fi
}

check_requirements() {
  if ! $FROM_SOURCE; then
    have curl || die "curl is required"
    have tar || die "tar is required"
    if ! have sha256sum && ! have shasum; then die "sha256sum or shasum is required to verify the download"; fi
  fi
  $DRY_RUN && return
  if [ "$OS" = linux ] && [ "$(id -u)" -ne 0 ] && ! have sudo; then die "run this script as root"; fi
  if [ "$OS" = darwin ] && [ "$(id -u)" -eq 0 ]; then die "run this script as your own user: Homebrew refuses to run as root"; fi
  if [ "$OS" = linux ] && [ ! -d /run/systemd/system ]; then
    die "this script sets up a systemd service, and systemd is not running here; see section 2 of docs/DEPLOYMENT.md"
  fi
}

# The data directory is closed to other users, so root has to look.
config_exists() {
  if [ -e "$DATA_DIR/elgo.yaml" ]; then return 0; fi
  if $DRY_RUN || [ "$OS" != linux ] || [ "$(id -u)" -eq 0 ] || [ ! -d "$DATA_DIR" ]; then return 1; fi
  sudo test -e "$DATA_DIR/elgo.yaml"
}

# ---- questions ----

# The script itself may come in on standard input, so answers come from the
# terminal.
ask() {
  local answer
  printf '%s [%s] ' "$1" "$2" >/dev/tty
  IFS= read -r answer </dev/tty || answer=""
  REPLY="${answer:-$2}"
}

confirm() {
  ask "$1 (y/n)" "$2"
  case "$REPLY" in y | Y | yes | YES | Yes) return 0 ;; *) return 1 ;; esac
}

interview() {
  if $ASSUME_YES || $DRY_RUN; then return; fi
  if ! (: </dev/tty) 2>/dev/null; then die "there is no terminal to ask on; add --yes to accept the defaults"; fi
  if ! $UPGRADE; then
    if $MANAGE_DB && ! confirm "Install PostgreSQL on this machine? Answer n to use your own" y; then MANAGE_DB=false; fi
    if $MANAGE_REDIS && ! confirm "Install Redis on this machine? Answer n to use your own" y; then MANAGE_REDIS=false; fi
    if [ "$OS" = linux ] && [ -z "$DOMAIN" ]; then
      ask "Public host name such as lms.example.edu, or - for none" "-"
      if [ "$REPLY" != "-" ]; then
        DOMAIN="$REPLY"
        if ! $WITH_CADDY && confirm "Set up Caddy with automatic HTTPS for $DOMAIN?" y; then WITH_CADDY=true; fi
      fi
    fi
    check_options
  fi
  describe_plan
  confirm "Go on?" y || die "nothing was changed"
}

describe_plan() {
  step "Plan"
  if $UPGRADE; then
    say "  Upgrade:     $DATA_DIR/elgo.yaml exists; configuration, database server and service are kept"
    say "  Migrations:  applied to the database before the program is replaced; make a backup first"
  fi
  if $FROM_SOURCE; then
    say "  Program:     built from this checkout, to $BIN_DIR/elgo-lms"
  else
    say "  Program:     $REPO $VERSION for $OS/$ARCH, to $BIN_DIR/elgo-lms"
  fi
  say "  Data:        $DATA_DIR"
  if ! $UPGRADE; then
    if $MANAGE_DB; then say "  PostgreSQL:  installed here, with the database $DB_NAME"; else say "  PostgreSQL:  your own"; fi
    if $MANAGE_REDIS; then say "  Redis:       installed here"; else say "  Redis:       your own"; fi
  fi
  if [ "$OS" = darwin ]; then
    say "  Service:     none; you start the server yourself, port $PORT"
  elif ! $UPGRADE; then
    say "  Service:     $SERVICE (systemd), port $PORT"
  fi
  if $WITH_CADDY; then say "  HTTPS:       Caddy for $DOMAIN"; fi
}

# ---- program ----

release_base() { printf '%s' "${ELGO_RELEASE_BASE_URL:-https://github.com/$REPO/releases}"; }

fetch() {
  local protocols="=https"
  case "$(release_base)" in http://*) protocols="=http,https" ;; esac
  curl --proto "$protocols" --fail --silent --show-error --location --retry 3 --connect-timeout 20 "$@"
}

resolve_version() {
  [ "$VERSION" = latest ] || return 0
  local url
  url="$(fetch --head --output /dev/null --write-out '%{url_effective}' "$(release_base)/latest")" ||
    die "cannot find the latest release of $REPO; name one with --version"
  VERSION="${url##*/}"
  matches "$VERSION" 'v[0-9][A-Za-z0-9._-]*' || die "$REPO has no release yet; name one with --version"
}

sha256_of() {
  if have sha256sum; then sha256sum "$1" | awk '{print $1}'; else shasum -a 256 "$1" | awk '{print $1}'; fi
}

# verify compares a file with its line in SHA256SUMS.txt. No line, or more than
# one, is as bad as a wrong sum.
verify() {
  local file="$1" name="$2" sums="$3" expected actual
  expected="$(awk -v name="$name" '$2 == name || $2 == "*" name { print $1 }' "$sums")"
  matches "$expected" '[0-9a-f]{64}' || die "SHA256SUMS.txt has no single entry for $name; nothing was installed"
  actual="$(sha256_of "$file")"
  if [ "$actual" != "$expected" ]; then
    die "the checksum of $name is wrong, so the download is damaged or was tampered with; nothing was installed
  expected $expected
  got      $actual"
  fi
}

download_program() {
  step "Downloading elgo-lms $VERSION for $OS/$ARCH"
  if $DRY_RUN; then
    say "  would download elgo-lms_${VERSION}_${OS}_${ARCH}.tar.gz and SHA256SUMS.txt from $(release_base)"
    say "  would stop unless the SHA-256 checksum matches"
    return
  fi
  resolve_version
  local package="elgo-lms_${VERSION}_${OS}_${ARCH}" base
  base="$(release_base)/download/$VERSION"
  fetch --output "$WORK_DIR/SHA256SUMS.txt" "$base/SHA256SUMS.txt" || die "cannot download SHA256SUMS.txt of $VERSION"
  fetch --output "$WORK_DIR/$package.tar.gz" "$base/$package.tar.gz" || die "cannot download $package.tar.gz"
  verify "$WORK_DIR/$package.tar.gz" "$package.tar.gz" "$WORK_DIR/SHA256SUMS.txt"
  say "  the SHA-256 checksum matches"
  tar -xzf "$WORK_DIR/$package.tar.gz" -C "$WORK_DIR"
  NEW_BINARY="$WORK_DIR/$package/elgo-lms"
  TEMPLATES="$WORK_DIR/$package/deploy"
  [ -f "$NEW_BINARY" ] || die "the archive holds no elgo-lms"
}

build_program() {
  step "Building elgo-lms from source"
  local source="${BASH_SOURCE[0]:-}" root
  [ -n "$source" ] && [ -f "$source" ] || die "--from-source only works from a checkout: run deploy/install.sh"
  root="$(cd "$(dirname "$source")/.." && pwd)"
  [ -f "$root/backend/go.mod" ] || die "--from-source only works from a checkout: run deploy/install.sh"
  TEMPLATES="$root/deploy"
  if ! $DRY_RUN; then
    [ "$(id -u)" -ne 0 ] || die "run --from-source as your own user; the script asks for sudo where it needs it"
    for tool in go node npm make; do have "$tool" || die "--from-source needs $tool"; done
  fi
  run make -C "$root" build-release
  NEW_BINARY="$root/bin/elgo-lms"
}

install_program() {
  local staged="$BIN_DIR/.elgo-lms.new"
  step "Installing $BIN_DIR/elgo-lms"
  as_owner "$BIN_DIR" mkdir -p "$BIN_DIR"
  as_owner "$BIN_DIR" install -m 0755 "${NEW_BINARY:-elgo-lms}" "$staged"
  if ! $DRY_RUN && ! "$staged" --version; then
    as_owner "$BIN_DIR" rm -f "$staged"
    die "the program does not run on this machine; nothing was installed"
  fi
  if $UPGRADE && ! migrate "$staged"; then
    as_owner "$BIN_DIR" rm -f "$staged"
    die "the migrations failed; the installed program was not replaced"
  fi
  # Renaming replaces a program that is running, writing into it would not.
  as_owner "$BIN_DIR" mv -f "$staged" "$BIN_DIR/elgo-lms"
}

# migrate applies the migrations of a new program with the existing
# configuration, as the user of the service.
migrate() {
  # shellcheck disable=SC2016 # expanded by the inner shell
  local script='cd "$1" && exec env ELGO_CONFIG_PATH="$1/elgo.yaml" "$2" migrate up'
  if [ "$OS" = darwin ]; then
    run sh -c "$script" sh "$DATA_DIR" "$1"
  elif [ "$(id -u)" -eq 0 ]; then
    run runuser -u "$SERVICE_USER" -- sh -c "$script" sh "$DATA_DIR" "$1"
  else
    run sudo -u "$SERVICE_USER" sh -c "$script" sh "$DATA_DIR" "$1"
  fi
}

# ---- PostgreSQL and Redis ----

port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

# apt_major prints the major version apt would install, or 0.
apt_major() {
  local major
  major="$(apt-cache policy "$1" 2>/dev/null | awk '/Candidate:/ { sub(/^[0-9]+:/, "", $2); split($2, v, /[^0-9]/); print v[1]; exit }')"
  printf '%s' "${major:-0}"
}

apt_get() { as_root env DEBIAN_FRONTEND=noninteractive apt-get "$@"; }

# add_apt_repository <name> <address of the key> <address, suite and component>
add_apt_repository() {
  local key="/usr/share/keyrings/$1.asc"
  fetch --output "$WORK_DIR/$1.asc" "$2" || die "cannot download the key of the $1 repository"
  as_root install -D -o root -g root -m 0644 "$WORK_DIR/$1.asc" "$key"
  echo "deb [signed-by=$key] $3" | write_root_file "/etc/apt/sources.list.d/$1.list"
  apt_get update -q
}

# has_package reports whether PostgreSQL or Redis comes from the package manager,
# rather than from a container or an app such as DBngin.
has_package() {
  if [ "$PACKAGES" = brew ]; then
    brew list --formula 2>/dev/null | grep -Eq "^$1(@.*)?\$"
  else
    id -u "$1" >/dev/null 2>&1
  fi
}

check_managed() {
  if $UPGRADE; then return; fi
  if ! $MANAGE_DB && ! $MANAGE_REDIS; then return; fi
  if [ -z "$PACKAGES" ]; then
    if [ "$OS" = darwin ]; then die "Homebrew is needed to install PostgreSQL and Redis (https://brew.sh); or use --skip-db --skip-redis"; fi
    die "PostgreSQL and Redis can only be installed with apt or dnf; install them yourself and use --skip-db --skip-redis"
  fi
  if $MANAGE_DB; then have openssl || die "openssl is required to generate the database password"; fi
  if $MANAGE_DB && port_in_use 5432 && ! has_package "$([ "$PACKAGES" = brew ] && echo postgresql || echo postgres)"; then
    die "another program uses port 5432; if it is your PostgreSQL, use --skip-db"
  fi
  if $MANAGE_REDIS && port_in_use 6379 && ! has_package redis && ! has_package valkey; then
    die "another program uses port 6379; if it is your Redis, use --skip-redis"
  fi
}

install_postgres() {
  step "Installing PostgreSQL"
  case "$PACKAGES" in
    apt)
      apt_get update -q
      if have psql && [ "$(server_major)" -ge "$MIN_POSTGRES" ]; then
        say "  PostgreSQL $(server_major) is already running"
      elif [ "$(apt_major postgresql)" -ge "$MIN_POSTGRES" ] || $DRY_RUN; then
        apt_get install -y -q postgresql postgresql-client
      else
        say "  this system only offers PostgreSQL $(apt_major postgresql); adding the repository of the PostgreSQL project"
        apt_get install -y -q postgresql-common ca-certificates
        as_root /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
        apt_get install -y -q "postgresql-$PGDG_POSTGRES" "postgresql-client-$PGDG_POSTGRES"
      fi
      as_root systemctl enable --now postgresql
      ;;
    dnf)
      if $DRY_RUN || dnf -q module list "postgresql:$MIN_POSTGRES" >/dev/null 2>&1; then
        as_root dnf -y -q module enable "postgresql:$MIN_POSTGRES"
      fi
      as_root dnf -y -q install postgresql-server postgresql
      if $DRY_RUN || ! as_root test -e /var/lib/pgsql/data/PG_VERSION; then
        as_root postgresql-setup --initdb
      fi
      as_root systemctl enable --now postgresql
      ;;
    brew)
      run brew install "postgresql@$PGDG_POSTGRES"
      run brew services start "postgresql@$PGDG_POSTGRES"
      if ! $DRY_RUN; then PATH="$(brew --prefix "postgresql@$PGDG_POSTGRES")/bin:$PATH"; fi
      ;;
  esac
  $DRY_RUN && return
  local tries=30
  until [ "$(server_major)" -gt 0 ]; do
    tries=$((tries - 1))
    [ "$tries" -gt 0 ] || die "PostgreSQL does not answer"
    sleep 1
  done
  [ "$(server_major)" -ge "$MIN_POSTGRES" ] ||
    die "PostgreSQL $(server_major) is running, but elgo-lms needs $MIN_POSTGRES or newer; upgrade it, or use --skip-db with another server"
}

# admin_sql runs SQL from standard input as the administrator of PostgreSQL.
admin_sql() {
  local flags="--no-psqlrc --quiet --tuples-only --no-align --set=ON_ERROR_STOP=1 --dbname=postgres"
  # shellcheck disable=SC2086 # the flags are separate words
  if [ "$PACKAGES" = brew ]; then
    psql $flags
  elif [ "$(id -u)" -eq 0 ]; then
    (cd / && runuser -u postgres -- psql $flags)
  else
    (cd / && sudo -u postgres psql $flags)
  fi
}

# server_major prints the major version of the running server, or 0.
server_major() {
  local number
  number="$(echo 'SHOW server_version_num;' | admin_sql 2>/dev/null)" || number=0
  printf '%s' "$((${number:-0} / 10000))"
}

create_database() {
  step "Creating the database $DB_NAME"
  if $DRY_RUN; then
    say "  would create the role $DB_USER with a random password, and the database $DB_NAME"
    DB_PASSWORD="(random)"
    return
  fi
  if [ "$(echo "SELECT 1 FROM pg_roles WHERE rolname = '$DB_USER';" | admin_sql)" = 1 ]; then
    DB_NOTE="The role $DB_USER exists already, so its password was left alone. If you do not know it, set a new one:
      ALTER ROLE $DB_USER PASSWORD '...';"
  else
    local password
    password="$(openssl rand -hex 24)"
    # Through standard input: arguments show up in the list of processes.
    echo "CREATE ROLE $DB_USER LOGIN PASSWORD '$password';" | admin_sql
    DB_PASSWORD="$password"
  fi
  if [ "$(echo "SELECT 1 FROM pg_database WHERE datname = '$DB_NAME';" | admin_sql)" != 1 ]; then
    echo "CREATE DATABASE $DB_NAME OWNER $DB_USER ENCODING 'UTF8' TEMPLATE template0;" | admin_sql
  fi
  [ -n "$DB_PASSWORD" ] || return 0
  if ! can_sign_in; then
    # Red Hat only lets operating system users in by default.
    local rules
    rules="$(echo 'SHOW hba_file;' | admin_sql)"
    say "  allowing $DB_USER to sign in with its password from this machine, in $rules"
    {
      echo "# elgo-lms, added by install.sh"
      echo "host $DB_NAME $DB_USER 127.0.0.1/32 scram-sha-256"
      echo "host $DB_NAME $DB_USER ::1/128 scram-sha-256"
      as_root cat "$rules"
    } >"$WORK_DIR/pg_hba.conf"
    as_root cp -p "$rules" "$rules.before-elgo-lms"
    # Keeps owner, mode and SELinux label of the file.
    as_root cp "$WORK_DIR/pg_hba.conf" "$rules"
    echo 'SELECT pg_reload_conf();' | admin_sql >/dev/null
    sleep 1
    can_sign_in || die "$DB_USER cannot sign in to PostgreSQL; check $rules"
  fi
}

can_sign_in() {
  echo 'SELECT 1;' | PGPASSWORD="$DB_PASSWORD" psql --no-psqlrc --quiet --no-password \
    --host=127.0.0.1 --username="$DB_USER" --dbname="$DB_NAME" >/dev/null 2>&1
}

install_redis() {
  step "Installing Redis"
  local unit=redis-server
  case "$PACKAGES" in
    apt)
      $MANAGE_DB || apt_get update -q
      if ! $DRY_RUN && [ "$(apt_major redis-server)" -lt "$MIN_REDIS" ]; then
        say "  this system only offers Redis $(apt_major redis-server); adding the repository of Redis"
        local codename
        # shellcheck source=/dev/null
        codename="$(. /etc/os-release && printf '%s' "${VERSION_CODENAME:-}")"
        [ -n "$codename" ] || die "cannot tell the release of this system; install Redis $MIN_REDIS yourself and use --skip-redis"
        add_apt_repository redis https://packages.redis.io/gpg "https://packages.redis.io/deb $codename main"
      fi
      apt_get install -y -q redis-server
      ;;
    dnf)
      if $DRY_RUN || dnf -q module list "redis:$MIN_REDIS" >/dev/null 2>&1; then
        as_root dnf -y -q module enable "redis:$MIN_REDIS"
      fi
      # Red Hat 10 replaced Redis by its fork Valkey, which speaks the same protocol.
      unit=redis
      if $DRY_RUN || dnf -q list redis >/dev/null 2>&1; then
        as_root dnf -y -q install redis
      else
        unit=valkey
        as_root dnf -y -q install valkey
      fi
      ;;
    brew)
      run brew install redis
      run brew services start redis
      ;;
  esac
  if [ "$PACKAGES" != brew ]; then as_root systemctl enable --now "$unit"; fi
  $DRY_RUN && return
  local tries=30
  until port_in_use 6379; do
    tries=$((tries - 1))
    [ "$tries" -gt 0 ] || die "Redis does not answer"
    sleep 1
  done
  [ "$(redis_major)" -ge "$MIN_REDIS" ] ||
    die "the Redis on 127.0.0.1:6379 is older than version $MIN_REDIS or asks for a password; use --skip-redis with a server of your own"
}

# redis_major prints the major version of the running server, or 0.
redis_major() {
  local major
  major="$(
    exec 3<>/dev/tcp/127.0.0.1/6379
    printf 'INFO server\r\nQUIT\r\n' >&3
    tr -d '\r' <&3 | sed -n 's/^redis_version:\([0-9]*\).*/\1/p'
  )" || major=0
  printf '%s' "${major:-0}"
}

# ---- service ----

# The template of the release, with the paths and the port of this machine.
service_unit() {
  sed -e "s|/usr/local/bin/elgo-lms|$BIN_DIR/elgo-lms|g" -e "s|/var/lib/elgo-lms|$DATA_DIR|g" \
    -e "s|APP_PORT=8080|APP_PORT=$PORT|" "$TEMPLATES/systemd/elgo-lms.service"
}

install_service() {
  step "Setting up the service"
  if ! id -u "$SERVICE_USER" >/dev/null 2>&1; then
    local shell=/usr/sbin/nologin
    [ -x "$shell" ] || shell=/sbin/nologin
    as_root useradd --system --user-group --home-dir "$DATA_DIR" --shell "$shell" "$SERVICE_USER"
  fi
  as_root install -d -o "$SERVICE_USER" -g "$SERVICE_USER" -m 0750 "$DATA_DIR"

  local unit="$UNIT_DIR/$SERVICE.service"
  if $UPGRADE && [ -e "$unit" ]; then
    say "  $unit stays as it is"
    PORT="$(sed -n 's/^Environment=APP_PORT=\([0-9]*\).*/\1/p' "$unit" | tail -n 1)"
    PORT="${PORT:-8080}"
  elif $DRY_RUN; then
    say "  would write $unit"
  else
    if [ -e "$unit" ]; then as_root cp -p "$unit" "$unit.before-elgo-lms"; fi
    service_unit | write_root_file "$unit"
  fi
  if $WITH_CADDY; then
    # Without it, every visitor would seem to come from this machine.
    as_root install -d -m 0755 "$UNIT_DIR/$SERVICE.service.d"
    printf '[Service]\nEnvironment=TRUSTED_PROXIES=127.0.0.1/32,::1/128\n' |
      write_root_file "$UNIT_DIR/$SERVICE.service.d/10-proxy.conf"
  fi
  as_root systemctl daemon-reload
  as_root systemctl enable "$SERVICE"
  as_root systemctl restart "$SERVICE"
  $DRY_RUN && return
  local tries=60
  until curl --silent --fail --output /dev/null --max-time 2 "http://127.0.0.1:$PORT/healthz"; do
    tries=$((tries - 1))
    [ "$tries" -gt 0 ] || die "the server does not answer on port $PORT; see: sudo journalctl -u $SERVICE -n 50 --no-pager"
    sleep 1
  done
  say "  the server answers on port $PORT"
}

# ---- HTTPS ----

install_caddy() {
  step "Setting up Caddy for $DOMAIN"
  if ! have caddy || $DRY_RUN; then
    case "$PACKAGES" in
      apt)
        apt_get update -q
        if ! $DRY_RUN && [ "$(apt_major caddy)" -lt 2 ]; then
          add_apt_repository caddy-stable https://dl.cloudsmith.io/public/caddy/stable/gpg.key \
            "https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main"
        fi
        apt_get install -y -q caddy
        ;;
      dnf)
        if ! $DRY_RUN && ! dnf -q list caddy >/dev/null 2>&1; then
          as_root dnf -y -q install 'dnf-command(copr)'
          as_root dnf -y -q copr enable @caddy/caddy
        fi
        as_root dnf -y -q install caddy
        ;;
      *) die "install Caddy yourself (https://caddyserver.com/docs/install) and run this script again" ;;
    esac
  fi
  # A file of its own leaves other sites of this server alone.
  local site=/etc/caddy/elgo-lms.caddy main=/etc/caddy/Caddyfile
  if $DRY_RUN; then
    say "  would write $site and import it in $main"
  else
    sed -e "s/lms\.example\.edu/$DOMAIN/g" -e "s/127\.0\.0\.1:8080/127.0.0.1:$PORT/" "$TEMPLATES/caddy/Caddyfile.example" |
      write_root_file "$site"
    if ! as_root grep -qxF "import $site" "$main" 2>/dev/null; then
      if [ -e "$main" ]; then as_root cp -p "$main" "$main.before-elgo-lms"; fi
      { if [ -e "$main" ]; then as_root cat "$main"; fi; printf '\nimport %s\n' "$site"; } >"$WORK_DIR/Caddyfile"
      write_root_file "$main" <"$WORK_DIR/Caddyfile"
    fi
    as_root caddy validate --config "$main" --adapter caddyfile >/dev/null 2>"$WORK_DIR/caddy.log" ||
      die "Caddy refuses its configuration: $(tail -n 1 "$WORK_DIR/caddy.log")"
  fi
  if ! as_root systemctl enable --now caddy || ! as_root systemctl reload-or-restart caddy; then
    die "Caddy does not start; is another web server using port 80 or 443? See: sudo journalctl -u caddy -n 50 --no-pager"
  fi
}

# ---- end ----

print_credentials() {
  [ -n "$DB_PASSWORD" ] || return 0
  cat <<EOF

  Database (enter it in the web installer, and keep it in a safe place):
    Host      127.0.0.1
    Port      5432
    Database  $DB_NAME
    User      $DB_USER
    Password  $DB_PASSWORD
EOF
}

portal_url() {
  if $WITH_CADDY; then
    printf 'https://%s' "$DOMAIN"
  elif [ "$OS" = darwin ]; then
    printf 'http://localhost:%s' "$PORT"
  else
    local address=""
    if ! $DRY_RUN && have hostname; then address="$(hostname -I 2>/dev/null | awk '{print $1}')" || address=""; fi
    printf 'http://%s:%s' "${address:-<address of this server>}" "$PORT"
  fi
}

summary() {
  if $DRY_RUN; then
    step "Dry run: nothing was changed"
    return
  fi
  if $UPGRADE; then
    step "elgo-lms was upgraded"
    if [ "$OS" = darwin ]; then say "  Restart the server to use the new version."; fi
    return
  fi
  step "elgo-lms is installed"
  print_credentials
  if [ -n "$DB_NOTE" ]; then printf '\n  %s\n' "$DB_NOTE"; fi
  if $MANAGE_REDIS; then printf '\n  Redis: 127.0.0.1:6379, without a password; only this machine can reach it\n'; fi
  if [ "$OS" = darwin ]; then
    cat <<EOF

  1. Start the server:       APP_PORT=$PORT '$BIN_DIR/elgo-lms' --data-dir '$DATA_DIR'
  2. Copy the setup token that it prints.
  3. Open the web installer: $(portal_url)/install
EOF
    return
  fi
  cat <<EOF

  1. Read the setup token:   sudo journalctl -u $SERVICE -n 50 --no-pager
  2. Open the web installer: $(portal_url)/install
EOF
  if $WITH_CADDY; then
    printf '\n  %s has to point to this server, and ports 80 and 443 have to be open.\n' "$DOMAIN"
  else
    cat <<EOF

  The connection is not encrypted yet, and browsers only keep users signed in over
  HTTPS. Set up a reverse proxy before you open the web installer (--domain and
  --caddy, or section 3 of docs/DEPLOYMENT.md), and close port $PORT to the outside.
EOF
  fi
}

cleanup() {
  local status=$?
  if [ -n "$WORK_DIR" ]; then rm -rf "$WORK_DIR"; fi
  if [ "$status" -ne 0 ] && ! $FINISHED && ! $DRY_RUN && [ -n "$DB_PASSWORD" ]; then
    # Nobody else knows the password.
    printf '\nThe installation stopped, but the database exists already:\n' >&2
    print_credentials >&2
  fi
}

main() {
  parse_args "$@"
  detect_platform
  check_options
  check_requirements
  if config_exists; then UPGRADE=true; fi
  interview
  if $ASSUME_YES || $DRY_RUN; then describe_plan; fi
  check_managed

  trap cleanup EXIT
  if ! $DRY_RUN; then
    WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/elgo-lms.XXXXXX")"
  fi
  # The program first: a bad download must not leave a half-installed system.
  if $FROM_SOURCE; then build_program; else download_program; fi
  if ! $UPGRADE; then
    if $MANAGE_DB; then
      install_postgres
      create_database
    fi
    if $MANAGE_REDIS; then install_redis; fi
  fi
  install_program
  if [ "$OS" = linux ]; then
    install_service
  else
    run mkdir -p "$DATA_DIR"
    run chmod 0750 "$DATA_DIR"
  fi
  if $WITH_CADDY; then install_caddy; fi
  summary
  FINISHED=true
}

main "$@"
