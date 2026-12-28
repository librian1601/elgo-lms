import { expect, test } from '@playwright/test'
import { loginToDashboard, logoutViaProfileMenu } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

test.describe('CSV Bulk User Import', () => {
  test('previews valid/invalid rows, imports valid learners, and allows immediate login', async ({
    page,
  }) => {
    const guard = attachPageErrorGuard(page)

    await loginToDashboard(page, { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD })

    // Open Users list and navigate to CSV import screen.
    await page.goto('/admin/users')
    await page.getByRole('link', { name: /Impor CSV|Import CSV/i }).click()
    await expect(page).toHaveURL(/\/admin\/users\/import(?:$|\?)/)

    const prefix = uniqueToken('csvu')
    const user1 = {
      username: `${prefix}_a`,
      firstName: 'Ayu',
      lastName: 'Pratiwi',
      email: `${prefix}_a@e2e.example.test`,
      password: 'CsvLearnerPass!2026',
    }
    const user2 = {
      username: `${prefix}_b`,
      firstName: 'Dimas',
      lastName: 'Wijaya',
      email: `${prefix}_b@e2e.example.test`,
      password: 'CsvLearnerPass!2026',
    }

    // Two valid rows plus one deliberately malformed row to verify dry-run error reporting.
    const csvContent = [
      'username,firstname,lastname,email,password,role,cohort',
      `${user1.username},${user1.firstName},${user1.lastName},${user1.email},${user1.password},student,`,
      `${user2.username},${user2.firstName},${user2.lastName},${user2.email},${user2.password},student,`,
      `${prefix}_bad,Invalid,Row,not-an-email,${user1.password},student,`,
    ].join('\r\n')

    await page.locator('input[type="file"]').setInputFiles({
      name: `${prefix}.csv`,
      mimeType: 'text/csv',
      buffer: Buffer.from(csvContent, 'utf8'),
    })

    // Verify dry-run preview metrics: 3 total, 2 valid, 1 error.
    const summaryStrip = page.locator('dl').first()
    await expect(summaryStrip).toBeVisible()
    await expect(summaryStrip.locator('div').filter({ hasText: /Total baris|Total rows/i }).locator('dd')).toHaveText('3')
    await expect(summaryStrip.locator('div').filter({ hasText: /Baris valid|Valid rows/i }).locator('dd')).toHaveText('2')
    await expect(summaryStrip.locator('div').filter({ hasText: /Bermasalah|With errors/i }).locator('dd')).toHaveText('1')

    // Execute synchronous import for the 2 valid users.
    await page.getByRole('button', { name: /Impor 2 pengguna valid|Import 2 valid users/i }).click()

    // Wait for Step 2 completion summary and return to Users list.
    await expect(
      page.getByRole('heading', { name: /Impor selesai|Import complete/i }),
    ).toBeVisible()
    await page.goto('/admin/users')

    // Search for the imported user in /admin/users.
    const searchBox = page.locator('input[name="user-search"]')
    await expect(searchBox).toBeVisible()
    await searchBox.fill(user1.username)
    await expect(page.getByRole('cell', { name: user1.email })).toBeVisible()
    await expect(page.getByRole('cell', { name: `@${user1.username}` })).toBeVisible()

    // Sign out admin and verify imported learner can sign in immediately.
    await logoutViaProfileMenu(page)
    await loginToDashboard(page, { login: user1.username, password: user1.password })

    guard.assertClean()
  })
})
