import type { HomepageLayout, HomepageStats, PortalHomepage } from './types.ts'

// Runtime checks of the home page responses. They import nothing that needs
// Vite, so the node test runner can load them.

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isListOf(value: unknown, isItem: (item: unknown) => boolean): boolean {
  return Array.isArray(value) && value.every(isItem)
}

function isWidget(value: unknown): boolean {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['type'] === 'string' &&
    typeof value['hidden'] === 'boolean' &&
    isRecord(value['props'])
  )
}

function isColumn(value: unknown): boolean {
  return isRecord(value) && isListOf(value['widgets'], isWidget)
}

function isSection(value: unknown): boolean {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['layout'] === 'string' &&
    typeof value['surface'] === 'string' &&
    typeof value['hidden'] === 'boolean' &&
    isListOf(value['columns'], isColumn)
  )
}

/** The server checks the properties of each widget before it stores them. */
export function isHomepageLayout(value: unknown): value is HomepageLayout {
  return isRecord(value) && value['schema_version'] === 1 && isListOf(value['sections'], isSection)
}

export function isHomepageStats(value: unknown): value is HomepageStats {
  return isRecord(value) && Object.values(value).every((count) => typeof count === 'number')
}

export function isNullableText(value: unknown): value is string | null {
  return value === null || typeof value === 'string'
}

export function isPortalHomepage(value: unknown): value is PortalHomepage {
  return (
    isRecord(value) &&
    typeof value['is_custom'] === 'boolean' &&
    isNullableText(value['published_at']) &&
    (value['layout'] === null || isHomepageLayout(value['layout'])) &&
    (value['stats'] === undefined || isHomepageStats(value['stats']))
  )
}
