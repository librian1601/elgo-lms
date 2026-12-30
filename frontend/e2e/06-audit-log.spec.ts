import { readFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { E2eApiClient } from './helpers/api.ts'
import { loginToDashboard } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

test.describe('Admin audit log', () => {
  test('records account changes, filters, shows details, and exports', async ({
    browser,
    page,
    request,
  }) => {
    const slug = uniqueToken('audit')
    const password = 'E2ePass!2026'

    // Fixture: a teacher whose account is suspended and activated again.
    const adminApi = await E2eApiClient.login(request, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD)
    const teacher = await adminApi.createUser({
      username: slug,
      email: `${slug}@e2e.example.test`,
      first_name: 'Sari',
      last_name: slug,
      password,
      role_slug: 'teacher',
    })
    await adminApi.updateUser(teacher.id, { suspended: true })
    await adminApi.updateUser(teacher.id, { suspended: false })

    // 1. The page is reached through Site Administration.
    const guard = attachPageErrorGuard(page)
    await loginToDashboard(page, { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD })
    await page.goto('/admin/operations')
    await page.getByRole('main').getByRole('link', { name: /Log Audit/ }).click()
    await expect(page.getByRole('heading', { name: 'Log Audit', level: 1 })).toBeVisible()

    // 2. Searching finds both changes, the latest first.
    await page.getByLabel('Cari', { exact: true }).fill(slug)
    const rows = page.getByRole('row').filter({ hasText: slug })
    await expect(rows.filter({ hasText: 'Akun ditangguhkan' })).toHaveCount(1)
    await expect(rows.first()).toContainText('Akun diaktifkan')

    // 3. The filters narrow the list down and are in the address.
    await page.getByLabel('Aksi', { exact: true }).selectOption({ label: 'Akun ditangguhkan' })
    await expect(rows).toHaveCount(1)
    await expect(page).toHaveURL(/action=iam\.user\.suspended/)
    await page.getByLabel('Sampai tanggal').fill('2020-01-01')
    await expect(page.getByText('Tidak ada catatan yang cocok dengan filter ini.')).toBeVisible()
    await page.getByLabel('Dari tanggal').fill('2020-01-02')
    await expect(page.getByText('Tanggal akhir lebih awal daripada tanggal mulai.')).toBeVisible()
    await page.getByLabel('Sampai tanggal').fill('')
    await expect(rows).toHaveCount(1)

    // 4. The export holds what the filters show.
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByRole('button', { name: 'Ekspor CSV' }).click(),
    ])
    expect(download.suggestedFilename()).toBe('elgo-audit-logs.csv')
    const csv = await readFile(await download.path(), 'utf8')
    expect(csv.trim().split('\n')).toHaveLength(2)
    expect(csv).toContain('iam.user.suspended')
    expect(csv).toContain(slug)

    // 5. The details open from the keyboard and hold no password.
    await rows.getByRole('button').press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Rincian aktivitas' })
    await expect(dialog).toContainText('iam.user.suspended')
    await expect(dialog).toContainText(E2E_ADMIN_EMAIL)
    await expect(dialog).toContainText(teacher.id)
    await expect(dialog).not.toContainText(password)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()

    // 6. Reset brings everything back.
    await page.getByRole('button', { name: 'Reset filter' }).click()
    await expect(page).toHaveURL(/\/admin\/audit-logs$/)
    await expect(page.getByLabel('Cari', { exact: true })).toHaveValue('')
    guard.assertClean()

    // 7. A teacher gets neither the page nor its data.
    const teacherContext = await browser.newContext()
    const teacherPage = await teacherContext.newPage()
    await loginToDashboard(teacherPage, { login: teacher.username, password })
    const refused = teacherPage.waitForRequest(/admin\/audit-logs\?/, { timeout: 2_000 })
    await teacherPage.goto('/admin/audit-logs')
    await expect(refused).rejects.toThrow()
    await expect(teacherPage.getByRole('heading', { name: 'Log Audit', level: 1 })).toBeHidden()
    await teacherContext.close()
  })
})
