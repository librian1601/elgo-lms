# LOADTEST_M4.md — Exam engine load test

The realtime exam engine (introduced in v0.4.0) was load-tested with 1,000 students who start, autosave and submit the same quiz at the same moment. It passed: every attempt was graded correctly and no answer was lost. One bottleneck was found and fixed with migration `00008`.

| Criterion (1,000 students, 10 questions) | Result |
|---|---|
| Attempts started / submitted / `graded` | 1000 / 1000 / 1000 |
| Attempts stuck in `in_progress` | 0 |
| HTTP 5xx, timeouts, transport errors | 0 |
| Deadlocks (`40P01`), pool exhaustion (`53300`) | 0 |
| Lost answers (stored seq below the last one sent, or payload differs) | 0 of 10,000 |
| Wrong auto-grades / wrong attempt scores | 0 / 0 |
| Duplicate or out-of-order autosaves that overwrote a newer answer | 0 of 18,182 |
| WebSocket students who received `exam.force_submit` | 500 / 500 |

All 15 runs on 2026-12-09 met these criteria: 14 with 1,000 students and 1 with 3,000. The first run still printed `FAIL`: the log scanner matched `53300` inside a timestamp. The scanner now reads only WARN/ERROR lines and matches `SQLSTATE 53300`.

---

## 1. Running it

```bash
make loadtest-exam                                   # 1,000 students, the defaults below
make loadtest-exam LOADTEST_ARGS="-students=3000 -session-history=24 -seed-timeout=10m"
make loadtest-exam LOADTEST_ARGS="-pool-max-conns=16 -report-json=/tmp/run.json"
```

**Prerequisites:**

- PostgreSQL and Redis are running locally (for example via DBngin, Homebrew or native packages).
- `goose` is in `PATH`.
- `backend/.env` (or the repo-root `.env`) has `DATABASE_URL` and `REDIS_*`. The role in `DATABASE_URL` must be allowed to `CREATE DATABASE`.

The runner prints progress, a report table and `RESULT: PASS|FAIL`. It exits with `0` only when every check passed.

### Isolation guarantees

Load-test data never touches `elgo_lms_dev`. The runner enforces this in code (`cmd/loadtest-exam/environment.go`):

- **Throwaway database.** The run uses its own database, `elgo_lms_loadtest` by default, on the server in `DATABASE_URL`.
  - The name must end in `_loadtest`.
  - It may not equal the database of `DATABASE_URL` or `TEST_DATABASE_URL`.
  - The runner drops any leftover database with that name, creates it fresh, migrates it with goose, and drops it again at the end, even after Ctrl-C.
- **Separate Redis database.** `-redis-db` defaults to `15`. It must differ from `REDIS_DB`.
  - The runner refuses to start if that database holds keys the server did not write.
  - It removes all of its own keys at the end.
- **Its own server process.** The runner builds `cmd/server` and runs that binary with a from-scratch environment:
  - `APP_ENV=production` (JSON, WARN-level logs) on `127.0.0.1:18085`.
  - A random `JWT_SECRET`.
  - Its working directory is a temp dir with no `.env`.
  - `-base-url` must be a loopback address. The runner never aims at another host.
- **Self-check at the end.** The report's `cleanup:` line comes from re-checking that the database is gone and the Redis database is empty. If either is not, the run FAILs.
- **`-keep`** keeps the database, the Redis keys and the server logs for inspection. Drop the database by hand afterwards.

### Flags

