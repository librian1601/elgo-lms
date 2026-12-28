import { randomBytes } from 'node:crypto'

export const E2E_BASE_URL = process.env['E2E_BASE_URL'] ?? 'http://127.0.0.1:18090'
export const E2E_ADMIN_EMAIL = process.env['E2E_ADMIN_EMAIL'] ?? 'e2e-admin@elgo.local'
export const E2E_ADMIN_USERNAME = process.env['E2E_ADMIN_USERNAME'] ?? 'e2eadmin'
export const E2E_ADMIN_PASSWORD = process.env['E2E_ADMIN_PASSWORD'] ?? 'E2eAdminPass!2026'

export function uniqueToken(prefix: string): string {
  return `${prefix}${randomBytes(4).toString('hex')}`
}
