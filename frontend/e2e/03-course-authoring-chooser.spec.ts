import { expect, test } from '@playwright/test'
import { E2eApiClient } from './helpers/api.ts'
import { loginToDashboard } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

test.describe('Course Authoring via Activity & Resource Chooser', () => {
  test('respects Edit Mode gating, stars/inspects modules in Chooser, and creates Page & Assignment', async ({
    page,
    request,
  }) => {
    const guard = attachPageErrorGuard(page)
    const slug = uniqueToken('course')

    // Ensure a category exists so the course creation form has a target category.
    const api = await E2eApiClient.login(request, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD)
    await api.createCategory({
      name: `Fakultas E2E ${slug}`,
      slug: `cat-${slug}`,
      description: 'Kategori otomatis untuk pengujian E2E',
      is_visible: true,
    })

    await loginToDashboard(page, { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD })

    // 1. Create a new course via UI (/courses/new).
    const courseTitle = `Rekayasa Perangkat Lunak ${slug}`
    const courseCode = `E2E-${slug.slice(-6).toUpperCase()}`
    await page.goto('/courses/new')
    await expect(page.locator('input[name="title"]')).toBeVisible()
    await page.locator('input[name="title"]').fill(courseTitle)
    await page.locator('input[name="short_name"]').fill(courseCode)
    await page.locator('input[name="code"]').fill(courseCode)
    await page.locator('button[type="submit"]').click()

    await expect(page).toHaveURL(/\/courses\/(?!new(?:$|\?))[^/]+(?:$|\?)/)
    const courseUrl = new URL(page.url()).pathname
    await expect(page.getByRole('heading', { level: 1, name: courseTitle })).toBeVisible()

    // 2. With Edit Mode OFF, authoring controls must stay hidden.
    const editToggle = page.getByTestId('edit-mode-toggle')
    await expect(editToggle).toBeVisible()
    await expect(editToggle).toHaveAttribute('aria-checked', 'false')
    await expect(page.getByRole('link', { name: /Tambah bagian|Add section/i })).toHaveCount(0)

    // 3. Turn Edit Mode ON and add a new section.
    await editToggle.click()
    await expect(editToggle).toHaveAttribute('aria-checked', 'true')

    const addSectionLink = page.getByRole('link', { name: /Tambah bagian|Add section/i })
    await expect(addSectionLink).toBeVisible()
    await addSectionLink.click()

    const sectionTitle = `Pertemuan 1 — Pengantar ${slug}`
    await expect(page.locator('input[name="title"]')).toBeVisible()
    await page.locator('input[name="title"]').fill(sectionTitle)
    await page.locator('textarea[name="summary"]').fill('Ringkasan pertemuan pertama.')
    await page.locator('button[type="submit"]').click()

    await expect(page).toHaveURL(new RegExp(`${courseUrl}(?:$|\\?)`))
    await expect(page.getByRole('heading', { level: 3, name: sectionTitle })).toBeVisible()

    // 4. Open Activity & Resource Chooser on that section.
    const addActivityBtn = page.getByRole('button', {
      name: new RegExp(sectionTitle, 'i'),
    }).filter({ hasText: /Tambah aktivitas|Add an activity/i })
    await expect(addActivityBtn).toBeVisible()
    await addActivityBtn.click()

    const chooserDialog = page.getByRole('dialog')
    await expect(chooserDialog).toBeVisible()

    // Search inside Chooser and verify filtering works.
    const searchInput = chooserDialog.locator('#activity-chooser-search')
    await searchInput.fill('page')
    await expect(chooserDialog.locator('li[data-module-type="page"]')).toBeVisible()
    await expect(chooserDialog.locator('li[data-module-type="assignment"]')).toHaveCount(0)
    await searchInput.fill('')
    await expect(chooserDialog.locator('li[data-module-type="assignment"]')).toBeVisible()

    // Open Info (ⓘ) detail panel for Page, star it, go back, and verify Starred tab.
    const pageCard = chooserDialog.locator('li[data-module-type="page"]')
    await pageCard.getByRole('button', { name: /Info|Informasi/i }).click()
    await expect(chooserDialog.getByRole('heading', { level: 3 })).toBeVisible()

    const infoStarBtn = chooserDialog.locator('button[aria-pressed]')
    await expect(infoStarBtn).toHaveAttribute('aria-pressed', 'false')
    await infoStarBtn.click()
    await expect(infoStarBtn).toHaveAttribute('aria-pressed', 'true')

    await chooserDialog.getByRole('button', { name: /Kembali|Back/i }).click()
    await chooserDialog.getByRole('tab', { name: /Berbintang|Starred/i }).click()
    await expect(chooserDialog.locator('li[data-module-type="page"]')).toBeVisible()

    // 5. Create Activity #1: Page (Halaman) with rich-text content.
    await chooserDialog.locator('li[data-module-type="page"] > button').first().click()
    await expect(page).toHaveURL(/\/activities\/new\?/)

    const pageTitle = `Materi Bacaan ${slug}`
    const pageBodyText = `Konten bacaan terstruktur untuk modul ${slug}.`
    await page.locator('input[name="title"]').fill(pageTitle)
    await page.locator('textarea[name="summary"]').fill('Ringkasan materi bacaan.')
    const editor = page.locator('[contenteditable="true"][role="textbox"]')
    await expect(editor).toBeVisible()
    await editor.click()
    await editor.fill(pageBodyText)
    await page.locator('button[type="submit"]').click()

    // Verify Page detail renders the rich-text content cleanly.
    await expect(page).toHaveURL(/\/activities\/(?!new(?:$|\?))[^/]+(?:$|\?)/)
    await expect(page.getByRole('heading', { level: 1, name: pageTitle })).toBeVisible()
    await expect(page.getByText(pageBodyText)).toBeVisible()

    // 6. Return to course workspace and create Activity #2: Assignment (Tugas).
    await page.goto(courseUrl)
    await expect(editToggle).toHaveAttribute('aria-checked', 'true')
    await addActivityBtn.click()
    await expect(chooserDialog).toBeVisible()
    await chooserDialog.locator('li[data-module-type="assignment"] > button').first().click()

    const assignmentTitle = `Tugas Praktikum ${slug}`
    await expect(page.locator('input[name="title"]')).toBeVisible()
    await page.locator('input[name="title"]').fill(assignmentTitle)
    await page.locator('textarea[name="summary"]').fill('Kerjakan soal praktikum dan unggah laporan.')
    await page.locator('button[type="submit"]').click()

    await expect(page).toHaveURL(/\/activities\/(?!new(?:$|\?))[^/]+(?:$|\?)/)
    await expect(page.getByRole('heading', { level: 1, name: assignmentTitle })).toBeVisible()

    // 7. Return to workspace: both activities appear in syllabus; turning Edit Mode OFF restores clean reading view.
    await page.goto(courseUrl)
    const workspaceMain = page.locator('main')
    await expect(workspaceMain.getByRole('link', { name: pageTitle, exact: true })).toBeVisible()
    await expect(
      workspaceMain.getByRole('link', { name: assignmentTitle, exact: true }),
    ).toBeVisible()

    await editToggle.click()
    await expect(editToggle).toHaveAttribute('aria-checked', 'false')
    await expect(page.getByRole('link', { name: /Tambah bagian|Add section/i })).toHaveCount(0)
    await expect(addActivityBtn).toHaveCount(0)

    guard.assertClean()
  })
})