| Flag | Default | Meaning |
|---|---|---|
| `-students` | 1000 | Concurrent students. |
| `-questions` | 10 | Questions per quiz, cycling `mcq`, `multi_select`, `true_false`, `short_answer` (max 100). |
| `-ws-ratio` | 0.5 | Share of students who autosave over the exam WebSocket. The rest use HTTP. |
| `-waves` | 3 | Autosave waves before the replay phase (≥ 2). |
| `-timeout` | 2m | Budget for the measured phases. |
| `-seed-timeout` | 5m | Budget for seeding (users, enrolments, logins). |
| `-request-timeout` | 30s | Timeout for one request or one autosave ack. |
| `-session-history` | 96 | Refresh-token rotations per student before the exam. 96 is one day of 15-minute access tokens; `0` gives fresh sessions. |
| `-pool-max-conns` | 0 | Server pgxpool size, sent as `pool_max_conns` in its `DATABASE_URL`. `0` keeps the server default, `max(4, CPUs)`. |
| `-base-url` | `http://127.0.0.1:18085` | Loopback address the server under test listens on. |
| `-db-name` / `-maintenance-db` | `elgo_lms_loadtest` / `postgres` | Throwaway database, and the database used to create and drop it. |
| `-redis-db` | 15 | Redis database for the run. |
| `-seed-concurrency` | 32 | Parallel requests while seeding. |
| `-sample-interval` | 100ms | How often connections and server memory are sampled. |
| `-report-json` | — | Also write the full report as JSON. |
| `-keep` | false | Keep the database, Redis keys and logs. |

---

## 2. What the scenario does

All traffic is real HTTP and real WebSocket traffic (`coder/websocket`) to the production binary. No k6 is involved.

1. **Seeding (not measured).** A server process is started for seeding.
   - It creates an admin, then one category, course, section and quiz with *N* questions. The quiz has one attempt, a 60-minute limit and shuffling on.
   - It creates the students, enrols them, logs them in, and rotates each refresh token `-session-history` times.
   - The seeding server is then stopped and a **fresh server process** starts for the exam. This keeps Argon2id login memory and CPU, and seed-time table statistics, out of the measurement.
2. **Lobby.** Every student opens the quiz (`GET /api/v1/quizzes/{id}`). This also opens the 1,000 keep-alive connections, so the storms below measure the server, not TCP handshakes. macOS has `somaxconn=128`.
3. **Start storm.** Every goroutine waits at a barrier, then all call `POST /api/v1/quizzes/{id}/attempts` at once.
4. **WebSocket connect.** WebSocket students get a ticket, dial `/ws` with the `elgo.v1` and `elgo.ticket.*` subprotocols, and wait for `connected`.
5. **Autosave waves.** In each wave every student saves every question at once with increasing `seq`:
   - HTTP students send one `PUT /api/v1/quiz-attempts/{id}/responses` batch.
   - WebSocket students send one `autosave` per question and wait for each `autosave.ack`.
   - Every ack or response must report the seq just sent.
6. **Replay.** Every student re-sends an *older* draft (out of order) and a *duplicate* of the final answer, over both transports. Each must be acknowledged without overwriting the stored answer.
7. **Submit storm.** All students call `POST /api/v1/quiz-attempts/{id}/submit` at once. Each response must be `graded` with the exact expected score. WebSocket students must also receive `exam.force_submit`.
8. **Verify with direct SQL** on the throwaway database (`verify.go`):
   - Every student has exactly one attempt, it is `graded` and was submitted by the student.
   - Each stored response has the highest seq sent and exactly the final payload, so there are no lost and no phantom answers.
   - Each response's `is_correct` and `points_awarded`, and each attempt's score, match an **independent oracle** (`plan.go`). The oracle grades a known mix of answers: correct, wrong, blank, partial-credit multi-select, and short answers with case and space noise.

Metrics:

- Latency (min/p50/p95/p99/max), request counts and outcome classes (2xx/4xx/5xx/timeout/transport) per phase.
- Postgres: deltas of `pg_stat_database` and `pg_stat_user_tables` for deadlocks, commits, rollbacks and per-table scans/updates/HOT, plus MultiXact usage via `mxid_age(datminmxid)`.
- Sampled peaks: Postgres connections, active backends and lock waits from `pg_stat_activity`, Redis clients, server RSS.
- A scan of the server log for `ERROR` lines, `SQLSTATE 40P01` and pool exhaustion.

---

## 3. Test environment

