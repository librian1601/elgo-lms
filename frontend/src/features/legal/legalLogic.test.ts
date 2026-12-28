import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isLegalPage, isLegalPageList, isLegalPageSlug } from './guards.ts'
import {
  isLegalDraftDirty,
  legalDraftOf,
  resolveLegalPageCopy,
  toUpdateLegalRequest,
  validateLegalDraft,
} from './legalLogic.ts'
import type { LegalPage } from './types.ts'

const SAMPLE_PAGE: LegalPage = {
  slug: 'privacy',
  title_id: 'Kebijakan Privasi',
  title_en: 'Privacy Policy',
  content_html_id: '<p>Kami menjaga privasi data akademik Anda.</p>',
  content_html_en: '<p>We protect your academic data.</p>',
  updated_at: '2026-12-27T10:00:00Z',
}

describe('legal guards', () => {
  it('accepts only privacy and terms slugs and validates DTO shapes', () => {
    assert.equal(isLegalPageSlug('privacy'), true)
    assert.equal(isLegalPageSlug('terms'), true)
    assert.equal(isLegalPageSlug('cookies'), false)
    assert.equal(isLegalPageSlug(null), false)

    assert.equal(isLegalPage(SAMPLE_PAGE), true)
    assert.equal(isLegalPage({ ...SAMPLE_PAGE, slug: 'other' }), false)
    assert.equal(isLegalPage({ ...SAMPLE_PAGE, updated_at: 123 }), false)

    assert.equal(isLegalPageList({ items: [SAMPLE_PAGE] }), true)
    assert.equal(isLegalPageList({ items: [SAMPLE_PAGE, { bad: true }] }), false)
    assert.equal(isLegalPageList({ items: 'nope' }), false)
  })
})

describe('resolveLegalPageCopy', () => {
  it('picks Indonesian copy for id locales and English otherwise', () => {
    assert.deepEqual(resolveLegalPageCopy(SAMPLE_PAGE, 'id'), {
      title: SAMPLE_PAGE.title_id,
      contentHtml: SAMPLE_PAGE.content_html_id,
    })
    assert.deepEqual(resolveLegalPageCopy(SAMPLE_PAGE, 'id-ID'), {
      title: SAMPLE_PAGE.title_id,
      contentHtml: SAMPLE_PAGE.content_html_id,
    })
    assert.deepEqual(resolveLegalPageCopy(SAMPLE_PAGE, ''), {
      title: SAMPLE_PAGE.title_id,
      contentHtml: SAMPLE_PAGE.content_html_id,
    })
    assert.deepEqual(resolveLegalPageCopy(SAMPLE_PAGE, 'en'), {
      title: SAMPLE_PAGE.title_en,
      contentHtml: SAMPLE_PAGE.content_html_en,
    })
    assert.deepEqual(resolveLegalPageCopy(SAMPLE_PAGE, 'en-US'), {
      title: SAMPLE_PAGE.title_en,
      contentHtml: SAMPLE_PAGE.content_html_en,
    })
  })
})

describe('legal draft helpers', () => {
  it('tracks dirty state accurately across all four editable fields', () => {
    const initial = legalDraftOf(SAMPLE_PAGE)
    assert.equal(isLegalDraftDirty(initial, initial), false)
    assert.equal(isLegalDraftDirty({ ...initial, titleId: 'Judul Baru' }, initial), true)
    assert.equal(isLegalDraftDirty({ ...initial, titleEn: 'New Title' }, initial), true)
    assert.equal(
      isLegalDraftDirty({ ...initial, contentHtmlId: '<p>Diperbarui</p>' }, initial),
      true,
    )
    assert.equal(
      isLegalDraftDirty({ ...initial, contentHtmlEn: '<p>Updated</p>' }, initial),
      true,
    )
  })

  it('validates titles and non-empty HTML in both languages', () => {
    const initial = legalDraftOf(SAMPLE_PAGE)
    assert.deepEqual(validateLegalDraft(initial), {})

    assert.deepEqual(
      validateLegalDraft({
        titleId: '   ',
        titleEn: 'a'.repeat(201),
        contentHtmlId: '<p>&nbsp; </p>',
        contentHtmlEn: '<p><br></p>',
      }),
      {
        title_id: 'admin.legal.errTitleRequired',
        title_en: 'admin.legal.errTitleTooLong',
        content_html_id: 'admin.legal.errContentRequired',
        content_html_en: 'admin.legal.errContentRequired',
      },
    )

    // Image-only HTML counts as non-empty content.
    assert.deepEqual(
      validateLegalDraft({
        ...initial,
        contentHtmlId: '<p><img src="/uploads/legal.png" alt="Diagram"></p>',
      }),
      {},
    )
  })

  it('trims titles when building the update payload', () => {
    const payload = toUpdateLegalRequest({
      titleId: '  Kebijakan Privasi Baru  ',
      titleEn: '  Updated Privacy Policy  ',
      contentHtmlId: '<p>Isi ID</p>',
      contentHtmlEn: '<p>EN Body</p>',
    })
    assert.deepEqual(payload, {
      title_id: 'Kebijakan Privasi Baru',
      title_en: 'Updated Privacy Policy',
      content_html_id: '<p>Isi ID</p>',
      content_html_en: '<p>EN Body</p>',
    })
  })
})
