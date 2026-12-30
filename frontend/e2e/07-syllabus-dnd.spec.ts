import { expect, test } from '@playwright/test'
import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { E2eApiClient } from './helpers/api.ts'
import { loginToDashboard } from './helpers/auth.ts'
import type { Credentials } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

const STUDENT_PASSWORD = 'E2ePass!2026'
/** Edit Mode is for those who created the course. */
const EDITOR: Credentials = { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD }

interface Syllabus {
  readonly courseId: string
  readonly student: Credentials
  /** Section ids: the first has three activities, the second one, the third none. */
  readonly sections: readonly [string, string, string]
  readonly first: readonly [string, string, string]
  readonly second: string
}

async function createSyllabus(request: APIRequestContext): Promise<Syllabus> {
  const slug = uniqueToken('dnd')
  const api = await E2eApiClient.login(request, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD)
  const category = await api.createCategory({ name: `Silabus ${slug}`, slug, is_visible: true })
  const course = await api.createCourse({
    category_id: category.id,
    title: `Tata Urut ${slug}`,
    short_name: slug,
    code: slug.toUpperCase(),
    self_enrol_enabled: false,
  })
  await api.publishCourse(course.id)
  const section = async (title: string): Promise<string> =>
    (await api.createSection(course.id, { title, is_visible: true })).id
  const activity = async (sectionId: string, title: string): Promise<string> => {
    const created = await api.createActivity(course.id, sectionId, {
      kind: 'page',
      title,
      is_visible: true,
      content_format: 'markdown',
      body: 'Materi.',
    })
    return created.id
  }
  const sections = [
    await section('Pengantar'),
    await section('Pendalaman'),
    await section('Penutup'),
  ] as const
  const first = [
    await activity(sections[0], 'Bacaan'),
    await activity(sections[0], 'Diskusi'),
    await activity(sections[0], 'Latihan'),
  ] as const
  const second = await activity(sections[1], 'Studi kasus')

  const username = `s_${slug}`
  const student = await api.createUser({
    username,
    email: `${username}@e2e.example.test`,
    first_name: 'Fajar',
    last_name: 'Peserta',
    password: STUDENT_PASSWORD,
    role_slug: 'student',
  })
  await api.enrolUser(course.id, { user_id: student.id, role_slug: 'student' })
  return {
    courseId: course.id,
    student: { login: username, password: STUDENT_PASSWORD },
    sections,
    first,
    second,
  }
}

/** Records the drag and drop code that the page asks for. */
function trackEditorChunks(page: Page): readonly string[] {
  const requested: string[] = []
  page.on('request', (request) => {
    if (/\/assets\/(?:vendor-dnd|SyllabusEditor)-/.test(request.url())) {
      requested.push(request.url())
    }
  })
  return requested
}

function handles(page: Page): Locator {
  return page.locator('[data-drag-handle]')
}

function sectionHandle(page: Page, id: string): Locator {
  return page.locator(`#section-${id} [data-drag-handle]`).first()
}

function activityHandle(page: Page, id: string): Locator {
  return page.locator(`#activity-${id} [data-drag-handle]`)
}

async function idsOf(rows: Locator, prefix: string): Promise<string[]> {
  return rows.evaluateAll(
    (elements, length) => elements.map((element) => element.id.slice(length)),
    prefix.length,
  )
}

async function expectSections(page: Page, ids: readonly string[]): Promise<void> {
  await expect
    .poll(() => idsOf(page.locator('li[id^="section-"]'), 'section-'))
    .toEqual([...ids])
}

async function expectActivities(
  page: Page,
  sectionId: string,
  ids: readonly string[],
): Promise<void> {
  await expect
    .poll(() => idsOf(page.locator(`#section-${sectionId} li[id^="activity-"]`), 'activity-'))
    .toEqual([...ids])
}

async function openSyllabus(page: Page, user: Credentials, courseId: string): Promise<void> {
  await loginToDashboard(page, user)
  await page.goto(`/courses/${courseId}`)
  await expect(page.getByRole('heading', { level: 3, name: 'Pengantar' })).toBeVisible()
}

async function turnEditModeOn(page: Page): Promise<void> {
  await page.getByTestId('edit-mode-toggle').click()
  await expect(handles(page).first()).toBeVisible()
}