| | |
|---|---|
| Host | MacBook Air, Apple M2 (4 performance + 4 efficiency cores), 16 GB, fanless. Load generator, server, Postgres and Redis share it. |
| Software | Go 1.27.4, PostgreSQL 18.4, Redis 8.8.0 (DBngin), loopback TCP |
| Server | `APP_ENV=production`, default pgxpool `max(4, CPUs)` = 8 connections, `GOMAXPROCS` = 8 |

Because everything shares one fanless machine, results vary 10–30% from run to run with heat. Compare **medians of at least 3 runs**, never single runs.

---

## 4. Results — 1,000-student acceptance run

`make loadtest-exam` with the defaults: 500 WebSocket and 500 HTTP students, 10 questions, 3 waves, `-session-history=96`, migration 00008 applied. This was the last run of the day, on a host already hot from the 3,000-student run.

| Phase | Requests | 2xx | 5xx | Timeouts | p50 ms | p95 ms | p99 ms | max ms | req/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| lobby | 1,000 | 1,000 | 0 | 0 | 651 | 667 | 674 | 677 | 1,476 |
| **start** | 1,000 | 1,000 | 0 | 0 | 367 | 431 | 445 | 448 | 2,225 |
| ws_ticket | 500 | 500 | 0 | 0 | 103 | 118 | 119 | 121 | 4,135 |
| ws_connect | 500 | 500 | 0 | 0 | 19 | 23 | 23 | 24 | 6,017 |
| **autosave_http** (batch of 10) | 3,000 | 3,000 | 0 | 0 | 126 | 247 | 251 | 263 | 1,352 |
| **autosave_ws** (one answer) | 18,184 | 18,184 | 0 | 0 | 39 | 133 | 170 | 191 | 8,674 |
| **submit** | 1,000 | 1,000 | 0 | 0 | 483 | 501 | 503 | 510 | 1,961 |

- **Totals:** 24,184 measured requests in 4.0 s. 0 × 4xx, 0 × 5xx, 0 timeouts, 0 transport errors.
- **Postgres:** 0 deadlocks, 0 conflicts, 0 temp bytes, 1 rollback.
- **Peaks:**
  - Server Postgres connections: 8 of 8. Active backends: ≤ 3. Lock waits: 0.
  - Redis clients: 84.
  - **Exam-server RSS: 178 MiB** (166 MiB during the submit storm).
- **Integrity:**
  - 1000/1000 graded, 10,000/10,000 responses.
  - 0 lost, 0 phantom, 0 wrong grades, 0 wrong scores.
  - 18,182 replays sent, 0 applied.
  - `quiz_responses`: 28,182 updates, 90% HOT.
- **Server log:** 0 `ERROR` lines and 977 `WARN` lines (`rbac cache unavailable, using the database`). See §7, item 1.

---

## 5. Where the time goes

During the measured phases the host CPU was saturated: `top` showed about 45% user, 52% system and 3% idle.

- **CPU split** (sampled per process, pool 8): server 3.0–3.6 cores, Postgres 1.6–2.2 cores, load generator 0.3–0.9 cores. The rest was kernel time for loopback TCP.
- **Server CPU profile** (pprof, 3 s during autosave and submit):
  - 60% `syscall` (socket I/O); `net.(*netFD).Write` alone was 37% cumulative.
  - 21% Go scheduler.
  - Application code, including the quiz queries, `IsSessionActive` and pgx decoding, was **under 10%**.
- **No database contention.** Across all runs, one sample caught a single backend waiting on a lock; every other sample showed 0. Active backends peaked at 3–4 of 8. No request waited on the pool.

**Conclusion:** on this host the limit is shared CPU and syscalls, not Postgres locks, indexes or pgxpool. The one database cost that grew with realistic data was the per-request session check (§6.2).

## 6. Tuning

### 6.1 pgxpool size — measured, default kept

Single runs with `-session-history=0`:

| `pool_max_conns` | Measured phases | start p50 | autosave_http p50 | autosave_ws p95 | submit p50 | PG conns peak | Lock waits | MultiXacts |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 8 (default) | 3.53–3.76 s | 306–325 ms | 119–134 ms | 136 ms | 420–464 ms | 8 | 0 | 3.8k–4.3k |
| 16 | 3.27 s | 304 ms | 112 ms | 117 ms | 363 ms | 17 | 0 | 4.4k |
| 32 | 3.19 s | 296 ms | 113 ms | 104 ms | 371 ms | 32 | 0 | 5.4k |

Doubling the pool saved about 8% of total time; 32 connections added almost nothing beyond 16. The pool was not saturated at 8 (≤ 4 active backends, 0 waits). A bigger pool here mostly moves CPU from the Go server to Postgres backends on the same cores.

**Decision:** keep the default in code.

**Production recommendation** (Postgres on its own host): set `pool_max_conns` explicitly in `DATABASE_URL`. Re-measure on the target hardware with `make loadtest-exam LOADTEST_ARGS="-pool-max-conns=N"`. Keep the total across app instances below the Postgres `max_connections` budget.

### 6.2 `IsSessionActive` partial index — migration `00008` (applied)

**Problem.** Every authenticated HTTP request runs `IsSessionActive`. It checks `family_id = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > now()`.

- With fresh sessions (one token per family) this is free, so the first runs could not see it.
- With realistic history, each family holds about 97 rotated tokens. A day of 15-minute refreshes leaves 96 revoked tokens plus 1 live one.
- Postgres then `BitmapAnd`s `idx_refresh_tokens_family_id` with `idx_refresh_tokens_user_id` and filters out 96 revoked rows. That reads **97 heap blocks** per request.
- `-session-history` (default 96) exists so the load test models this.

**Fix.** Migration `backend/sql/migrations/00008_refresh_tokens_active_family_index.sql` replaces `idx_refresh_tokens_family_id` with a partial index:

```sql
CREATE INDEX CONCURRENTLY idx_refresh_tokens_family_active
    ON refresh_tokens (family_id) WHERE revoked_at IS NULL;
```

- Every query on `family_id` also requires `revoked_at IS NULL`, so the full index was not needed.
- It uses `-- +goose NO TRANSACTION` with `CONCURRENTLY`, so applying it does not block logins.
- Up, down and up were tested on a scratch database.
- It is applied to `elgo_lms_dev` and `elgo_lms_test` (goose version 8).
- `make gen` produced no diff.

**Query benchmark.** 2,000 users × 6 session families × 97 tokens = 1.16 M rows. Measured with `pgbench -M prepared -c 8 -T 15` on the exact query:

| | Plan | Buffers | Latency | TPS |
|---|---|---:|---:|---:|
| Before | BitmapAnd of 2 indexes → 97 heap blocks, 96 rows filtered | 106 | 0.538 ms | 14,860 |
| After | Index Scan on `idx_refresh_tokens_family_active` | 6 | 0.070 ms | 113,958 (**7.7×**) |

The new index is 80 kB, against 11 MB for the full `family_id` index it replaces.

**End-to-end** (1,000 students, `-session-history=96`, pool 8). Medians of 3 runs each:

| Phase | Before p50 / p95 | After p50 / p95 | Throughput |
|---|---:|---:|---:|
| lobby | 423 / 438 ms | 361 / 378 ms | 2,213 → 2,609 req/s (**+18%**) |
| start | 397 / 506 ms | 354 / 408 ms | 1,946 → 2,409 req/s (**+24%**) |
| ws_ticket | 127 / 142 ms | 119 / 131 ms | +6% |
| autosave_http | 143 / 235 ms | 127 / 228 ms | +12% |
| autosave_ws | 42 / 141 ms | 39 / 136 ms | +12% (no session check; indirect effect of less CPU) |
| submit | 431 / 457 ms | 450 / 473 ms | −3% (within noise) |
| all measured phases | 3.95 s | 3.58 s | −9% |

