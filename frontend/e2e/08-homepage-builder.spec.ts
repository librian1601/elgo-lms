import { expect, test } from '@playwright/test'
import type { Browser, Locator, Page } from '@playwright/test'
import { loginToDashboard } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

const ADMIN = { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD }
const BUILDER = '/admin/portal/builder'
/** The heading of the built-in home page, which no test changes. */
const BUILT_IN_HEADING = 'Ruang belajar terpadu untuk seluruh kegiatan akademik.'

/** Records the code of the builder and of drag and drop that a page asks for. */
function trackBuilderChunks(page: Page): readonly string[] {
  const requested: string[] = []
  page.on('request', (request) => {
    if (/\/assets\/(?:vendor-dnd|dnd|HomepageBuilderPage)-/.test(request.url())) {
      requested.push(request.url())
    }
  })
  return requested
}

/** What somebody who is not signed in sees, in a browser of their own. */
async function asVisitor(browser: Browser, look: (page: Page) => Promise<void>): Promise<void> {
  const context = await browser.newContext({ locale: 'id-ID' })
  try {
    const page = await context.newPage()
    const guard = attachPageErrorGuard(page)
    const requested = trackBuilderChunks(page)
    await page.goto('/')
    await look(page)
    await page.waitForLoadState('networkidle')
    expect(requested).toEqual([])
    guard.assertClean()
  } finally {
    await context.close()
  }
}

function sections(page: Page): Locator {
  return page.locator('[data-section]')
}

function widgetTypes(within: Locator): Promise<string[]> {
  return within
    .locator('[data-widget-type]')
    .evaluateAll((items) => items.map((item) => item.getAttribute('data-widget-type') ?? ''))
}

function panel(page: Page): Locator {
  return page.getByRole('complementary', { name: 'Panel penyusun' })
}

async function openBuilder(page: Page): Promise<void> {
  await page.goto(BUILDER)
  await expect(page.getByRole('heading', { level: 1, name: 'Penyusun Beranda' })).toBeVisible()
  await expect(sections(page)).toHaveCount(4)
}

async function addSection(page: Page, layout: string): Promise<void> {
  await page.getByRole('button', { name: 'Tambah bagian' }).click()
  await page.getByRole('menuitem', { name: layout, exact: true }).click()
}

async function addWidget(page: Page, place: string, widget: string): Promise<void> {
  await page.getByRole('button', { name: `Tambah widget ke ${place}`, exact: true }).click()
  await panel(page)
    .getByRole('button', { name: new RegExp(`^${widget}`) })
    .click()
}

async function restoreDefault(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'Kembalikan ke Default' }).click()
  await page
    .getByRole('dialog')
    .getByRole('button', { name: 'Kembalikan ke Default' })
    .click()
  await expect(page.getByText('Beranda bawaan dipakai kembali.')).toBeVisible()
}

/**
 * Picks an item up with the keyboard. dnd-kit starts to listen for the arrow
 * keys in a timer of its own, which has run once a later one has.
 */
async function pickUp(page: Page, handle: Locator): Promise<void> {
  await handle.focus()
  await page.keyboard.press('Space')
  await expect(page.locator('[data-drop-indicator]')).toBeVisible()
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve)))
}

/** Drags with the mouse in small steps, as a hand does, to the middle of a target. */
async function dragTo(page: Page, handle: Locator, target: Locator): Promise<void> {
  await target.scrollIntoViewIfNeeded()
  const from = await handle.boundingBox()
  const to = await target.boundingBox()
  if (from === null || to === null) {
    throw new Error('The drag handle or the drop target is not on the page')
  }
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(from.x + from.width / 2 + 10, from.y + from.height / 2, { steps: 3 })
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 15 })
}

