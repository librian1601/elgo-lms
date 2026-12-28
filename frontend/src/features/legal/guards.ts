import type { LegalPage, LegalPageList, LegalPageSlug } from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isLegalPageSlug(value: unknown): value is LegalPageSlug {
  return value === 'privacy' || value === 'terms'
}

export function isLegalPage(value: unknown): value is LegalPage {
  return (
    isRecord(value) &&
    isLegalPageSlug(value['slug']) &&
    typeof value['title_id'] === 'string' &&
    typeof value['title_en'] === 'string' &&
    typeof value['content_html_id'] === 'string' &&
    typeof value['content_html_en'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isLegalPageList(value: unknown): value is LegalPageList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isLegalPage)
  )
}
