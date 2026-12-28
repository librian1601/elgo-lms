#!/usr/bin/env node
/**
 * End-to-end test orchestrator for `make test-e2e`.
 *
 * Lifecycle:
 *   1. Ensure ./bin/elgo-lms exists (build via `make build-release` unless SKIP_BUILD=1).
 *   2. Create a clean isolated PostgreSQL database (`elgo_lms_e2e`) and flush Redis DB 14.
 *   3. Apply all goose migrations and seed the initial system_admin via cmd/seed-admin.
 *   4. Start ./bin/elgo-lms on 127.0.0.1:18090 in env-only Live Mode, redirecting stdout/stderr
 *      directly to a regular log file descriptor (never a 64 KiB OS pipe) so logging can never
 *      deadlock HTTP handlers.
 *   5. Wait for both /healthz and /readyz to answer 200 OK.
 *   6. Run Playwright asynchronously (keeping the Node event loop responsive for signals).
 *   7. Always stop the server cleanly, print server log tail on failure (after exit, on the
 *      same stream to avoid stdout/stderr interleaving), remove temp dir, flush Redis DB 14,
 *      and drop `elgo_lms_e2e`.
 */

import { spawn, spawnSync } from 'node:child_process'
import { closeSync, existsSync, mkdtempSync, openSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'

const REPO_ROOT = path.resolve(import.meta.dirname, '../..')
const BACKEND_DIR = path.join(REPO_ROOT, 'backend')
const FRONTEND_DIR = path.join(REPO_ROOT, 'frontend')
const BIN_PATH = path.join(REPO_ROOT, 'bin', 'elgo-lms')

const E2E_PORT = process.env['E2E_PORT'] || '18090'
const BASE_URL = `http://127.0.0.1:${E2E_PORT}`
const ADMIN_EMAIL = process.env['E2E_ADMIN_EMAIL'] || 'e2e-admin@elgo.local'
const ADMIN_USERNAME = process.env['E2E_ADMIN_USERNAME'] || 'e2eadmin'
const ADMIN_PASSWORD = process.env['E2E_ADMIN_PASSWORD'] || 'E2eAdminPass!2026'
const E2E_JWT_SECRET =
  process.env['E2E_JWT_SECRET'] || 'e2e-only-jwt-secret-minimum-32-chars-2026'

const READY_TIMEOUT_MS = 30_000
const POLL_INTERVAL_MS = 250

function runChecked(command, args, opts = {}) {
  const result = spawnSync(command, args, {
    stdio: 'inherit',
    ...opts,
  })
  if (result.error) {
    throw result.error
  }
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} exited with code ${result.status ?? 'null'}`)
  }
}

function captureChecked(command, args, opts = {}) {
  const result = spawnSync(command, args, {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'inherit'],
    ...opts,
  })
  if (result.error) {
    throw result.error
  }
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} exited with code ${result.status ?? 'null'}`)
  }
  return result.stdout.trim()
}

function runAsync(command, args, opts = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {
      stdio: 'inherit',
      ...opts,
    })
    child.once('error', reject)
    child.once('exit', (code, signal) => {
      resolve({ code, signal })
    })
  })
}

function splitShellArgs(raw) {
  if (!raw || raw.trim() === '') {
    return []
  }
  return raw
    .trim()
    .split(/\s+/)
    .filter((token) => token.length > 0)
}

function withLoopbackNoProxy(existing) {
  const entries = (existing || '')
    .split(',')
    .map((entry) => entry.trim())
    .filter((entry) => entry.length > 0)
  for (const host of ['127.0.0.1', 'localhost']) {
    if (!entries.includes(host)) {
      entries.push(host)
    }
  }
  return entries.join(',')
}

async function waitForServer(child, logPath) {
  const deadline = Date.now() + READY_TIMEOUT_MS
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`elgo-lms exited early with code ${child.exitCode} (see ${logPath})`)
    }
    try {
      const [health, ready] = await Promise.all([
        fetch(`${BASE_URL}/healthz`),
        fetch(`${BASE_URL}/readyz`),
      ])
      if (health.status === 200 && ready.status === 200) {
        return
      }
    } catch {
      // Server not accepting connections yet.
    }
    await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL_MS))
  }
  throw new Error(`Timed out after ${READY_TIMEOUT_MS}ms waiting for ${BASE_URL}/readyz`)
}

async function stopServer(child) {
  if (!child || child.exitCode !== null) {
    return
  }
  const exited = new Promise((resolve) => {
    child.once('exit', () => resolve())
  })
  child.kill('SIGTERM')
  const forceTimer = setTimeout(() => {
    if (child.exitCode === null) {
      child.kill('SIGKILL')
    }
  }, 5_000)
  await exited
  clearTimeout(forceTimer)
}

function printLogTail(logPath) {
  if (!existsSync(logPath)) {
    return
  }
  const lines = readFileSync(logPath, 'utf8').split(/\r?\n/)
  const tail = lines.slice(-120).join('\n')
  console.log('\n--- elgo-lms E2E server log (tail) ---')
  console.log(tail)
  console.log('--- end server log ---\n')
}

