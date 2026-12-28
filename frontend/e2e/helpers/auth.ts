import { expect } from '@playwright/test'
import type { Page } from '@playwright/test'

export interface Credentials {
  readonly login: string
  readonly password: string
}

/** Signs in through the /login UI form without asserting the landing route. */
export async function submitLoginForm(page: Page, creds: Credentials): Promise<void> {
  await page.goto('/login')
  const loginInput = page.locator('input[name="login"]')
  await expect(loginInput).toBeVisible()
  await loginInput.fill(creds.login)
  await page.locator('input[name="password"]').fill(creds.password)
  await page.locator('form button[type="submit"]').click()
}

/** Signs in through the UI and waits until the authenticated dashboard renders. */
export async function loginToDashboard(page: Page, creds: Credentials): Promise<void> {
  await submitLoginForm(page, creds)
  await expect(page).toHaveURL(/\/dashboard(?:$|\?)/)
  await expect(page.getByRole('button', { name: /Menu profil|Profile menu/i })).toBeVisible()
}

/** Signs out via the desktop profile menu and waits for /login. */
export async function logoutViaProfileMenu(page: Page): Promise<void> {
  await page.getByRole('button', { name: /Menu profil|Profile menu/i }).click()
  await page.getByRole('menuitem', { name: /Keluar|Sign out/i }).click()
  await expect(page).toHaveURL(/\/login(?:$|\?)/)
  await expect(page.locator('input[name="login"]')).toBeVisible()
}
