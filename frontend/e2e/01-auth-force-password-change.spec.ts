import { expect, test } from '@playwright/test'
import { loginToDashboard, logoutViaProfileMenu, submitLoginForm } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

test.describe('Authentication, Forced Password Change & Legal Pages', () => {
  test('serves public legal pages and enforces first-login password change gate', async ({ page }) => {
    const guard = attachPageErrorGuard(page)

    // 1. Public legal pages are readable anonymously with zero errors.
    await page.goto('/privacy')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.locator('article')).toContainText(/privasi|privacy/i)

    await page.goto('/terms')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.locator('article')).toContainText(/syarat|ketentuan|terms/i)

    // 2. Admin signs in and creates a new user with force_password_change = true.
    await loginToDashboard(page, { login: E2E_ADMIN_EMAIL, password: E2E_ADMIN_PASSWORD })

    const slug = uniqueToken('forcepw')
    const username = slug
    const email = `${slug}@e2e.example.test`
    const initialPassword = 'InitUserPass!2026'
    const rotatedPassword = 'NewSecurePass!2026'

    await page.goto('/admin/users/new')
    await expect(page.locator('input[name="username"]')).toBeVisible()
    await page.locator('input[name="username"]').fill(username)
    await page.locator('input[name="password"]').fill(initialPassword)
    await page.getByLabel(/Wajib ganti kata sandi|Force password change/i).check()
    await page.locator('input[name="first_name"]').fill('Budi')
    await page.locator('input[name="last_name"]').fill('Santoso')
    await page.locator('input[name="email"]').fill(email)

    await page.locator('button[type="submit"]').click()
    await expect(page).toHaveURL(/\/admin\/users(?:$|\?)/)
    await expect(page.getByText(email)).toBeVisible()

    // 3. Admin signs out; newly created user signs in with the temporary password.
    await logoutViaProfileMenu(page)
    await submitLoginForm(page, { login: username, password: initialPassword })

    // 4. Forced password change guard holds the session at /account/change-password.
    await expect(page).toHaveURL(/\/account\/change-password(?:$|\?)/)
    await expect(page.locator('input[name="current_password"]')).toBeVisible()

    // Direct navigation to /dashboard must stay blocked on /account/change-password.
    await page.goto('/dashboard')
    await expect(page).toHaveURL(/\/account\/change-password(?:$|\?)/)

    // 5. Complete password rotation and verify arrival at /dashboard.
    await page.locator('input[name="current_password"]').fill(initialPassword)
    await page.locator('input[name="new_password"]').fill(rotatedPassword)
    await page.locator('input[name="confirm_password"]').fill(rotatedPassword)
    await page.locator('form button[type="submit"]').click()

    await expect(page).toHaveURL(/\/dashboard(?:$|\?)/)
    await expect(page.getByRole('button', { name: /Menu profil|Profile menu/i })).toBeVisible()

    // 6. Sign out: old password is rejected, new password succeeds.
    await logoutViaProfileMenu(page)

    await submitLoginForm(page, { login: username, password: initialPassword })
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page).toHaveURL(/\/login(?:$|\?)/)

    await loginToDashboard(page, { login: username, password: rotatedPassword })

    guard.assertClean()
  })
})