test.describe('Homepage builder', () => {
  test('arranges, saves, publishes and restores the home page', async ({ page, browser }) => {
    test.setTimeout(120_000)
    const guard = attachPageErrorGuard(page)
    const requested = trackBuilderChunks(page)

    // 1. Visitors get the built-in home page, without any code of the builder.
    await asVisitor(browser, async (visitor) => {
      await expect(visitor.getByRole('heading', { level: 1 })).toHaveText(BUILT_IN_HEADING)
    })

    // 2. Neither does an administrator on the home page, in Edit Mode or not.
    await loginToDashboard(page, ADMIN)
    await page.goto('/')
    const shortcut = page.getByRole('link', { name: 'Sunting Tata Letak Beranda' })
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(BUILT_IN_HEADING)
    await expect(shortcut).toHaveCount(0)
    await page.getByTestId('edit-mode-toggle').click()
    await expect(shortcut).toBeVisible()
    await page.waitForLoadState('networkidle')
    expect(requested).toEqual([])

    await shortcut.click()
    await expect(page).toHaveURL(BUILDER)
    await expect(sections(page)).toHaveCount(4)
    expect(requested.some((url) => url.includes('vendor-dnd'))).toBe(true)
    await expect(page.getByText('Memakai beranda bawaan')).toBeVisible()

    // 3. A new section with two widgets of one's own.
    await addSection(page, '2 kolom sama lebar')
    await addWidget(page, 'Bagian 5, kolom 1', 'Banner CTA')
    await expect(page.getByText('Belum ada isi.', { exact: false })).toBeVisible()
    await panel(page).getByLabel('Judul', { exact: true }).fill('Pendaftaran telah dibuka')
    await panel(page).getByLabel('Teks tombol', { exact: true }).fill('Lihat katalog')
    await panel(page).getByLabel('Tujuan tombol', { exact: true }).fill('javascript:alert(1)')
    await expect(panel(page).getByText('Isi dengan halaman portal', { exact: false })).toBeVisible()
    await panel(page).getByLabel('Tujuan tombol', { exact: true }).fill('/courses')
    await expect(panel(page).getByText('Isi dengan halaman portal', { exact: false })).toBeHidden()

    await addWidget(page, 'Bagian 5, kolom 1', 'Akordeon FAQ')
    await panel(page).getByLabel('Judul', { exact: true }).fill('Pertanyaan umum')
    await panel(page)
      .getByRole('textbox', { name: 'Pertanyaan', exact: true })
      .fill('Bagaimana cara mendaftar?')
    await panel(page).getByLabel('Jawaban', { exact: true }).fill('Buka katalog kelas.')
    await expect(page.getByText('Perubahan belum disimpan')).toBeVisible()

    // 4. The mouse drags a widget into the empty column beside it.
    const added = sections(page).nth(4)
    const columns = added.locator('[data-column]')
    const faq = added.locator('[data-widget-type="faq_accordion"]')
    await dragTo(page, faq.locator('[data-drag-handle]'), columns.nth(1).locator('[data-drop-zone]'))
    await expect(columns.nth(1).locator('[data-drop-indicator]')).toBeVisible()
    await page.mouse.up()
    await expect.poll(() => widgetTypes(columns.nth(0))).toEqual(['cta_banner'])
    await expect.poll(() => widgetTypes(columns.nth(1))).toEqual(['faq_accordion'])

    // The keyboard takes it back, and says where it is.
    const announcements = page.locator('[id^="DndLiveRegion"]')
    await pickUp(page, faq.locator('[data-drag-handle]'))
    await page.keyboard.press('ArrowLeft')
    await expect(announcements).toContainText('di Bagian 5, kolom 1.')
    await page.keyboard.press('Escape')
    await expect(announcements).toContainText('Pemindahan dibatalkan.')
    await expect.poll(() => widgetTypes(columns.nth(1))).toEqual(['faq_accordion'])
    await pickUp(page, faq.locator('[data-drag-handle]'))
    await page.keyboard.press('ArrowLeft')
    await expect(announcements).toContainText('di Bagian 5, kolom 1.')
    await page.keyboard.press('Space')
    await expect
      .poll(async () => (await widgetTypes(columns.nth(0))).toSorted())
      .toEqual(['cta_banner', 'faq_accordion'])

    // 5. The section goes up, with its button and then with the keyboard.
    await page.getByRole('button', { name: 'Naikkan Bagian 5' }).click()
    await expect(sections(page).nth(3).locator('[data-widget-type="cta_banner"]')).toBeVisible()
    await pickUp(page, sections(page).nth(3).locator('[data-drag-handle]').first())
    await page.keyboard.press('ArrowUp')
    await expect(announcements).toHaveText('Bagian 4 berada di posisi 3 dari 5.')
    await page.keyboard.press('Space')
    await expect(sections(page).nth(2).locator('[data-widget-type="cta_banner"]')).toBeVisible()

    // 6. What was deleted comes back.
    await sections(page).nth(0).getByRole('button', { name: 'Opsi Bagian 1' }).click()
    await page.getByRole('menuitem', { name: 'Hapus' }).click()
    await expect(sections(page)).toHaveCount(4)
    await page.getByRole('button', { name: 'Urungkan' }).click()
    await expect(sections(page)).toHaveCount(5)

    // 7. Leaving with unsaved changes asks first.
    await page.getByRole('link', { name: 'Lihat beranda' }).click()
    await page.getByRole('dialog').getByRole('button').last().waitFor()
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(BUILDER)

    // 8. A saved draft is not public, not even after reloading the builder.
    await page.getByRole('button', { name: 'Simpan Draft' }).click()
    await expect(page.getByText('Draft tersimpan', { exact: true })).toBeVisible()
    await asVisitor(browser, async (visitor) => {
      await expect(visitor.getByRole('heading', { level: 1 })).toHaveText(BUILT_IN_HEADING)
      await expect(visitor.getByText('Pendaftaran telah dibuka')).toHaveCount(0)
    })
    await page.reload()
    await expect(sections(page)).toHaveCount(5)
    await expect(page.getByText('Draft tersimpan', { exact: true })).toBeVisible()

    // 9. The preview for phones is as narrow as one, and puts columns below each other.
    await page.getByRole('button', { name: 'Seluler' }).click()
    const canvas = page.locator('[data-preview="mobile"]')
    await expect.poll(async () => (await canvas.boundingBox())?.width ?? 0).toBeLessThanOrEqual(390)
    await page.getByRole('button', { name: 'Desktop' }).click()

    // 10. Published, everybody sees it, still without the builder.
    await page.getByRole('button', { name: 'Publikasikan' }).click()
    await expect(page.getByText('Beranda telah dipublikasikan.')).toBeVisible()
    await expect(page.getByText('Terpublikasi', { exact: true })).toBeVisible()
    await asVisitor(browser, async (visitor) => {
      const banner = visitor.getByRole('heading', { name: 'Pendaftaran telah dibuka' })
      await expect(banner).toBeVisible()
      await expect(visitor.getByRole('link', { name: 'Lihat katalog' })).toHaveAttribute(
        'href',
        '/courses',
      )
      const answer = visitor.getByText('Buka katalog kelas.')
      await expect(answer).toBeHidden()
      await visitor.getByText('Bagaimana cara mendaftar?').click()
      await expect(answer).toBeVisible()
      // The section now stands above the announcements.
      const news = visitor.getByRole('heading', { name: 'Pengumuman akademik' })
      const [above, below] = [await banner.boundingBox(), await news.boundingBox()]
      expect(above?.y ?? Infinity).toBeLessThan(below?.y ?? 0)
    })
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Pendaftaran telah dibuka' })).toBeVisible()

    // 11. Restoring the default deletes it again.
    await page.goto(BUILDER)
    await restoreDefault(page)
    await expect(sections(page)).toHaveCount(4)
    await asVisitor(browser, async (visitor) => {
      await expect(visitor.getByRole('heading', { level: 1 })).toHaveText(BUILT_IN_HEADING)
      await expect(visitor.getByText('Pendaftaran telah dibuka')).toHaveCount(0)
    })
    guard.assertClean()
  })

  test('points at what cannot be published, and embeds a video safely', async ({
    page,
    browser,
  }) => {
    const guard = attachPageErrorGuard(page)
    await loginToDashboard(page, ADMIN)
    await openBuilder(page)

    // 1. A widget without its texts can be saved, but not published.
    await addSection(page, '1 kolom')
    await addWidget(page, 'Bagian 5', 'Video Sematan Aman')
    const address = panel(page).getByLabel('Alamat video', { exact: true })
    await page.getByRole('button', { name: 'Publikasikan' }).click()
    await expect(page.getByRole('alert').first()).toContainText('Beberapa isian perlu diperbaiki.')
    await expect(address).toHaveAttribute('aria-invalid', 'true')
    await expect(sections(page).nth(4).getByText('Perlu diperbaiki')).toBeVisible()

    // 2. Only addresses of the allowed players are taken.
    await address.fill('https://video.example/watch?v=dQw4w9WgXcQ')
    await expect(panel(page).getByText('Isi dengan alamat video YouTube atau Vimeo.')).toBeVisible()
    await address.fill('https://youtu.be/dQw4w9WgXcQ?si=tracking')
    await expect(address).not.toHaveAttribute('aria-invalid', 'true')
    await panel(page).getByLabel('Judul', { exact: true }).fill('Pengantar portal')

    // 3. An image is uploaded and shown from the portal itself.
    await addWidget(page, 'Bagian 5', 'Teks Kaya & Media')
    await panel(page).getByLabel('Judul', { exact: true }).fill('Tentang portal')
    await panel(page)
      .getByLabel('Unggah gambar')
      .setInputFiles({
        name: 'titik.png',
        mimeType: 'image/png',
        buffer: Buffer.from(
          'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
          'base64',
        ),
      })
    await expect(panel(page).getByRole('button', { name: 'Hapus gambar' })).toBeVisible()
    await page.getByRole('button', { name: 'Publikasikan' }).click()
    await expect(page.getByText('Beranda telah dipublikasikan.')).toBeVisible()

    // 4. The player runs in a sandbox, and the content policy lets it load.
    const context = await browser.newContext({ locale: 'id-ID' })
    const visitor = await context.newPage()
    const refused: string[] = []
    visitor.on('console', (message) => {
      if (/content security policy/i.test(message.text())) {
        refused.push(message.text())
      }
    })
    // The test must not depend on the network.
    await visitor.route('https://www.youtube-nocookie.com/**', (route) =>
      route.fulfill({ contentType: 'text/html', body: '<p>Pemutar</p>' }),
    )
    await visitor.goto('/')
    const player = visitor.locator('iframe[title="Pengantar portal"]')
    await player.scrollIntoViewIfNeeded()
    await expect(player).toHaveAttribute(
      'src',
      'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ',
    )
    await expect(player).toHaveAttribute(
      'sandbox',
      'allow-scripts allow-same-origin allow-presentation allow-popups',
    )
    await expect(player).toHaveAttribute('referrerpolicy', 'strict-origin-when-cross-origin')
    await expect(player).toHaveAttribute('loading', 'lazy')
    await expect(player.contentFrame().getByText('Pemutar')).toBeVisible()
    const image = visitor.locator('img[src*="/api/v1/portal/homepage/media/"]')
    await image.scrollIntoViewIfNeeded()
    await expect
      .poll(() => image.evaluate((element: HTMLImageElement) => element.naturalWidth))
      .toBe(1)
    expect(refused).toEqual([])
    await context.close()

    await restoreDefault(page)
    guard.assertClean()
  })
})
