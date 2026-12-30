# Public demo that resets itself

A portal with sample data that anybody may try, such as `https://demo.example.edu`. Every six hours all data is deleted and created again.

**Not for a real portal.** The passwords below are public, and nothing that is entered lasts. For a real installation see the [deployment guide](../../docs/DEPLOYMENT.md).

## Accounts

| Role | User name | Password |
| :--- | :--- | :--- |
| Administrator | `admin` | `DemoAdmin#2026` |
| Teacher (may create courses) | `teacher` | `DemoTeacher#2026` |
| Student | `student` | `DemoStudent#2026` |

The home page of the demo shows them as well. The other sample students have random passwords, so nobody can sign in as them. To change an account, edit `ACCOUNTS` in [`seed-demo.mjs`](seed-demo.mjs) and this table.

**Sample data:** *Introduction to Data Literacy* with reading pages, a forum, an assignment with submissions, a practice quiz with results and a midterm exam that some students are taking; *Digital Safety Essentials* with issued certificates; news, agenda, an academic term and a home page made with the Homepage Builder.

## Start it

You need a server of its own with Docker and **Docker Compose 2.34 or newer** (`docker compose version`), ports 80 and 443 open, about 4 GB of memory, and a host name that points to it.

```bash
git clone https://github.com/librian1601/elgo-lms.git
cd elgo-lms && git checkout v2.0.0
cd deploy/demo
cp .env.example .env
sed -i "s/^DEMO_DB_PASSWORD=.*/DEMO_DB_PASSWORD=$(openssl rand -hex 32)/; s/^DEMO_JWT_SECRET=.*/DEMO_JWT_SECRET=$(openssl rand -hex 32)/" .env
nano .env                                   # set DEMO_DOMAIN
docker compose -f docker-compose.demo.yml up -d --build
docker compose -f docker-compose.demo.yml logs -f reset   # "the demo is ready"
```

To try it on your own computer, set `DEMO_DOMAIN=localhost` and open `https://localhost`. The browser warns about the certificate, which Caddy made itself.

| Task | Command (each after `docker compose -f docker-compose.demo.yml`) |
| :--- | :--- |
| Reset now | `restart reset` |
| Look at the log | `logs -f app reset` |
| Update after `git pull` | `up -d --build` |
| Remove everything | `down --volumes` |

## How a reset works

The service `reset` runs [`reset-demo.sh`](reset-demo.sh) when it starts, and then every `DEMO_RESET_INTERVAL` seconds (default 21600, at least 600):

1. It tells [`run-app.sh`](run-app.sh) to stop the public server. Visitors see a page that says so, and that reloads by itself.
2. It deletes the database, the uploads and everything in Redis, and applies the migrations.
3. It starts the program on a port that only it can reach, installs the portal through the web installer's API, and creates the sample data through the REST API.
4. The public server starts again. In a test on a laptop, all of this took about five seconds.

If a step fails, the demo stays closed, the container starts again and tries from the beginning.

### It cannot hit a real portal

`reset-demo.sh` stops before it changes anything, unless **all** of this is true:

- `ELGO_DEMO_RESET_CONFIRM` is exactly `yes`.
- The name of the database ends in `_demo`.
- There is no `elgo.yaml` of a normal installation in the data folder.
- The upload folder and the Redis database were empty when the script first used them. It notes this in the file `uploads.demo`.

## Safety

- **No way out.** The server, the database and the reset are on an internal Docker network without access to the internet. Whatever a visitor enters under *Email (SMTP)* or *Authentication*, no mail is sent and no other host is reached. Only Caddy is connected to the outside. Do not add another network to `app`.
- **Rate limits** are stricter than usual: 10 sign-in attempts per minute for each address and user name.
- **Limits for each container** on memory, processes and log size. The containers of the program run without root rights and with a read-only file system.
- **Use a host name and a server of its own.** Visitors are administrators there and may upload files. Do not use a name below a domain whose cookies matter, and keep nothing else on the machine.
- **Search engines** are asked not to list the demo (`X-Robots-Tag`).

What remains: until the next reset, visitors see what others enter, and one of them can change a password or upload something unwanted. Look at the demo now and then, reset it when needed, and choose a shorter interval if it is misused. Uploads are not limited in total, so watch the disk space.

## Without Docker

`reset-demo.sh` also runs directly on a machine with `bash`, `psql`, Node.js 22, PostgreSQL and Redis, for example from cron. It then only prepares the data: stop the server before, and start it afterwards. [`scripts/capture-screenshots.mjs`](../../scripts/capture-screenshots.mjs) uses it like this:

```bash
ELGO_DEMO_RESET_CONFIRM=yes \
DATABASE_URL="postgres://postgres@127.0.0.1:5432/elgo_try_demo?sslmode=disable" \
REDIS_ADDR=127.0.0.1:6379 REDIS_DB=9 \
STORAGE_LOCAL_DIR="$HOME/elgo-demo/data/uploads" \
DEMO_APP_URL=http://localhost:8080 ELGO_BIN=./bin/elgo-lms \
deploy/demo/reset-demo.sh
```
