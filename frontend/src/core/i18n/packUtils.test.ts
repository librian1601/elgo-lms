import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  buildAiTranslationPrompt,
  buildFullExportPack,
  buildMissingKeysExportPack,
  detectLocaleDirection,
  extractPlaceholders,
  isBuiltinLocaleCode,
  isValidLocaleCode,
  LANGUAGE_PACK_SCHEMA_VERSION,
  MAX_LANGUAGE_PACK_BYTES,
  validateImportedPack,
} from './packUtils.ts'

const SAMPLE_CATALOG: Readonly<Record<string, string>> = {
  'common.save': 'Simpan',
  'common.showingRange': 'Menampilkan {start}–{end} dari {total}',
  'nav.home': 'Beranda',
  'quiz.bank.count': '{count} soal',
}

describe('packUtils code, direction, and placeholder helpers', () => {
  it('validates lowercase BCP-47 codes and detects built-in & RTL languages', () => {
    assert.equal(isValidLocaleCode('ja'), true)
    assert.equal(isValidLocaleCode('ar-sa'), true)
    assert.equal(isValidLocaleCode('zh-cn'), true)
    assert.equal(isValidLocaleCode('AR'), false)
    assert.equal(isValidLocaleCode('../ar'), false)
    assert.equal(isValidLocaleCode('en_US'), false)

    assert.equal(isBuiltinLocaleCode('id'), true)
    assert.equal(isBuiltinLocaleCode('en'), true)
    assert.equal(isBuiltinLocaleCode('ja'), false)

    assert.equal(detectLocaleDirection('ar'), 'rtl')
    assert.equal(detectLocaleDirection('ar-sa'), 'rtl')
    assert.equal(detectLocaleDirection('he'), 'rtl')
    assert.equal(detectLocaleDirection('fa'), 'rtl')
    assert.equal(detectLocaleDirection('ur-pk'), 'rtl')
    assert.equal(detectLocaleDirection('ja'), 'ltr')
    assert.equal(detectLocaleDirection('id'), 'ltr')
  })

  it('extracts sorted unique placeholder names', () => {
    assert.deepEqual(
      extractPlaceholders('Menampilkan {start}–{end} dari {total} ({total} total)'),
      ['end', 'start', 'total'],
    )
    assert.deepEqual(extractPlaceholders('Teks biasa tanpa placeholder'), [])
  })
})

describe('buildFullExportPack and buildMissingKeysExportPack', () => {
  it('exports all catalog keys in deterministic order for full template export', () => {
    const pack = buildFullExportPack(SAMPLE_CATALOG, 'id', undefined, '2026-12-20T00:00:00Z')
    assert.equal(pack.schema_version, LANGUAGE_PACK_SCHEMA_VERSION)
    assert.equal(pack.kind, 'full')
    assert.equal(pack.source_locale, 'id')
    assert.equal(pack.meta.code, 'id')
    assert.equal(pack.meta.dir, 'ltr')
    assert.deepEqual(Object.keys(pack.messages), [
      'common.save',
      'common.showingRange',
      'nav.home',
      'quiz.bank.count',
    ])
  })

  it('exports only untranslated or blank keys for delta missing-keys export', () => {
    const existing = {
      'common.save': 'حفظ',
      'nav.home': '   ',
    }
    const delta = buildMissingKeysExportPack(
      SAMPLE_CATALOG,
      existing,
      'id',
      { code: 'ar', name: 'Arabic', native_name: 'العربية', bcp47: 'ar-SA' },
      '2026-12-20T00:00:00Z',
    )
    assert.equal(delta.pack.kind, 'delta')
    assert.equal(delta.pack.meta.dir, 'rtl')
    assert.equal(delta.totalCatalogKeys, 4)
    assert.equal(delta.missingCount, 3)
    assert.deepEqual(Object.keys(delta.pack.messages), [
      'common.showingRange',
      'nav.home',
      'quiz.bank.count',
    ])
    assert.equal(delta.pack.messages['common.save'], undefined)
  })
})

describe('validateImportedPack', () => {
  it('detects missing or AI-renamed placeholders and builds safeMessages excluding broken keys', () => {
    const imported = JSON.stringify({
      schema_version: 1,
      meta: {
        code: 'ar',
        name: 'Arabic',
        native_name: 'العربية',
        bcp47: 'ar-SA',
      },
      messages: {
        'common.save': 'حفظ',
        // AI mistakenly translated {total} -> {jumlah} and dropped {end}:
        'common.showingRange': 'عرض {start} من {jumlah}',
        'quiz.bank.count': '{count} أسئلة',
        'legacy.removed.key': 'Should be ignored safely',
      },
    })

    const result = validateImportedPack(imported, SAMPLE_CATALOG)
    assert.equal(result.ok, true)
    assert.equal(result.meta.code, 'ar')
    assert.equal(result.meta.dir, 'rtl') // Auto-detected RTL
    assert.equal(result.totalCatalogKeys, 4)
    assert.equal(result.translatedCount, 3)
    assert.equal(result.missingCount, 1) // nav.home missing
    assert.equal(result.unknownKeyCount, 1) // legacy.removed.key ignored
    assert.equal(result.placeholderErrorCount, 1)
    assert.equal(result.coveragePercent, 75)

    assert.equal(result.placeholderIssues.length, 1)
    assert.equal(result.placeholderIssues[0]?.key, 'common.showingRange')
    assert.deepEqual(result.placeholderIssues[0]?.missing, ['end', 'total'])
    assert.deepEqual(result.placeholderIssues[0]?.extra, ['jumlah'])

    // sanitizedMessages has all 3 known keys; safeMessages excludes the broken placeholder key.
    assert.equal(Object.keys(result.sanitizedMessages).length, 3)
    assert.deepEqual(result.safeMessages, {
      'common.save': 'حفظ',
      'quiz.bank.count': '{count} أسئلة',
    })
    assert.equal(result.sanitizedMessages['legacy.removed.key'], undefined)
  })

  it('rejects oversize files, invalid JSON, and non-string message values', () => {
    const oversize = validateImportedPack('{}', SAMPLE_CATALOG, MAX_LANGUAGE_PACK_BYTES + 1)
    assert.equal(oversize.ok, false)
    assert.equal(oversize.fileError, 'too_large')

    const malformed = validateImportedPack('{not json', SAMPLE_CATALOG)
    assert.equal(malformed.ok, false)
    assert.equal(malformed.fileError, 'invalid_json')

    const nonString = validateImportedPack(
      JSON.stringify({ messages: { 'nav.home': 123, 'common.save': ['bad'] } }),
      SAMPLE_CATALOG,
    )
    assert.equal(nonString.ok, false)
    assert.equal(nonString.fileError, 'non_string_values')
    assert.deepEqual(nonString.nonStringKeys, ['nav.home', 'common.save'])
  })

  it('builds localized AI translation instructions mentioning placeholders', () => {
    const idPrompt = buildAiTranslationPrompt('id', 'Bahasa Jepang')
    const enPrompt = buildAiTranslationPrompt('en', 'Japanese')
    assert.ok(idPrompt.includes('Bahasa Jepang') && idPrompt.includes('{placeholder}'))
    assert.ok(enPrompt.includes('Japanese') && enPrompt.includes('{placeholder}'))
  })
})