async function main() {
  const skipBuild = process.env['SKIP_BUILD'] === '1'
  if (!skipBuild || !existsSync(BIN_PATH)) {
    console.log('[e2e] Building release binary with embedded UI...')
    runChecked('make', ['build-release'], { cwd: REPO_ROOT })
  } else {
    console.log(`[e2e] Reusing existing release binary at ${BIN_PATH} (SKIP_BUILD=1)`)
  }

  const rawEnvJson = captureChecked('go', ['run', './cmd/e2e-env', '-action=print-env'], {
    cwd: BACKEND_DIR,
  })
  const envInfo = JSON.parse(rawEnvJson)

  const tempDir = mkdtempSync(path.join(tmpdir(), 'elgo-lms-e2e-'))
  const uploadsDir = path.join(tempDir, 'uploads')
  const serverLogPath = path.join(tempDir, 'server.log')
  const isolatedConfigPath = path.join(tempDir, 'nonexistent-elgo.yaml')

  const runtimeEnv = {
    ...process.env,
    APP_ENV: 'development',
    APP_PORT: E2E_PORT,
    FRONTEND_ORIGIN: BASE_URL,
    API_ORIGIN: BASE_URL,
    APP_URL: '',
    ELGO_CONFIG_PATH: isolatedConfigPath,
    DATABASE_URL: envInfo.database_url,
    REDIS_URL: '',
    REDIS_ADDR: envInfo.redis_addr,
    REDIS_PASSWORD: envInfo.redis_password,
    REDIS_DB: String(envInfo.redis_db),
    JWT_SECRET: E2E_JWT_SECRET,
    STORAGE_DRIVER: 'local',
    STORAGE_LOCAL_DIR: uploadsDir,
    AUTO_MIGRATE: 'false',
    RATE_LIMIT_LOGIN_PER_MINUTE: '60',
    WORKER_ENABLED: 'true',
    SEED_ADMIN_EMAIL: ADMIN_EMAIL,
    SEED_ADMIN_USERNAME: ADMIN_USERNAME,
    SEED_ADMIN_PASSWORD: ADMIN_PASSWORD,
  }

  let serverProcess = null
  let dbPrepared = false
  let failed = false
  let cleanedUp = false

  const cleanup = async () => {
    if (cleanedUp) {
      return
    }
    cleanedUp = true
    await stopServer(serverProcess)
    if (failed) {
      printLogTail(serverLogPath)
    }
    try {
      rmSync(tempDir, { recursive: true, force: true })
    } catch (err) {
      console.error('[e2e] Failed to remove temp dir:', err)
    }
    if (dbPrepared) {
      console.log(
        `[e2e] Dropping ${envInfo.database_name} and flushing Redis DB ${envInfo.redis_db}...`,
      )
      const clean = spawnSync('go', ['run', './cmd/e2e-env', '-action=cleanup'], {
        cwd: BACKEND_DIR,
        stdio: 'inherit',
      })
      if (clean.status !== 0) {
        console.error('[e2e] Cleanup exited with non-zero status:', clean.status)
      }
    }
  }

  const handleSignal = (signal) => {
    failed = true
    void cleanup().finally(() => {
      process.exit(signal === 'SIGINT' ? 130 : 143)
    })
  }
  process.once('SIGINT', () => handleSignal('SIGINT'))
  process.once('SIGTERM', () => handleSignal('SIGTERM'))

  try {
    console.log(
      `[e2e] Preparing isolated DB ${envInfo.database_name} and Redis DB ${envInfo.redis_db}...`,
    )
    runChecked('go', ['run', './cmd/e2e-env', '-action=prepare'], { cwd: BACKEND_DIR })
    dbPrepared = true

    console.log('[e2e] Applying SQL migrations via goose...')
    runChecked(
      'goose',
      ['-dir', path.join(BACKEND_DIR, 'sql', 'migrations'), 'postgres', envInfo.database_url, 'up'],
      { cwd: REPO_ROOT },
    )

    console.log('[e2e] Seeding initial system_admin via cmd/seed-admin...')
    runChecked('go', ['run', './cmd/seed-admin'], {
      cwd: BACKEND_DIR,
      env: runtimeEnv,
    })

    console.log(`[e2e] Starting ${BIN_PATH} on ${BASE_URL}...`)
    // Redirect stdout/stderr directly to a file descriptor (no OS pipe in between)
    // so logging can never block the Go server even under heavy output on Linux.
    const logFd = openSync(serverLogPath, 'a')
    try {
      serverProcess = spawn(BIN_PATH, [], {
        cwd: tempDir,
        env: runtimeEnv,
        stdio: ['ignore', logFd, logFd],
      })
    } finally {
      closeSync(logFd)
    }

    await waitForServer(serverProcess, serverLogPath)
    console.log(`[e2e] Server ready at ${BASE_URL}. Launching Playwright...`)

    const extraArgs = [
      ...splitShellArgs(process.env['E2E_ARGS']),
      ...process.argv.slice(2),
    ]
    const noProxy = withLoopbackNoProxy(process.env['NO_PROXY'] || process.env['no_proxy'])
    const pw = await runAsync('npx', ['--no-install', 'playwright', 'test', ...extraArgs], {
      cwd: FRONTEND_DIR,
      env: {
        ...process.env,
        NO_PROXY: noProxy,
        no_proxy: noProxy,
        E2E_BASE_URL: BASE_URL,
        E2E_ADMIN_EMAIL: ADMIN_EMAIL,
        E2E_ADMIN_USERNAME: ADMIN_USERNAME,
        E2E_ADMIN_PASSWORD: ADMIN_PASSWORD,
      },
    })
    if (pw.code !== 0) {
      failed = true
      process.exitCode = pw.code ?? 1
    }
  } catch (err) {
    failed = true
    console.error('[e2e] Fatal error:', err instanceof Error ? err.message : String(err))
    process.exitCode = 1
  } finally {
    await cleanup()
  }
}

await main()
