# Security Policy

`elgo-lms` stores student records, grades and exam answers, so security reports get priority. Thank you for disclosing responsibly.

## Supported versions

Security fixes are released for the latest minor version. Upgrade to the newest patch release before reporting, if you can.

| Version | Supported |
| :--- | :--- |
| 2.x | Yes |
| < 2.0 | No |

## Reporting a vulnerability

**Do not open a public issue, discussion or pull request for a vulnerability.**

Report it privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability** ([private vulnerability reporting](https://github.com/librian1601/elgo-lms/security/advisories/new)).

Please include:

- the affected version (`elgo-lms --version`), how it was installed (Windows setup, `.deb`, `.rpm`, install script, Docker), and the deployment profile (Standalone, Load Balancer or Kubernetes);
- the component or endpoint involved, for example `POST /api/v1/...`, the exam WebSocket, or the web installer;
- steps to reproduce or a minimal proof of concept, and the impact you observed;
- whether the issue is already public or known to others.

### What to expect

| Step | Target |
| :--- | :--- |
| Acknowledgement of your report | within 5 business days |
| Initial assessment and severity | within 10 business days |
| Fix or mitigation for confirmed high or critical issues | as fast as practical, normally within 30 days |

We will keep you informed, agree on a disclosure date with you, and credit you in the release notes and the GitHub security advisory unless you prefer to stay anonymous.

### Safe harbor

We will not pursue legal action against good-faith research that:

- tests only installations you own or are authorized to test;
- avoids privacy violations, data destruction and service degradation, and does not access, keep or share other people's data beyond what is needed to show the issue;
- gives us reasonable time to fix the issue before any public disclosure.

### Out of scope

- Vulnerabilities in third-party services or dependencies with no demonstrated impact on `elgo-lms` (report those upstream).
- Findings that require a compromised server, database, Redis instance or administrator account.
- Missing hardening on a deployment that ignores [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md), such as serving without TLS or exposing PostgreSQL, Redis or `/metrics` to the internet.
- Denial of service through traffic volume, and reports from automated scanners without a working exploit.

## Security design summary

### Authentication and sessions
- Passwords hashed with **Argon2id** (19 MiB memory, 2 passes) with per-password random salts.
- Short-lived JWT access tokens kept in memory only; refresh tokens rotate on every use, live in an `HttpOnly` cookie, and a reused token revokes its whole token family.
- **Cross-site requests (CSRF):** the API accepts only the access token in the `Authorization` header, which another site cannot send. The refresh cookie is `HttpOnly`, `Secure` in production, limited to the authentication paths and `SameSite=Lax`, so browsers leave it out of cross-site `POST` requests. CORS allows a single origin. There is therefore no separate CSRF token.
- Sign-in with Google, OIDC and CAS uses single-use `state` values that are bound to the browser by a cookie; OIDC and Google also use PKCE.
- Secrets of SMTP, Google, OIDC and LDAP are stored encrypted (AES-256-GCM) and are never shown again.
- Rate limits in Redis on login, password change, enrolment keys, attendance PINs, forum posting and user search.
- Optional forced password change, enforced by both the API and the interface.

### Authorization
- **Context-based RBAC** (`System → Category → Course → Activity`) with capability checks at the narrowest context, cached in Redis with a PostgreSQL fallback.
- **Default-deny routing**: every API route requires authentication unless explicitly listed as public; a test checks every protected route.
- WebSocket connections use single-use tickets, and connection quotas are kept separately for exams, forums and proctoring.

### Content and file handling
- HTML is sanitized twice: on write with an allowlist (bluemonday) and on render (DOMPurify). Inline images are allowed only from the application's own course-media path.
- Uploaded images are checked by their magic bytes (PNG, JPEG and WebP only; SVG refused) and **EXIF/GPS metadata is stripped** before storage.
- Downloads use short-lived HMAC-signed URLs (local storage) or SigV4 presigned URLs (S3).
- **Question imports**: XML with `DOCTYPE` or `ENTITY` declarations is rejected (XXE and entity-expansion protection); ZIP archives are checked for path traversal, symlinks and compression ratio (ZIP bomb protection); size and item limits apply.
- **SCORM, H5P and IMS packages** are untrusted code. Their pages run in an `iframe` whose `Content-Security-Policy: sandbox` gives them an origin of their own, so they cannot read the session or the page around them. `connect-src` stops them from calling other addresses, with a narrow exception for the package's own files. The ZIP checks above apply to packages as well.
- **Content Security Policy of the web interface:** `frame-src` limits frames to the portal itself and the two video players of the Homepage Builder. Other directives are not set yet; protection against injected scripts rests on the sanitizing described above. Operators can add a stricter policy in their reverse proxy after testing it.
- CSV exports neutralize spreadsheet formula injection.

### Audit
- Changes to roles, accounts, grades, exams, settings and certificates are recorded in `audit_logs`, without passwords or secrets. A database trigger refuses to change or delete entries. This protects against the application and its users, not against somebody who controls the database server.

### Network and deployment
- **`TRUSTED_PROXIES`**: `X-Forwarded-For` and `X-Real-IP` are ignored unless the request comes from a listed proxy, so clients cannot spoof their IP to rate limits or logs.
- The web installer requires a one-time setup token and writes `elgo.yaml` with mode `0600`. Cluster artifacts (configuration and Kubernetes secrets) are sent with `Cache-Control: no-store` and are not logged.
- The server refuses to start with a `JWT_SECRET` shorter than 32 characters, and production mode also refuses the example value from `.env.example`.
- The container image runs as a non-root user and works with a read-only root filesystem; the systemd unit ships with sandboxing options. `/metrics` is off by default and can require a bearer token (`METRICS_TOKEN`).

## Hardening checklist for operators

1. Serve `elgo-lms` only over HTTPS, and complete the web installer over HTTPS.
2. Set `TRUSTED_PROXIES` to exactly your reverse proxy or load balancer addresses.
3. Keep PostgreSQL and Redis on private networks with passwords, and TLS where they cross hosts.
4. Protect `elgo.yaml` and Kubernetes `Secret`s like passwords; never commit them to Git.
5. Block `/metrics` at the edge or set `METRICS_TOKEN`.
6. Back up the database, `elgo.yaml` and uploads, and test restores.
7. Watch the repository's releases and security advisories, and upgrade promptly.
