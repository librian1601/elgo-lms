import type { TranslationKey } from '../../core/i18n/locales/id.ts'
import type { LegalPage, UpdateLegalPageRequest } from './types.ts'

// Pure helpers for public & admin legal pages, free of Vite/React imports so
// node:test exercises them directly.

const MAX_LEGAL_TITLE_LEN = 200

export interface LegalPageDraft {
  readonly titleId: string
  readonly titleEn: string
  readonly contentHtmlId: string
  readonly contentHtmlEn: string
}

export type LegalDraftField = 'title_id' | 'title_en' | 'content_html_id' | 'content_html_en'
export type LegalDraftErrors = Readonly<Partial<Record<LegalDraftField, TranslationKey>>>

/** Resolves the title and HTML body matching the active interface locale. */
export function resolveLegalPageCopy(
  page: LegalPage,
  locale: string,
): { readonly title: string; readonly contentHtml: string } {
  const normalized = locale.trim().toLowerCase()
  const useIndonesian =
    normalized === '' || normalized === 'id' || normalized.startsWith('id-')
  return useIndonesian
    ? { title: page.title_id, contentHtml: page.content_html_id }
    : { title: page.title_en, contentHtml: page.content_html_en }
}

export function legalDraftOf(page: LegalPage): LegalPageDraft {
  return {
    titleId: page.title_id,
    titleEn: page.title_en,
    contentHtmlId: page.content_html_id,
    contentHtmlEn: page.content_html_en,
  }
}

export function isLegalDraftDirty(draft: LegalPageDraft, initial: LegalPageDraft): boolean {
  return (
    draft.titleId !== initial.titleId ||
    draft.titleEn !== initial.titleEn ||
    draft.contentHtmlId !== initial.contentHtmlId ||
    draft.contentHtmlEn !== initial.contentHtmlEn
  )
}

function isBlankHtml(html: string): boolean {
  if (/<img\b/i.test(html)) {
    return false
  }
  return html.replace(/<[^>]*>/g, '').replace(/&nbsp;/g, ' ').trim() === ''
}

function validateTitle(raw: string): TranslationKey | undefined {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return 'admin.legal.errTitleRequired'
  }
  if ([...trimmed].length > MAX_LEGAL_TITLE_LEN) {
    return 'admin.legal.errTitleTooLong'
  }
  return undefined
}

export function validateLegalDraft(draft: LegalPageDraft): LegalDraftErrors {
  const found: Readonly<Record<LegalDraftField, TranslationKey | undefined>> = {
    title_id: validateTitle(draft.titleId),
    title_en: validateTitle(draft.titleEn),
    content_html_id: isBlankHtml(draft.contentHtmlId)
      ? 'admin.legal.errContentRequired'
      : undefined,
    content_html_en: isBlankHtml(draft.contentHtmlEn)
      ? 'admin.legal.errContentRequired'
      : undefined,
  }
  return Object.fromEntries(Object.entries(found).filter(([, key]) => key !== undefined))
}

export function toUpdateLegalRequest(draft: LegalPageDraft): UpdateLegalPageRequest {
  return {
    title_id: draft.titleId.trim(),
    title_en: draft.titleEn.trim(),
    content_html_id: draft.contentHtmlId,
    content_html_en: draft.contentHtmlEn,
  }
}
