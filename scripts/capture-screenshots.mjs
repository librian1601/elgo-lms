#!/usr/bin/env node
/**
 * Takes the screenshots of docs/screenshots/ that README.md shows.
 *
 *   make build-release
 *   node scripts/capture-screenshots.mjs            all of them
 *   node scripts/capture-screenshots.mjs homepage   only the named ones
 *
 * It fills a throwaway database with the sample data of the public demo
 * (deploy/demo), starts ./bin/elgo-lms on it, takes the pictures at 1440x900
 * with the Chromium of the end-to-end tests, and removes everything again.
 *
 * Needs PostgreSQL and Redis on this machine, psql on PATH, and
 * `cd frontend && npm ci && npx playwright install chromium`. Environment:
 *   SCREENSHOT_PG_SERVER   default postgres://postgres@127.0.0.1:5432; the role
 *                          has to be allowed to create databases
 *   SCREENSHOT_REDIS_ADDR  default 127.0.0.1:6379
 *   SCREENSHOT_REDIS_DB    default 13; it has to be empty
 */
import { spawn, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { closeSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import path from 'node:path'

const ROOT = path.resolve(import.meta.dirname, '..')
const PROGRAM = path.join(ROOT, 'bin', 'elgo-lms')
const TARGET = path.join(ROOT, 'docs', 'screenshots')
const { chromium } = createRequire(path.join(ROOT, 'frontend', 'package.json'))('@playwright/test')

const PORT = '18095'
const BASE_URL = `http://127.0.0.1:${PORT}`
const PG_SERVER = process.env.SCREENSHOT_PG_SERVER ?? 'postgres://postgres@127.0.0.1:5432'
const DATABASE = 'elgo_screenshots_demo'
const REDIS_ADDR = process.env.SCREENSHOT_REDIS_ADDR ?? '127.0.0.1:6379'
const REDIS_DB = process.env.SCREENSHOT_REDIS_DB ?? '13'

const ADMIN = { login: 'admin', password: 'DemoAdmin#2026' }
const TEACHER = { login: 'teacher', password: 'DemoTeacher#2026' }
/** Sample students who are in the middle of the exam; the password is made up here. */
const CLASS_PASSWORD = `${randomBytes(12).toString('hex')}-A1`
const EXAMINEES = ['chen.wei', 'dewi.lestari', 'emeka.obi'].map((login) => ({ login, password: CLASS_PASSWORD }))

/**
 * One entry per picture: who looks at which page, in which mode. Leave out
 * /admin/system: it shows the name of the computer.
 */
const SHOTS = {
  homepage: { mode: 'light', open: (page) => page.goto('/') },
  'course-syllabus': {
    mode: 'light',
    user: TEACHER,
    open: (page, ids) => page.goto(`/courses/${ids.course}`),
  },
  'live-proctoring': {
    mode: 'dark',
    user: TEACHER,
    before: sitExam,
    open: async (page, ids) => {
      await page.goto(`/courses/${ids.course}/quizzes/${ids.exam}/proctor`)
      await page.locator('[data-testid="proctor-attempt-row"][data-presence="online"]').nth(EXAMINEES.length - 1).waitFor()
    },
  },
  gradebook: {
    mode: 'light',
    user: TEACHER,
    open: async (page, ids) => {
      await page.goto(`/courses/${ids.course}?tab=grades`)
      await page.getByRole('table').first().waitFor()
      await page.mouse.wheel(0, 460)
    },
  },
  'homepage-builder': { mode: 'dark', user: ADMIN, open: (page) => page.goto('/admin/portal/builder') },
}

async function newPage(browser, mode) {
  const context = await browser.newContext({
    baseURL: BASE_URL,
    viewport: { width: 1440, height: 900 },
    locale: 'en-US',
    timezoneId: 'UTC',
    colorScheme: mode,
    reducedMotion: 'reduce',
  })
  context.setDefaultTimeout(12_000)
  await context.addInitScript((value) => localStorage.setItem('elgo-lms:theme-mode', value), mode)
  return context.newPage()
}

async function signIn(page, { login, password }) {
  await page.goto('/login')
  await page.locator('input[name="login"]').fill(login)
  await page.locator('input[name="password"]').fill(password)
  await page.locator('form button[type="submit"]').click()
  await page.waitForURL(/\/dashboard/)
}

/** Opens the running exam as some students, so that they are online for the teacher. */
async function sitExam(browser, ids) {
  for (const student of EXAMINEES) {
    const page = await newPage(browser, 'light')
    await signIn(page, student)
    await page.goto(`/courses/${ids.course}/activities/${ids.exam}`)
    await page.getByRole('button', { name: 'Resume Exam' }).click()
    await page.getByTestId('exam-sync-status').waitFor({ state: 'attached' })
  }
}

async function settle(page) {
  await page.waitForLoadState('networkidle')
  await page.evaluate(() => document.fonts.ready)
  // Skeletons and entry transitions.
  await page.waitForTimeout(700)
}

function environment(work) {
  return {
    ...process.env,
    DATABASE_URL: `${PG_SERVER}/${DATABASE}?sslmode=disable`,
    REDIS_URL: '',
    REDIS_ADDR,
    REDIS_DB,
    STORAGE_DRIVER: 'local',
    STORAGE_LOCAL_DIR: path.join(work, 'data', 'uploads'),
  }
}

/** Fills the throwaway database and returns the ids that seed-demo.mjs prints. */
function seed(work) {
  const result = spawnSync('bash', [path.join(ROOT, 'deploy', 'demo', 'reset-demo.sh')], {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'inherit'],
    env: {
      ...environment(work),
      ELGO_DEMO_RESET_CONFIRM: 'yes',
      ELGO_CONFIG_PATH: '',
      ELGO_BIN: PROGRAM,
      DEMO_APP_URL: BASE_URL,
      DEMO_SHOW_ACCOUNTS: 'no',
      DEMO_CLASS_PASSWORD: CLASS_PASSWORD,
      DEMO_STATE_DIR: '',
    },
  })
  if (result.status !== 0) {
    throw new Error(`the sample data could not be created:\n${result.stdout}`)
  }
  return JSON.parse(result.stdout.split('\n').find((line) => line.startsWith('{"course"')))
}

async function startServer(work) {
  const log = path.join(work, 'server.log')
  const file = openSync(log, 'a')
  const server = spawn(PROGRAM, [], {
    cwd: work,
    stdio: ['ignore', file, file],
    env: {
      ...environment(work),
      APP_ENV: 'development',
      APP_PORT: PORT,
      APP_URL: BASE_URL,
      FRONTEND_ORIGIN: BASE_URL,
      ELGO_CONFIG_PATH: path.join(work, 'none.yaml'),
      JWT_SECRET: randomBytes(32).toString('hex'),
      RATE_LIMIT_LOGIN_PER_MINUTE: '0',
    },
  })
  closeSync(file)
  for (let tries = 0; tries < 80; tries += 1) {
    if (server.exitCode !== null) {
      break
    }
    const response = await fetch(`${BASE_URL}/readyz`).catch(() => undefined)
    if (response?.ok) {
      return server
    }
    await new Promise((resolve) => setTimeout(resolve, 250))
  }
  server.kill('SIGKILL')
  throw new Error(`the server did not start:\n${readFileSync(log, 'utf8').slice(-3000)}`)
}

/** Removes the throwaway data; `seeded` says that the Redis database is ours. */
async function cleanUp(work, server, seeded) {
  if (server && server.exitCode === null) {
    const ended = new Promise((resolve) => server.once('exit', resolve))
    server.kill('SIGTERM')
    await ended
  }
  spawnSync('psql', ['--no-psqlrc', '--quiet', `--dbname=${PG_SERVER}/postgres`, `--command=DROP DATABASE IF EXISTS ${DATABASE} WITH (FORCE)`], {
    stdio: ['ignore', 'ignore', 'inherit'],
  })
  if (seeded) {
    const [host, port] = REDIS_ADDR.split(':')
    spawnSync('bash', ['-c', `exec 3<>/dev/tcp/$0/$1; printf 'SELECT %s\\r\\nFLUSHDB\\r\\nQUIT\\r\\n' "$2" >&3; cat <&3 >/dev/null`, host, port, REDIS_DB])
  }
  rmSync(work, { recursive: true, force: true })
}

async function main() {
  const names = process.argv.length > 2 ? process.argv.slice(2) : Object.keys(SHOTS)
  const unknown = names.filter((name) => !(name in SHOTS))
  if (unknown.length > 0) {
    throw new Error(`unknown: ${unknown.join(', ')}. Known: ${Object.keys(SHOTS).join(', ')}`)
  }
  if (!existsSync(PROGRAM)) {
    throw new Error('bin/elgo-lms is missing: run make build-release first')
  }
  mkdirSync(TARGET, { recursive: true })

  const work = mkdtempSync(path.join(tmpdir(), 'elgo-screenshots-'))
  let server
  let browser
  let seeded = false
  try {
    const ids = seed(work)
    seeded = true
    server = await startServer(work)
    browser = await chromium.launch()
    for (const name of names) {
      const shot = SHOTS[name]
      await shot.before?.(browser, ids)
      const page = await newPage(browser, shot.mode)
      if (shot.user) {
        await signIn(page, shot.user)
      }
      await shot.open(page, ids)
      await settle(page)
      await page.screenshot({ path: path.join(TARGET, `${name}.png`) })
      console.log(`docs/screenshots/${name}.png`)
      await page.context().close()
    }
  } finally {
    await browser?.close()
    await cleanUp(work, server, seeded)
  }
}

await main()
