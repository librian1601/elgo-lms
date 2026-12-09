import { AppShell } from './AppShell.tsx'

/**
 * Compatibility wrapper: public and authenticated catalog/course pages share
 * the unified Top Navigation Bar via AppShell.
 */
export function CatalogLayout() {
  return <AppShell />
}