`refresh_tokens` index scans per run halved from 13,040 to 6,540, because each check now uses one index probe instead of two.

**Trade-off.** Revoking a token changes `revoked_at`, which is in the index predicate, so revokes are no longer HOT updates. Revokes happen once per refresh or logout, against one session check per request, so this is acceptable.

### 6.3 Inspected and left unchanged

| Area | Finding |
|---|---|
| `quiz_responses` upsert (`WHERE EXCLUDED.seq > seq`) | Index scans only; 90% HOT updates; no lock waits sampled while 1,000 attempts wrote at once. |
| `quiz_attempts` | Index scans only. 1 insert and 1 update per attempt. Updates are not HOT because the `status` column they change is indexed, which is expected. |
| `questions` | 40 sequential scans of a 10-row table; the planner is right to prefer them. |
| StartAttempt locking | The advisory lock plus `FOR SHARE` on the quiz and questions caused no deadlocks and no measurable lock waits. Its side effect is MultiXacts (§7, item 2). |

---

## 7. Headroom and follow-ups

**3,000 students** (`-students=3000 -session-history=24`, pool 8). Passed with 0 5xx, 0 timeouts, 0 deadlocks, 3000/3000 graded, 0 lost of 30,000 answers, 0/54,546 replays applied and 1,500/1,500 `force_submit`.

- Measured phases took 21.0 s for 72,548 requests.
- p50 / max: start 1,767 / 2,144 ms, submit 2,528 / 2,718 ms, WebSocket autosave 225 / 1,092 ms.
- Exam-server RSS peaked at 421 MiB.
- 3× the students gave 5× the time. This is queueing on the saturated host, still with 0 lock waits.

The items below are **not fixed**; they were outside the scope of this load test and remain open follow-ups.

1. **RBAC cache falls back to Postgres when the host is saturated.**
   - `platform/rbac` gives each Redis read 250 ms (`cacheTimeout`, `internal/platform/rbac/checker.go:20`), then reads scopes from Postgres and logs a WARN.
   - Warnings: 0 in 13 of the 14 1,000-student runs; 977 in the final run on a thermally throttled host; 11,458 in the 3,000-student run.
   - The behaviour is correct: no errors and identical results. But each fallback adds a database query at the moment the system is busiest, and the WARN flood is noisy.
   - Candidates:
     - Rate-limit or sample the warning.
     - Expose a fallback counter metric.
     - Revisit the timeout and the go-redis pool size together, against a real deployment.
2. **MultiXacts from `FOR SHARE`.** About 4.3k MultiXact IDs per 1,000 concurrent starts, because many transactions share locks on the same quiz and question rows. This is harmless at this rate. Watch `mxid_age(datminmxid)` and `pg_multixact` growth if exams with tens of thousands of students become routine.
3. **Pool sizing for production.** See §6.1. The right `pool_max_conns` depends on whether Postgres has its own cores; measure on the target hardware.
4. **Redis Pub/Sub is global across Redis database indexes.**
   - The load test's realtime messages share channel space with any other server on the same Redis instance, even with `-redis-db=15`.
   - Channel names carry quiz and attempt UUIDs, so they cannot collide in practice, and the load-test keys stay isolated.
5. **Measure production numbers on server hardware.** On this laptop the load generator and kernel networking compete with the server for CPU. Latency figures here are upper bounds; the integrity results are the part that carries over.

---

## 8. Clean-up check after a run

```bash
psql "$DATABASE_URL" -Atc "SELECT datname FROM pg_database WHERE datname LIKE '%loadtest%'"   # expect no rows
redis-cli -n 15 DBSIZE                                                                           # expect 0
pgrep -fl 'elgo-server|loadtest-exam'                                                            # expect nothing
```

After the load-test runs, all three checks were clean. The row counts in `elgo_lms_dev` were unchanged from before the work (1 user, 10 refresh tokens, 1 role assignment, no courses, quizzes or attempts).