/** Runs an action and waits until the server has accepted the change it makes. */
async function saving(page: Page, action: () => Promise<void>): Promise<void> {
  const saved = page.waitForResponse(
    (response) =>
      response.request().method() !== 'GET' &&
      /\/(?:sections\/reorder|activities\/[^/]+\/move)$/.test(new URL(response.url()).pathname),
  )
  await action()
  expect((await saved).ok()).toBe(true)
}

/**
 * Picks an item up with the keyboard. dnd-kit starts to listen for the arrow
 * keys in a timer of its own, which has run once a later one has.
 */
async function pickUp(page: Page, handle: Locator, key: 'Space' | 'Enter'): Promise<void> {
  await handle.focus()
  await page.keyboard.press(key)
  await expect(page.locator('[data-drop-indicator]')).toBeVisible()
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve)))
}

/** Drags with the mouse in small steps, as a hand does, to the middle of a target. */
async function dragTo(page: Page, handle: Locator, target: Locator, at = 0.5): Promise<void> {
  await handle.scrollIntoViewIfNeeded()
  const from = await handle.boundingBox()
  if (from === null) {
    throw new Error('The drag handle is not on the page')
  }
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2 + 10, { steps: 3 })
  // Measured now: the list may shift a little once the drag has begun.
  const to = await target.boundingBox()
  if (to === null) {
    throw new Error('The drop target is not on the page')
  }
  await page.mouse.move(to.x + to.width / 3, to.y + to.height * at, { steps: 15 })
  await page.mouse.up()
}

