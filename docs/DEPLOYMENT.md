# Deploying elgo-lms in Production

This guide covers installing `elgo-lms` with a setup program, a Linux package, an install script or Docker Compose, or step by step on an Ubuntu 24.04 / Debian 12 VPS with `systemd` and Caddy or Nginx. After the installation, the [Quickstart](QUICKSTART.md) leads through the first day.

## Quick Install

| Way | Good for | Section |
| :--- | :--- | :--- |
| Setup wizard (`.exe`) | Windows, with a few clicks | [Windows setup wizard](#windows-setup-wizard) |
| `.deb`, `.rpm` | Linux servers that are managed with packages | [Linux packages](#linux-packages-deb-and-rpm) |
| `install.sh`, `install.ps1` | Everything on one new server with one command | [Install scripts](#install-scripts) |
| Docker Compose | Servers that run containers | [Docker Compose](#docker-compose) |

All files of a release are listed with their SHA-256 checksums in `SHA256SUMS.txt`. Compare them before you install:

```bash
sha256sum -c --ignore-missing SHA256SUMS.txt
```

On Windows, `Get-FileHash .\elgo-lms_v2.0.0_windows_amd64_setup.exe` shows the checksum of a file.

**Stay with one way per server.** A package and the install script use different folders for the program, and a service that both have set up is hard to update.

### Windows Setup Wizard

For 64-bit Windows 10, Windows 11 and Windows Server 2019 or newer.

1. Download `elgo-lms_v2.0.0_windows_amd64_setup.exe` from [Releases](https://github.com/librian1601/elgo-lms/releases) and start it. The program is not signed yet, so Windows SmartScreen may warn about an unknown publisher. If the checksum is right, choose *More info → Run anyway*.
2. Accept the license, and choose the folders for the program (`C:\Program Files\elgo-lms`) and for the data (`C:\ProgramData\elgo-lms`).
3. Choose the tasks:

   | Task | Default | What it does |
   | :--- | :--- | :--- |
   | Windows service | on | Registers and starts the service `elgo-lms`, which runs as its own account and starts with Windows |
   | Firewall rule | on | Opens TCP port 8080 on domain and private networks, not on public ones |
   | Add to `PATH` | on | `elgo-lms backup`, `restore` and `migrate` work in every new terminal |
   | Open the web installer | on | Opens `http://localhost:8080/install` at the end |
   | PostgreSQL 16 | off | Installs PostgreSQL with `winget` and creates a role and an empty database |
   | Memurai Developer | off | Installs a Redis for Windows with `winget`. **Its license allows development and testing only, not production** |

4. The last pages show the setup token and, if the wizard installed PostgreSQL, where the password of the database is. Go on with [section 4](#4-complete-the-web-installer-install).

Without `winget`, for example on Windows Server 2019, install PostgreSQL and Redis yourself. For production, use a licensed Memurai, or Redis on a Linux server.

**Updates:** run the setup of the new version. It keeps the folders, the settings of the service and all data, and applies the migrations before it replaces the program. If they fail, nothing is changed.

**Uninstalling** removes the service, the firewall rule, the `PATH` entry and the program. The data folder with `elgo.yaml` and the uploads stays, as do PostgreSQL and Memurai.

**Without questions**, for example with a management tool:

```powershell
.\elgo-lms_v2.0.0_windows_amd64_setup.exe /VERYSILENT /SUPPRESSMSGBOXES /TASKS="service,firewall,path" /DATADIR="D:\elgo-lms-data" /LOG="setup.log"
```

Exit code `0` means success, and `10` that the program was installed but a task failed: the log names it.

### Linux Packages (`.deb` and `.rpm`)

The packages exist for `amd64` and `arm64`. They install the program, a `systemd` service and an example configuration, but no database.

```bash
# Ubuntu 24.04+, Debian
sudo apt install ./elgo-lms_v2.0.0_linux_amd64.deb

# RHEL, Rocky Linux, AlmaLinux
sudo dnf install ./elgo-lms_v2.0.0_linux_amd64.rpm
```

PostgreSQL 16+ and Redis 7+ are *recommended* packages: `apt` and `dnf` install them as well if the distribution offers versions that are new enough, and otherwise go on without them. [Section 1](#1-install-postgresql-16-and-redis-7) shows how to install them and create the database. Then start the service and read the setup token:

```bash
sudo systemctl enable --now elgo-lms
sudo journalctl -u elgo-lms -n 50 --no-pager
```

| Path | Contents |
| :--- | :--- |
| `/usr/bin/elgo-lms` | The program |
| `/lib/systemd/system/elgo-lms.service` | The service. Change it with `sudo systemctl edit elgo-lms`, not in this file |
| `/var/lib/elgo-lms` | `elgo.yaml` and uploads, owned by the system user `elgo` |
| `/etc/elgo-lms/elgo.yaml.example` | Every common setting, explained |
| `/etc/elgo-lms/env` | Optional: environment variables for the service. They win over `elgo.yaml` |

**Updates:** install the package of the new version in the same way. It applies the migrations and then restarts the service. If the migrations fail, for example because the database is not running, the service keeps running the old version, and the package says how to go on.

**Removing** the package stops the service. `/var/lib/elgo-lms`, the user `elgo` and the database stay, even with `apt purge`. Delete them by hand if you no longer need the data.

**Coming from `install.sh`:** its service file in `/etc/systemd/system` wins over the one of the package. Install the package, then remove the old files:

```bash
sudo rm /etc/systemd/system/elgo-lms.service /usr/local/bin/elgo-lms
sudo systemctl daemon-reload && sudo systemctl restart elgo-lms
```

### Docker Compose

[`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml) starts PostgreSQL, Redis and `elgo-lms`. No prebuilt image is published, so Compose builds it from the repository, which takes some minutes.

```bash
git clone https://github.com/librian1601/elgo-lms.git
cd elgo-lms && git checkout v2.0.0
cd deploy/docker
cp .env.example .env            # then set POSTGRES_PASSWORD
docker compose up -d --build
docker compose logs app         # shows the setup token
```

Open `http://localhost:8080/install` and enter:

| Field | Value |
| :--- | :--- |
| Host, port | `postgres`, `5432` |
| Database, user | `elgo_lms`, `elgo` |
| Password | `POSTGRES_PASSWORD` from `.env` |
| SSL mode | `disable`: the connection stays inside the Compose network |
| Redis | `redis:6379`, no password |

The port is only open on the machine itself. Put a [reverse proxy](#3-configure-a-reverse-proxy-caddy-or-nginx) with HTTPS in front of it, and set `trusted_proxies` as in [section 5](#5-configure-trusted_proxies-required-behind-reverse-proxies). The proxy reaches the container through the gateway of the Compose network, so its address is that of the gateway (`docker network inspect elgo-lms_default`), not `127.0.0.1`.

**Updates:** back up, check out the new tag, set `ELGO_VERSION` in `.env`, and run:

```bash
docker compose build app
docker compose run --rm app migrate up
docker compose up -d
```

**Backup:** the volumes `elgo-lms_postgres` and `elgo-lms_elgo` hold everything. The image has no `pg_dump`, so dump the database from its own container:

```bash
docker compose exec -T postgres pg_dump -U elgo -Fc elgo_lms > "elgo_lms_$(date +%F).dump"
docker compose cp app:/var/lib/elgo-lms "./elgo-lms-data-$(date +%F)"
```

**Without the web installer**, pass `DATABASE_URL`, `REDIS_URL` and `JWT_SECRET` (32 characters or more) as environment variables, together with `APP_URL` and `FRONTEND_ORIGIN`, which are both the public address. Live exams and notifications refuse connections from any other origin than `FRONTEND_ORIGIN`. Run `elgo-lms migrate up` once before the first start.

### Install Scripts

The install scripts download the program of a release, compare it with `SHA256SUMS.txt` and stop before they change anything if the checksum differs. No Go toolchain is needed. Run a script again to upgrade.

#### Linux and macOS (`install.sh`)

A server with everything on one machine, including PostgreSQL 16+, Redis 7+ and Caddy with automatic HTTPS:

```bash
curl -fsSL https://github.com/librian1601/elgo-lms/releases/latest/download/install.sh |
  sudo bash -s -- --yes --domain lms.example.edu --caddy
```

With your own PostgreSQL and Redis (external, managed or in Docker):

```bash
curl -fsSL https://github.com/librian1601/elgo-lms/releases/latest/download/install.sh |
  sudo bash -s -- --yes --skip-db --skip-redis
```

Without `--yes` the script asks, and `--dry-run` only prints what it would do.

| Option | Meaning |
| :--- | :--- |
| `--yes`, `--dry-run`, `--help` | Do not ask; change nothing; show the options |
| `--version <tag>`, `--repo <owner/repo>` | Release to install (default `latest`), and its repository |
| `--bin-dir <dir>`, `--data-dir <dir>`, `--port <port>` | Default `/usr/local/bin`, `/var/lib/elgo-lms` (macOS: `~/.elgo-lms`) and `8080` |
| `--skip-db`, `--skip-redis` | Use your own PostgreSQL or Redis |
| `--domain <host> --caddy` | Set up Caddy with automatic HTTPS (Linux). The name has to point to the server, with ports 80 and 443 open |
| `--from-source` | For developers, see below |

- **Linux** needs `systemd`, and `apt` or `dnf` unless you use `--skip-db --skip-redis`. The script creates the system user `elgo`, `/var/lib/elgo-lms` (`0750`) and the `elgo-lms` service of [`deploy/systemd/`](../deploy/systemd/). If the distribution only offers older versions, PostgreSQL and Redis come from the package repositories of the two projects.
- **macOS** needs Homebrew for PostgreSQL and Redis, and is run without `sudo`. No service is set up; the script prints the command that starts the server.
- The password of the new database is random and shown once, at the end. Enter it in the web installer.
- Read the setup token with `sudo journalctl -u elgo-lms -n 50 --no-pager`, open the printed address, and go on with [section 4](#4-complete-the-web-installer-install).

`--from-source` builds the checkout that the script is in instead of downloading a release. It needs Go, Node.js and `make`, and is meant for development: `./deploy/install.sh --from-source --skip-db --skip-redis`.

#### Windows (`install.ps1`)

In a PowerShell window started **as administrator** (Windows PowerShell 5.1 or PowerShell 7, 64-bit Windows):

```powershell
irm https://github.com/librian1601/elgo-lms/releases/latest/download/install.ps1 | iex
```

With options, such as your own PostgreSQL and Redis:

```powershell
& ([scriptblock]::Create((irm https://github.com/librian1601/elgo-lms/releases/latest/download/install.ps1))) -SkipDb -SkipRedis
```

The options are `-Version`, `-Repo`, `-InstallDir` (default `C:\Program Files\elgo-lms`), `-DataDir` (default `C:\ProgramData\elgo-lms`), `-Port`, `-SkipDb`, `-SkipRedis`, `-DryRun`, `-NonInteractive` and `-Help`.

- PostgreSQL 17 and Memurai Developer, a Redis for Windows, are installed with `winget`. Without `winget`, for example on Windows Server 2019, install both yourself and use `-SkipDb -SkipRedis`. **Memurai Developer is not licensed for production**: use a licensed Memurai or a Redis server on another machine there.
- The Windows service `elgo-lms` runs as its own account (`NT SERVICE\elgo-lms`) and starts again after a failure. Only that account and administrators can open the data directory. Manage it with `Restart-Service elgo-lms`.
- A firewall rule opens the port on domain and private networks. On a network that Windows treats as public, the port stays closed.
- The log is `C:\ProgramData\elgo-lms\logs\elgo-lms.log`; at 20 MiB it becomes `elgo-lms.log.1`. It also holds the setup token: `Get-Content C:\ProgramData\elgo-lms\logs\elgo-lms.log -Tail 30`.
- Open `http://localhost:8080/install` on the machine itself. From other computers, browsers only keep users signed in over HTTPS, so put a reverse proxy in front. With [Caddy](https://caddyserver.com/docs/install), that is `caddy reverse-proxy --from lms.example.edu --to 127.0.0.1:8080`. Then set [`trusted_proxies`](#5-configure-trusted_proxies-required-behind-reverse-proxies).

## Architecture on a Single Server

```text
Internet (HTTPS :443)
   │
   ▼
[Caddy / Nginx] ──► reverse proxy (127.0.0.1:8080) + WebSocket (/api/v1/ws/*)
   │
   ▼
[elgo-lms binary (systemd, user: elgo)]
   ├── Embedded React SPA + REST API + Exam WebSocket Hub
   ├── /var/lib/elgo-lms/elgo.yaml (mode 0600, written by Web Installer)
   ├── PostgreSQL 16+ (local or managed)
   ├── Redis 7+ (local or managed)
   └── File Storage: /var/lib/elgo-lms/data/uploads OR S3-compatible bucket
```

---

Sections 1 to 3 are the steps of `install.sh` done by hand.

## 1. Install PostgreSQL 16+ and Redis 7+

### Ubuntu / Debian

```bash
sudo apt update
sudo apt install -y postgresql postgresql-client redis-server curl tar
sudo systemctl enable --now postgresql redis-server
```

### RHEL 9, Rocky Linux 9 and AlmaLinux 9

```bash
sudo dnf module enable -y postgresql:16 redis:7
sudo dnf install -y postgresql-server postgresql redis tar
sudo postgresql-setup --initdb
# Let elgo-lms sign in with a password instead of the name of its system user.
sudo sed -i -E 's/^(host.*)[[:space:]]ident$/\1 scram-sha-256/' /var/lib/pgsql/data/pg_hba.conf
sudo systemctl enable --now postgresql redis
```

Version 10 has no modules: leave out the first command. It offers Valkey instead of Redis, which speaks the same protocol (`sudo dnf install valkey`, service `valkey`).

### Check and Create the Database

Verify PostgreSQL is version **16 or newer** and Redis responds:

```bash
psql --version
redis-cli ping
```

Create a dedicated PostgreSQL role and an **empty** database for `elgo-lms`:

```bash
sudo -u postgres psql <<'SQL'
CREATE ROLE elgo WITH LOGIN PASSWORD 'CHANGE_THIS_STRONG_DB_PASSWORD';
CREATE DATABASE elgo_lms OWNER elgo ENCODING 'UTF8';
SQL
```

> **Tip:** Keep PostgreSQL and Redis bound to `127.0.0.1` unless you run them on dedicated private-network hosts with TLS enabled.

---

## 2. Install the `elgo-lms` Binary and `systemd` Service

1. Create a dedicated unprivileged system user and state directory:

   ```bash
   sudo useradd --system --home-dir /var/lib/elgo-lms --shell /usr/sbin/nologin elgo
   sudo install -d -o elgo -g elgo -m 0750 /var/lib/elgo-lms
   ```

   `/var/lib/elgo-lms` is owned by `elgo:elgo` (`0750`) so the Web Installer can atomically stage and commit `/var/lib/elgo-lms/elgo.yaml` (`0600`) during Setup Mode and store local uploads under `/var/lib/elgo-lms/data/uploads`.

2. Download the release archive (`linux_amd64` or `linux_arm64`) and verify its SHA-256 checksum:

   ```bash
   VERSION="v2.0.0"
   ARCH="amd64" # or arm64
   curl -fsSLO "https://github.com/librian1601/elgo-lms/releases/download/${VERSION}/elgo-lms_${VERSION}_linux_${ARCH}.tar.gz"
   curl -fsSLO "https://github.com/librian1601/elgo-lms/releases/download/${VERSION}/SHA256SUMS.txt"

   sha256sum -c --ignore-missing SHA256SUMS.txt
   tar -xzf "elgo-lms_${VERSION}_linux_${ARCH}.tar.gz"
   ```

3. Install the binary and `systemd` unit file:

   ```bash
   cd "elgo-lms_${VERSION}_linux_${ARCH}"
   sudo install -o root -g root -m 0755 ./elgo-lms /usr/local/bin/elgo-lms
   sudo install -o root -g root -m 0644 ./deploy/systemd/elgo-lms.service /etc/systemd/system/elgo-lms.service

   /usr/local/bin/elgo-lms --version
   ```

4. Enable and start the service:

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now elgo-lms
   sudo systemctl status elgo-lms --no-pager
   ```

---

## 3. Configure a Reverse Proxy (Caddy or Nginx)

Expose `elgo-lms` over HTTPS before running the Web Installer so your Setup Token, database password, S3 keys, and administrator password travel exclusively over TLS.

### Option A: Caddy (Recommended — Automatic HTTPS & WebSockets)

1. Install Caddy following the [official Caddy apt repository instructions](https://caddyserver.com/docs/install#debian-ubuntu-raspbian).
2. Copy `deploy/caddy/Caddyfile.example` to `/etc/caddy/Caddyfile` and replace `lms.example.edu` with your domain:

   ```caddyfile
   lms.example.edu {
       encode zstd gzip
       request_body {
           max_size 30MB
       }
       reverse_proxy 127.0.0.1:8080 {
           header_up X-Real-IP {remote_host}
       }
   }
   ```

3. Validate and reload Caddy:

   ```bash
   sudo caddy validate --config /etc/caddy/Caddyfile
   sudo systemctl reload caddy
   ```

### Option B: Nginx + Certbot

1. Copy `deploy/nginx/elgo-lms.conf.example` to `/etc/nginx/sites-available/elgo-lms.conf`.
2. Replace `lms.example.edu` and the `ssl_certificate` / `ssl_certificate_key` paths with your domain and Let's Encrypt certificates.
3. Enable and reload Nginx:

   ```bash
   sudo ln -s /etc/nginx/sites-available/elgo-lms.conf /etc/nginx/sites-enabled/elgo-lms.conf
   sudo nginx -t
   sudo systemctl reload nginx
   ```

   Notice that the Nginx template explicitly handles:
   - `client_max_body_size 30m;` (aligned with the backend's 25 MiB per-file limit + multipart framing overhead).
   - WebSocket upgrades on `/api/v1/ws/` (`/api/v1/ws/quiz-attempts/{attemptId}`) with 1-hour read/send timeouts (`proxy_read_timeout 3600s;`) and `proxy_buffering off;` for live exams.

### Uploaded Content Packages (`/pkg/`)

Pages of IMS content packages, SCORM packages and H5P content are served by the backend at `/pkg/<token>/...`, outside `/api/v1/`. The templates in `deploy/` forward every path, so they need no change. With your own proxy configuration:

- Forward `/pkg/` to the backend, also when the web interface is served from elsewhere.
- Keep the `Content-Security-Policy: frame-src 'self' https://www.youtube-nocookie.com/embed/ https://player.vimeo.com/video/` that `elgo-lms` sends with the pages of the web interface. It stops scripts and links in a package from taking the frame to another site, and lets the home page show videos. A proxy that replaces the header has to include that directive. One that adds a second policy has to allow the same frames too, since browsers apply both.
- If another web server serves the interface, it has to send that header itself, and has to name the API if that is on another origin: `frame-src 'self' https://api.example.edu https://www.youtube-nocookie.com/embed/ https://player.vimeo.com/video/`. The binary names no other API, so a build with `RELEASE_API_BASE_URL` on another origin cannot show packages; keep the default `/`.
- Do not add or replace `Content-Security-Policy`, `X-Frame-Options`, `Cross-Origin-Resource-Policy` or `Access-Control-Allow-Origin` on this path. `X-Frame-Options: DENY` keeps the player empty, and a weaker policy removes its protection.
- Pass on the `Host` header of the browser (`proxy_set_header Host $host;` in Nginx, with the port if it is not 80 or 443: `$http_host`). The policy of H5P pages names it as the only host they may load from; with another name, some content plays without its sounds.
- Do not cache this path, and do not let the proxy rewrite its HTML. Pages of SCORM packages carry the progress of the participant.
- The token in the path opens the package for up to 2 hours. `elgo-lms` hides it in its own access log; leave these paths out of the proxy's log too, or protect that log.
- The H5P player is part of the binary: no node needs access to `h5p.org` or a CDN. Content that refers to media on other sites, such as YouTube videos, plays without them.
- With several nodes, every node needs the same `JWT_SECRET` (and `STORAGE_SIGNING_SECRET`, if set), or a token of one node fails on the next.

---

## 4. Complete the Web Installer (`/install`)

Because `/var/lib/elgo-lms/elgo.yaml` does not exist yet, `elgo-lms` starts in **Setup Mode** and prints a one-time Setup Token to `journald`:

```bash
sudo journalctl -u elgo-lms -n 50 --no-pager
```

Look for the `Setup token:` line in the `elgo-lms is not installed yet` banner.

1. Open `https://lms.example.edu/install` in your browser.
2. **Step 1 — Language & Token:** Select the portal language (`Bahasa Indonesia` or `English`), enter the Setup Token, and click **Verify & continue**.
3. **Step 2 — Deployment Profile, Database, Redis & Storage:**
   - Choose a **Deployment Profile**:
     - **Standalone (Single Server)** *(default)* — for a single VPS/host. Supports either **Local disk** (`./data/uploads` -> `/var/lib/elgo-lms/data/uploads`) or **S3 / S3-compatible** storage, with optional reverse-proxy **Trusted Proxies** and **Drain Delay** settings.
     - **Load Balancer (Multi-Node)** — for two or more Linux servers behind Nginx or HAProxy. Enforces **S3-compatible object storage** and at least one **Trusted Proxies** IP/CIDR (default `Drain Delay: 5s`).
     - **Kubernetes (Multi-Pod)** — for multi-pod Kubernetes clusters. Enforces **S3-compatible object storage** and **Trusted Proxies** IP/CIDR, configures the target **Kubernetes Namespace** (default `elgo-lms`) and **Drain Delay** (default `5s`), and sets `AUTO_MIGRATE="false"` for application pods.
   - Enter your PostgreSQL credentials (`elgo` / `elgo_lms`), Redis address (`127.0.0.1:6379`), and storage details. Click **Test connections** and confirm all three components report OK.
4. **Step 3 — Institution & Theme:** Enter your institution name, verify the public portal URL (`https://lms.example.edu`), optionally upload a PNG/JPEG/WebP logo (max 2 MiB), and pick a starting theme preset.
5. **Step 4 — Administrator:** Create the first System Administrator (its username is automatically `admin`).
6. **Step 5 — Review & Install:** Click **Install elgo-lms**. The backend applies embedded migrations, seeds the admin account and theme, generates fresh 256-bit `jwt.secret` and `storage.signing_secret` keys, writes `/var/lib/elgo-lms/elgo.yaml` (mode `0600`, best-effort on read-only Kubernetes root filesystems), and switches immediately to **Live Mode** without requiring a restart.
7. **Save One-Time Cluster Artifacts (`Load Balancer` and `Kubernetes` profiles only):**
   - For **Load Balancer**, copy or download the generated `elgo.yaml` and distribute it (mode `0600`) to Node 2..N so every replica shares identical cryptographic secrets, database/Redis endpoints, S3 settings, and `trusted_proxies`.
   - For **Kubernetes**, copy or download `configmap.yaml` and `secret.yaml`, apply them to your cluster (`kubectl apply -f configmap.yaml -f secret.yaml`), and roll out [`deploy/k8s/`](../deploy/k8s/).
   - **Security note:** One-time cluster artifacts are delivered with `Cache-Control: no-store`, kept strictly in browser memory for the completion screen only, and never written to browser storage or server logs. Never commit `elgo.yaml` or `secret.yaml` to Git.

Verify health after installation:

```bash
curl -fsS https://lms.example.edu/api/v1/health
```

---

## 5. Configure `trusted_proxies` (Required Behind Reverse Proxies)

By default, `elgo-lms` runs in **strict mode** and ignores `X-Forwarded-For` / `X-Real-IP` to prevent IP spoofing. Behind Caddy or Nginx on the same host, add the proxy loopback CIDRs to `/var/lib/elgo-lms/elgo.yaml` so login rate limiting and access logs record real client IPs:

```yaml
app:
  env: production
  port: 8080
  url: https://lms.example.edu
  frontend_origin: https://lms.example.edu
  trusted_proxies:
    - 127.0.0.1/32
    - "::1/128"
```

(Inline syntax `trusted_proxies: ["127.0.0.1/32", "::1/128"]` or comma-separated `TRUSTED_PROXIES="127.0.0.1/32,::1/128"` are also accepted.)

### Deploying Behind Cloudflare + Caddy/Nginx

When traffic flows `Client -> Cloudflare -> Caddy/Nginx -> elgo-lms`, include **both** your local proxy loopback and Cloudflare's official edge CIDRs (check [cloudflare.com/ips](https://www.cloudflare.com/ips/) for the current list):

```yaml
app:
  trusted_proxies:
    - 127.0.0.1/32
    - "::1/128"
    # Cloudflare IPv4 (verify against https://www.cloudflare.com/ips-v4/)
    - 173.245.48.0/20
    - 103.21.244.0/22
    - 103.22.200.0/22
    - 103.31.4.0/22
    - 141.101.64.0/18
    - 108.162.192.0/18
    - 190.93.240.0/20
    - 188.114.96.0/20
    - 197.234.240.0/22
    - 198.41.128.0/17
    - 162.158.0.0/15
    - 104.16.0.0/13
    - 104.24.0.0/14
    - 172.64.0.0/13
    - 131.0.72.0/22
    # Cloudflare IPv6 (verify against https://www.cloudflare.com/ips-v6/)
    - 2400:cb00::/32
    - 2606:4700::/32
    - 2803:f800::/32
    - 2405:b500::/32
    - 2405:8100::/32
    - 2a06:98c0::/29
    - 2c0f:f248::/32
```

Restart `elgo-lms` after editing `elgo.yaml`:

```bash
sudo systemctl restart elgo-lms
```

### Sign-in with Google (Optional)

1. In the Google Cloud Console, configure the OAuth consent screen and create an OAuth client of the type **Web application**.
2. Add the **Authorized redirect URI** shown at `/admin/people/auth`, exactly as written: `https://lms.example.edu/api/v1/auth/oauth/google/callback`.
3. Enter the Client ID and Client Secret on the same page and enable Google sign-in. No restart is needed.

Google accepts only HTTPS addresses on public domains, and `http://localhost` for development. The URI is built from `frontend_origin`. Only when browsers reach the API on another origin than the portal, name that origin as well:

```yaml
app:
  frontend_origin: https://lms.example.edu
  api_origin: https://api.lms.example.edu
```

The Client Secret is encrypted with a key derived from `JWT_SECRET`, so enter it again after changing that. The server itself must be able to reach `oauth2.googleapis.com` and `www.googleapis.com`.

---

## 6. S3-Compatible Object Storage

You can configure S3-compatible storage directly in Step 2 of the Web Installer, or later in `/var/lib/elgo-lms/elgo.yaml` (or via environment variables `STORAGE_DRIVER=s3`, `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_PREFIX`, `S3_FORCE_PATH_STYLE`).

### Provider Examples

**AWS S3** (leave `endpoint` empty and `force_path_style: false`):

```yaml
storage:
  driver: s3
  signing_secret: "<keep-existing-secret>"
  s3:
    region: ap-southeast-1
    bucket: campus-elgo-uploads
    access_key_id: "AKIA..."
    secret_access_key: "..."
    prefix: production
    force_path_style: false
```

**Cloudflare R2** (`region: auto`, endpoint `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`):

```yaml
storage:
  driver: s3
  signing_secret: "<keep-existing-secret>"
  s3:
    endpoint: https://<ACCOUNT_ID>.r2.cloudflarestorage.com
    region: auto
    bucket: campus-elgo-uploads
    access_key_id: "..."
    secret_access_key: "..."
    force_path_style: true
```

**Self-Hosted MinIO** (`force_path_style: true` required):

```yaml
storage:
  driver: s3
  signing_secret: "<keep-existing-secret>"
  s3:
    endpoint: https://s3.internal.campus.edu
    region: us-east-1
    bucket: elgo-uploads
    access_key_id: "..."
    secret_access_key: "..."
    force_path_style: true
```

> **Note:** Make sure the bucket CORS policy allows `GET` requests from your portal origin if browsers download presigned URLs via `fetch`, and ensure the server's clock is synchronized via NTP/chrony (SigV4 presigned URLs fail if clock skew exceeds 5 minutes).

---

## 7. Backup & Recovery

An installation consists of the PostgreSQL database, `elgo.yaml` with its secret keys, and the uploaded files. Back them up regularly, keep the copies on another machine, and try a restore from time to time. Redis holds nothing that needs a backup.

### `elgo-lms backup`

Run the commands as the user of the service, in the data directory:

```bash
sudo install -d -o elgo -g elgo -m 0700 /var/lib/elgo-lms/backups
read -rs ELGO_BACKUP_PASSPHRASE && export ELGO_BACKUP_PASSPHRASE   # at least 12 characters

cd /var/lib/elgo-lms
sudo -u elgo --preserve-env=ELGO_BACKUP_PASSPHRASE env ELGO_CONFIG_PATH=/var/lib/elgo-lms/elgo.yaml \
  elgo-lms backup --output "backups/elgo-$(date +%F).zip" \
  --config-mode encrypted --include-db-dump --include-local-storage
```

A daily backup with a `systemd` timer is in the [Quickstart](QUICKSTART.md#4-turn-on-backups).

On Windows, as administrator:

```powershell
cd C:\ProgramData\elgo-lms
$env:ELGO_CONFIG_PATH = 'C:\ProgramData\elgo-lms\elgo.yaml'
& 'C:\Program Files\elgo-lms\elgo-lms.exe' backup --output D:\backups\elgo.zip --include-db-dump --include-local-storage
```

| Option | Meaning |
| :--- | :--- |
| `--output <file.zip>` | Archive to create (required). An existing file is never overwritten |
| `--config <path>` | `elgo.yaml` to back up (default `ELGO_CONFIG_PATH`, then `elgo.yaml`) |
| `--config-mode redacted` | Default. Passwords and keys are replaced by `***REDACTED***` |
| `--config-mode encrypted` | AES-256-GCM with a key derived from the passphrase (Argon2id). Without the passphrase it cannot be read again |
| `--config-mode plain` | With all secrets in clear text |
| `--include-db-dump` | The content of the database. Needs a `pg_dump` at least as new as the server |
| `--include-local-storage` | The uploaded files, for local storage only |

**Without `--include-db-dump` and `--include-local-storage` the archive only describes the database (migration version and rows per table) and lists the stored files with their checksums. It is then no replacement for a backup of the data.** Files on S3 are only ever listed: use bucket versioning or replication there. Even a redacted archive with a dump holds personal data and password hashes, so protect every archive.

### `elgo-lms restore`

`restore` checks the whole archive first: every file has to be in the manifest with the right size and SHA-256 checksum. Without a target, or with `--dry-run`, it prints the plan and changes nothing.

```bash
elgo-lms restore --input elgo-2026-12-30.zip                  # check and show the content
```

To move an installation to a new server, install `elgo-lms` there without completing the web installer, stop the service, create an **empty** database, and restore. The database is the one of the configuration, or of `DATABASE_URL`:

```bash
sudo systemctl stop elgo-lms
cd /var/lib/elgo-lms
# 1. The configuration. Check the addresses and passwords in it afterwards.
sudo -u elgo --preserve-env=ELGO_BACKUP_PASSPHRASE elgo-lms restore --input /path/to/elgo.zip \
  --config-out /var/lib/elgo-lms/elgo.yaml
# 2. The database and the files.
sudo -u elgo env ELGO_CONFIG_PATH=/var/lib/elgo-lms/elgo.yaml elgo-lms restore --input /path/to/elgo.zip \
  --restore-db --restore-storage-dir /var/lib/elgo-lms/data/uploads
# 3. Migrations, if the program is newer than the backup.
sudo -u elgo env ELGO_CONFIG_PATH=/var/lib/elgo-lms/elgo.yaml elgo-lms migrate up
sudo systemctl start elgo-lms
```

- Existing files are only replaced with `--force`. A database that is not empty is always refused.
- After a **redacted** backup, enter the missing secrets in `elgo.yaml` before you start the server. With another `jwt.secret`, users have to sign in again, and the stored secrets of SMTP, Google, OIDC and LDAP have to be entered again.
- The checksums find damage, not forgery, and a dump is SQL that runs with the rights of the database user. **Only restore archives that you trust.**

### Backups With Other Tools

The three parts can also be backed up separately:

1. **PostgreSQL database:**

   ```bash
   sudo -u postgres pg_dump -Fc elgo_lms > "elgo_lms_$(date +%F).dump"
   ```

2. **Configuration & secret keys (`/var/lib/elgo-lms/elgo.yaml`):**
   `elgo.yaml` holds your `jwt.secret`, `storage.signing_secret`, and database/S3 credentials. Keep backups strictly encrypted and readable only by authorized operators (`chmod 0600`).

3. **Uploaded files:**
   - **Local storage:** archive `/var/lib/elgo-lms/data/uploads`:
     ```bash
     sudo tar -czf "elgo_uploads_$(date +%F).tar.gz" -C /var/lib/elgo-lms data/uploads
     ```
   - **S3 storage:** enable bucket versioning and lifecycle/cross-region replication at your storage provider.

*(Redis stores ephemeral cache, rate-limit counters, and realtime exam pub/sub signals—it does not require cold backups.)*

---

## 8. Upgrading `elgo-lms`

Make a backup first, then use the way you installed with: the new [setup program](#windows-setup-wizard), the new [package](#linux-packages-deb-and-rpm), [Docker Compose](#docker-compose), or the install script.

Run the **install script** again to update. It finds the existing `elgo.yaml`, keeps the configuration, the database server and the service, applies the migrations with the new program, and only then replaces the old one and restarts the service. If the migrations fail, the old program stays. Use the same `--bin-dir` and `--data-dir` as for the installation.

By hand:

1. Check your running version and read the release notes for the target version:

   ```bash
   /usr/local/bin/elgo-lms --version
   ```

2. Take a fresh PostgreSQL backup (`pg_dump`) and verify your `elgo.yaml` backup.

3. Download and verify the new release archive:

   ```bash
   VERSION="v2.0.0" # the release you are upgrading to
   ARCH="amd64"
   curl -fsSLO "https://github.com/librian1601/elgo-lms/releases/download/${VERSION}/elgo-lms_${VERSION}_linux_${ARCH}.tar.gz"
   curl -fsSLO "https://github.com/librian1601/elgo-lms/releases/download/${VERSION}/SHA256SUMS.txt"
   sha256sum -c --ignore-missing SHA256SUMS.txt
   tar -xzf "elgo-lms_${VERSION}_linux_${ARCH}.tar.gz"
   ```

4. Apply any new embedded SQL migrations before restarting the service using the built-in migration subcommand (under a PostgreSQL session lock):

   ```bash
   ./elgo-lms_${VERSION}_linux_${ARCH}/elgo-lms migrate up
   ./elgo-lms_${VERSION}_linux_${ARCH}/elgo-lms migrate status
   ```

   *(Alternatively, from a source checkout of the matching tag, you can run `goose -dir backend/sql/migrations postgres "$DATABASE_URL" up`.)*

5. Atomically replace the binary and restart the service:

   ```bash
   sudo install -o root -g root -m 0755 "elgo-lms_${VERSION}_linux_${ARCH}/elgo-lms" /usr/local/bin/elgo-lms.new
   sudo mv /usr/local/bin/elgo-lms.new /usr/local/bin/elgo-lms
   sudo systemctl restart elgo-lms
   ```

6. Verify the new version, logs, and health endpoint:

   ```bash
   /usr/local/bin/elgo-lms --version
   sudo journalctl -u elgo-lms -n 30 --no-pager
   curl -fsS https://lms.example.edu/api/v1/health
   ```

---

## 9. Multi-Node Load Balancing (Nginx & HAProxy)

When scaling horizontally across multiple application servers (for example during campus-wide exams), every node shares the same **PostgreSQL 16+**, **Redis 7+**, and **S3-compatible object storage** (`STORAGE_DRIVER=s3`).

```text
Internet (HTTPS :443)
   │
   ▼
[Load Balancer: Nginx / HAProxy]
   ├── Active/Passive readiness probes → GET /readyz (200 ready | 503 draining)
   ├── WebSocket upgrade (/api/v1/ws/*) → 3600s tunnel/read timeout, buffering off
   ▼
[elgo-lms Node 1]   [elgo-lms Node 2]   [elgo-lms Node N]
   │                       │                       │
   └───────────────────────┼───────────────────────┘
                           ▼
   [Shared PostgreSQL 16+] + [Shared Redis 7+] + [Shared S3 Object Storage]
```

### Bootstrap Workflow via Web Installer
1. Run the Web Installer (`/install`) on **Node 1** and select the **Load Balancer (Multi-Node)** profile in Step 2.
2. Provide your shared PostgreSQL, Redis, S3-compatible storage, and load balancer **Trusted Proxies** CIDRs, then complete installation.
3. Download the one-time `elgo.yaml` from the completion screen and copy it to `/var/lib/elgo-lms/elgo.yaml` on every additional node with strict permissions (`sudo install -o elgo -g elgo -m 0600 elgo.yaml /var/lib/elgo-lms/elgo.yaml`) before starting `elgo-lms` on those nodes. Every replica will then share identical `jwt.secret` and `storage.signing_secret` keys and boot straight into Live Mode.

### Mandatory Multi-Node Checklist
1. **Shared Object Storage (`STORAGE_DRIVER=s3`):** Local disk uploads (`STORAGE_DRIVER=local`) exist only on the node that received the upload. Configure AWS S3, Cloudflare R2, or MinIO before adding a second replica.
2. **Trusted Proxies (`TRUSTED_PROXIES`):** List your load balancer's private IP/CIDR on every node so rate limiters and structured access logs inspect real client IPs from `X-Forwarded-For`.
3. **Zero-Downtime Rolling Restarts (`DRAIN_DELAY`):** Set `DRAIN_DELAY=5s` (or longer than your load balancer's readiness probe failure window). When a node receives `SIGTERM`, `/readyz` immediately flips to `503 Service Unavailable` and its Redis cluster heartbeat updates to `draining`, allowing the load balancer to drain traffic cleanly before HTTP shutdown.
4. **Block Public `/metrics`:** Keep Prometheus scraping strictly on private networks (or set `METRICS_TOKEN`). Both example configs explicitly return `404` for external `/metrics` requests.

### Reference Templates
- **Nginx Upstream:** [`deploy/loadbalancer/nginx-upstream.conf`](../deploy/loadbalancer/nginx-upstream.conf) — `least_conn` upstream pool, `/api/v1/ws/` WebSocket upgrades (`3600s`), `X-Forwarded-For`/`X-Forwarded-Proto`, and passive failover on `502`/`503`.
- **HAProxy:** [`deploy/loadbalancer/haproxy.cfg`](../deploy/loadbalancer/haproxy.cfg) — active HTTP health checks polling `GET /readyz` (`expect status 200`), automatic draining removal, and separate `timeout tunnel 3600s` backend for `/api/v1/ws/`.

---

## 10. Kubernetes Production Deployment

`elgo-lms` ships a multi-stage non-root [`Dockerfile`](../Dockerfile) (embedding the compiled React SPA via `-tags embed_ui`) and production-ready manifests under [`deploy/k8s/`](../deploy/k8s/).

### Cloud-Native Runtime Capabilities
- **Environment-Only Live Mode:** Providing `DATABASE_URL`, `REDIS_URL` (or `REDIS_ADDR`), and `JWT_SECRET` via `ConfigMap`/`Secret` boots straight into Live Mode without needing or writing `elgo.yaml` (`readOnlyRootFilesystem: true`).
- **Dedicated Migration CLI (`AUTO_MIGRATE=false`):** Never let concurrently starting pods race schema migrations. Keep `AUTO_MIGRATE=false` in the `Deployment` and run `elgo-lms migrate up` once per release using [`deploy/k8s/migration-job.yaml`](../deploy/k8s/migration-job.yaml) (guarded by a PostgreSQL session lock).
- **Liveness vs. Readiness Probes:**
  - `GET /healthz` — lightweight liveness probe with **no** database or Redis pings (prevents cascading pod restarts during transient DB failovers).
  - `GET /readyz` — verifies PostgreSQL, Redis, and Storage connectivity, and immediately returns `503` once graceful draining begins.
- **Read-Only Cluster Visibility (`/admin/system`):** Each pod refreshes a lightweight Redis heartbeat (`elgo:cluster:nodes:<node_id>`, 30s TTL) populated from the Kubernetes Downward API (`POD_NAME`, `POD_NAMESPACE`). Administrators open **Site Administration → System → System Health (`/admin/system`)** to inspect live pod topology, per-namespace WebSocket counts (`quiz`, `forum`, `proctor`), and the automated **HA Readiness Checklist**—without granting the app `kubectl` or Kubernetes API credentials.

### Rollout Sequence

You can either customize [`deploy/k8s/configmap.example.yaml`](../deploy/k8s/configmap.example.yaml) and [`deploy/k8s/secret.example.yaml`](../deploy/k8s/secret.example.yaml) by hand, **or** run a temporary Setup Mode instance and select the **Kubernetes (Multi-Pod)** profile in the Web Installer (`/install`) to test connections, initialize PostgreSQL, and download ready-to-apply `configmap.yaml` and `secret.yaml` manifests (with `AUTO_MIGRATE="false"`, `TRUSTED_PROXIES`, `DRAIN_DELAY`, and fresh 256-bit `JWT_SECRET` + `STORAGE_SIGNING_SECRET` already populated). Keep `secret.yaml` out of Git—apply it directly or migrate its values into your cluster's secret manager.

```bash
# 1. Build the image from a checkout of the release tag and push it to your
#    registry (no prebuilt image is published). Then set the same image in
#    deploy/k8s/deployment.yaml and deploy/k8s/migration-job.yaml.
git checkout v2.0.0
docker build \
  --build-arg VERSION=v2.0.0 \
  --build-arg COMMIT="$(git rev-parse --short HEAD)" \
  --build-arg BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t registry.example.edu/elgo-lms:v2.0.0 .
docker push registry.example.edu/elgo-lms:v2.0.0

# 2. Create namespace, ConfigMap, and Secret (customize from *.example.yaml first)
cp deploy/k8s/configmap.example.yaml deploy/k8s/configmap.yaml   # then edit
cp deploy/k8s/secret.example.yaml deploy/k8s/secret.yaml         # then edit (ignored by Git)
kubectl apply -f deploy/k8s/namespace.yaml
kubectl apply -f deploy/k8s/configmap.yaml
kubectl apply -f deploy/k8s/secret.yaml

# 3. Run database migrations once before rolling out application pods
kubectl delete job -n elgo-lms elgo-lms-migrate --ignore-not-found
kubectl apply -f deploy/k8s/migration-job.yaml
kubectl -n elgo-lms wait --for=condition=complete job/elgo-lms-migrate --timeout=180s

# 4. Deploy application replicas, Service, WebSocket-enabled Ingress, and HPA
kubectl apply -f deploy/k8s/deployment.yaml
kubectl apply -f deploy/k8s/service.yaml
kubectl apply -f deploy/k8s/ingress.yaml
kubectl apply -f deploy/k8s/hpa.yaml

# 5. Verify zero-downtime rollout and live cluster readiness
kubectl -n elgo-lms rollout status deployment/elgo-lms
kubectl -n elgo-lms get pods,hpa,ingress
```

### Optional Prometheus Metrics
Set `METRICS_ENABLED=true` and configure `METRICS_TOKEN` in your `Secret` to expose `GET /metrics` in Prometheus text format (`0.0.4`), exporting Go runtime metrics, HTTP request counters/latency, active WebSocket connections per namespace (`quiz`, `forum`, `proctor`), worker status, and node readiness (`elgo_node_ready`).
