import { expect } from '@playwright/test'
import type { Page } from '@playwright/test'

export interface PageErrorGuard {
  readonly assertClean: () => void
}

/** Captures uncaught runtime page errors on a Playwright page so tests fail immediately on JS crashes. */
export function attachPageErrorGuard(page: Page): PageErrorGuard {
  const errors: string[] = []
  page.on('pageerror', (error) => {
    errors.push(error.stack ?? error.message)
  })
  return {
    assertClean: () => {
      expect(errors, `Unexpected uncaught pageerror(s):\n${errors.join('\n')}`).toEqual([])
    },
  }
}