test.describe('Arranging the syllabus', () => {
  test('drags sections and activities with keyboard and mouse, and keeps the order', async ({
    page,
    request,
  }) => {
    const guard = attachPageErrorGuard(page)
    const requested = trackEditorChunks(page)
    const { courseId, sections, first, second } = await createSyllabus(request)
    const [intro, depth, closing] = sections
    const [reading, discussion, exercise] = first

    // 1. Reading the syllabus loads no drag and drop code, Edit Mode does.
    await openSyllabus(page, EDITOR, courseId)
    await expectActivities(page, intro, first)
    await expect(handles(page)).toHaveCount(0)
    await page.waitForLoadState('networkidle')
    expect(requested).toEqual([])

    await turnEditModeOn(page)
    expect(requested.length).toBeGreaterThan(0)
    await expect(handles(page)).toHaveCount(7)

    // 2. Keyboard: the first section moves down one place, and says so.
    const announcements = page.locator('[id^="DndLiveRegion"]')
    await pickUp(page, sectionHandle(page, intro), 'Space')
    await expect(announcements).toHaveText('Pengantar diangkat dari posisi 1 dari 3.')
    await page.keyboard.press('ArrowDown')
    await expect(announcements).toHaveText('Pengantar berada di posisi 2 dari 3.')
    await saving(page, () => page.keyboard.press('Space'))
    await expectSections(page, [depth, intro, closing])

    // 3. Escape leaves everything as it was.
    await pickUp(page, activityHandle(page, reading), 'Enter')
    await page.keyboard.press('ArrowDown')
    await expect(announcements).toHaveText('Bacaan berada di posisi 2 dari 3 di Pengantar.')
    await page.keyboard.press('Escape')
    await expect(announcements).toHaveText(/^Pemindahan dibatalkan\. Bacaan/)
    await expectActivities(page, intro, first)

    // 4. Mouse: an activity within its section, then one into the empty section.
    await saving(page, () =>
      dragTo(page, activityHandle(page, reading), page.locator(`#activity-${exercise}`)),
    )
    await expectActivities(page, intro, [discussion, exercise, reading])
    await saving(page, () =>
      dragTo(
        page,
        activityHandle(page, exercise),
        page.locator(`#section-${closing} [data-drop-zone]`),
      ),
    )
    await expectActivities(page, closing, [exercise])
    await expectActivities(page, intro, [discussion, reading])

    // 5. Keyboard: across sections, up into the one above.
    await pickUp(page, activityHandle(page, discussion), 'Space')
    await expect(announcements).toHaveText('Diskusi diangkat dari posisi 1 dari 2 di Pengantar.')
    await page.keyboard.press('ArrowUp')
    await expect(announcements).toHaveText('Diskusi berada di posisi 1 dari 2 di Pendalaman.')
    await page.keyboard.press('ArrowDown')
    await expect(announcements).toHaveText('Diskusi berada di posisi 2 dari 2 di Pendalaman.')
    await saving(page, () => page.keyboard.press('Space'))
    await expect(announcements).toHaveText('Diskusi dilepas di posisi 2 dari 2 di Pendalaman.')
    await expectActivities(page, depth, [second, discussion])
    await expectActivities(page, intro, [reading])

    // 6. All of it is still there after a reload.
    await page.reload()
    await expect(handles(page).first()).toBeVisible()
    await expectSections(page, [depth, intro, closing])
    await expectActivities(page, depth, [second, discussion])
    await expectActivities(page, intro, [reading])
    await expectActivities(page, closing, [exercise])

    guard.assertClean()
  })

  test('offers the same moves from menus, and takes back what was not saved', async ({
    page,
    request,
  }) => {
    const guard = attachPageErrorGuard(page)
    const { courseId, sections, first, second } = await createSyllabus(request)
    const [intro, depth, closing] = sections
    const [reading, discussion, exercise] = first
    const menuOf = (title: string): Locator =>
      page.getByRole('button', { name: `Opsi urutan untuk ${title}`, exact: true })

    await openSyllabus(page, EDITOR, courseId)
    await turnEditModeOn(page)
    // A narrow phone: the menus are what remains when dragging is awkward.
    await page.setViewportSize({ width: 360, height: 740 })
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)

    // 1. The ends of a list cannot be moved past.
    await menuOf('Pengantar').click()
    await expect(page.getByRole('menuitem', { name: 'Naikkan' })).toBeDisabled()
    await saving(page, () => page.getByRole('menuitem', { name: 'Turunkan' }).click())
    await expectSections(page, [depth, intro, closing])
    await menuOf('Latihan').click()
    await expect(page.getByRole('menuitem', { name: 'Turunkan' })).toBeDisabled()
    await saving(page, () => page.getByRole('menuitem', { name: 'Naikkan' }).click())
    await expectActivities(page, intro, [reading, exercise, discussion])

    // 2. To the start of another section, with the focus following along.
    await menuOf('Diskusi').click()
    await page.getByRole('menuitem', { name: 'Pindahkan ke bagian…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Pindahkan ke bagian lain' })
    await dialog.getByLabel('Bagian tujuan').selectOption(depth)
    await dialog.getByLabel('Paling awal').check()
    await saving(page, () => dialog.getByRole('button', { name: 'Pindahkan' }).click())
    await expect(dialog).toHaveCount(0)
    await expectActivities(page, depth, [discussion, second])
    await expect(activityHandle(page, discussion)).toBeFocused()

    // 3. A refused change is taken back, and says so.
    await page.route('**/api/v1/activities/*/move', (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/problem+json',
        body: JSON.stringify({ title: 'Internal Server Error', status: 500 }),
      }),
    )
    await menuOf('Bacaan').click()
    await page.getByRole('menuitem', { name: 'Turunkan' }).click()
    const alert = page.getByRole('alert').filter({ hasText: 'Urutan dikembalikan' })
    await expect(alert).toBeVisible()
    await expectActivities(page, intro, [reading, exercise])
    await page.unroute('**/api/v1/activities/*/move')
    await alert.getByRole('button', { name: 'Tutup' }).click()
    await expect(alert).toHaveCount(0)

    await page.reload()
    await expect(handles(page).first()).toBeVisible()
    await expectSections(page, [depth, intro, closing])
    await expectActivities(page, depth, [discussion, second])
    await expectActivities(page, intro, [reading, exercise])

    guard.assertClean()
  })

  test('gives participants the plain syllabus', async ({ page, request }) => {
    const guard = attachPageErrorGuard(page)
    const requested = trackEditorChunks(page)
    const { courseId, student, sections, first } = await createSyllabus(request)

    await openSyllabus(page, student, courseId)
    await expectActivities(page, sections[0], first)
    await expect(page.getByTestId('edit-mode-toggle')).toHaveCount(0)
    await expect(handles(page)).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Opsi urutan/ })).toHaveCount(0)
    await page.waitForLoadState('networkidle')
    expect(requested).toEqual([])

    guard.assertClean()
  })
})
