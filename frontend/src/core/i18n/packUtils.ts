import type { BuiltinLocale, TextDirection } from '../../api/types.ts'

export const LANGUAGE_PACK_SCHEMA_VERSION = 1
export const MAX_LANGUAGE_PACK_BYTES = 2 * 1024 * 1024
export const MAX_LANGUAGE_PACK_KEYS = 10_000

const LOCALE_CODE_PATTERN = /^[a-z]{2,3}(-[a-z0-9]{2,4})?$/
const BCP47_PATTERN = /^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8}){0,3}$/
const PLACEHOLDER_PATTERN = /\{([a-zA-Z0-9_]+)\}/g
const RTL_PRIMARY_SUBTAGS: ReadonlySet<string> = new Set(['ar', 'he', 'fa', 'ur'])

export interface LanguagePackMetaInput {
  readonly code: string
  readonly name: string
  readonly native_name: string
  readonly bcp47: string
  readonly dir?: TextDirection
}

export interface LanguagePackFileMeta {
  readonly code: string
  readonly name: string
  readonly native_name: string
  readonly bcp47: string
  readonly dir: TextDirection
}

export interface LanguagePackExportFile {
  readonly schema_version: typeof LANGUAGE_PACK_SCHEMA_VERSION
  readonly kind: 'full' | 'delta'
  readonly source_locale: BuiltinLocale
  readonly exported_at: string
  readonly meta: LanguagePackFileMeta
  readonly messages: Readonly<Record<string, string>>
}

export interface MissingKeysExportResult {
  readonly pack: LanguagePackExportFile
  readonly missingCount: number
  readonly totalCatalogKeys: number
}

export interface PlaceholderIssue {
  readonly key: string
  readonly expected: readonly string[]
  readonly found: readonly string[]
  readonly missing: readonly string[]
  readonly extra: readonly string[]
  readonly sourceText: string
  readonly translatedText: string
}

export type PackFileErrorCode =
  | 'too_large'
  | 'invalid_json'
  | 'missing_messages'
  | 'too_many_keys'
  | 'non_string_values'

export interface ImportedPackValidation {
  readonly ok: boolean
  readonly fileError?: PackFileErrorCode
  readonly nonStringKeys: readonly string[]
  readonly meta: {
    readonly code: string
    readonly name: string
    readonly nativeName: string
    readonly bcp47: string
    readonly dir: TextDirection
  }
  readonly totalCatalogKeys: number
  readonly translatedCount: number
  readonly missingCount: number
  readonly unknownKeyCount: number
  readonly placeholderErrorCount: number
  readonly coveragePercent: number
  readonly placeholderIssues: readonly PlaceholderIssue[]
  /** All valid known keys (non-empty strings), including those with placeholder warnings. */
  readonly sanitizedMessages: Readonly<Record<string, string>>
  /** All valid known keys EXCLUDING any key with missing or altered placeholders. */
  readonly safeMessages: Readonly<Record<string, string>>
}

/** Reports whether `code` matches strict lowercase BCP-47 (`ja`, `ar`, `zh-cn`). */
export function isValidLocaleCode(code: string): boolean {
  return LOCALE_CODE_PATTERN.test(code.trim())
}

/** Reports whether `tag` is a valid BCP-47 formatter tag (`ar-SA`, `ja-JP`, `zh-Hans-CN`). */
export function isValidBcp47Tag(tag: string): boolean {
  return BCP47_PATTERN.test(tag.trim())
}

/** Reports whether `code` is one of the two built-in locales (`id` or `en`). */
export function isBuiltinLocaleCode(code: string): code is BuiltinLocale {
  const normalized = code.trim().toLowerCase()
  return normalized === 'id' || normalized === 'en'
}

/** Auto-detects RTL for Arabic, Hebrew, Persian, and Urdu (including regional variants). */
export function detectLocaleDirection(code: string): TextDirection {
  const primary = code.trim().toLowerCase().split('-')[0] ?? ''
  return RTL_PRIMARY_SUBTAGS.has(primary) ? 'rtl' : 'ltr'
}

/** Extracts the deduplicated sorted set of `{placeholder}` token names from a message template. */
export function extractPlaceholders(template: string): readonly string[] {
  const tokens = new Set<string>()
  for (const match of template.matchAll(PLACEHOLDER_PATTERN)) {
    const token = match[1]
    if (token !== undefined) {
      tokens.add(token)
    }
  }
  return [...tokens].sort()
}

function normalizeMeta(input?: Partial<LanguagePackMetaInput>): LanguagePackFileMeta {
  const code = (input?.code ?? '').trim().toLowerCase()
  const dir: TextDirection =
    input?.dir === 'ltr' || input?.dir === 'rtl' ? input.dir : detectLocaleDirection(code)
  return {
    code,
    name: (input?.name ?? '').trim(),
    native_name: (input?.native_name ?? '').trim(),
    bcp47: (input?.bcp47 ?? code).trim(),
    dir,
  }
}

/**
 * Builds a complete JSON export pack containing every key from the active code
 * catalog (`idMessages` or `enMessages`). Any newly added UI string in code is
 * automatically included without maintaining a separate list.
 */
export function buildFullExportPack(
  catalog: Readonly<Record<string, string>>,
  sourceLocale: BuiltinLocale,
  targetMeta?: Partial<LanguagePackMetaInput>,
  nowIso: string = new Date().toISOString(),
): LanguagePackExportFile {
  const keys = Object.keys(catalog).sort()
  const messages: Record<string, string> = {}
  for (const key of keys) {
    const val = catalog[key]
    if (val !== undefined) {
      messages[key] = val
    }
  }
  const fallbackMeta: Partial<LanguagePackMetaInput> =
    targetMeta ??
    (sourceLocale === 'en'
      ? { code: 'en', name: 'English', native_name: 'English', bcp47: 'en-US', dir: 'ltr' }
      : {
          code: 'id',
          name: 'Indonesian',
          native_name: 'Bahasa Indonesia',
          bcp47: 'id-ID',
          dir: 'ltr',
        })
  return {
    schema_version: LANGUAGE_PACK_SCHEMA_VERSION,
    kind: 'full',
    source_locale: sourceLocale,
    exported_at: nowIso,
    meta: normalizeMeta(fallbackMeta),
    messages,
  }
}

/**
 * Compares the active code catalog against `existingMessages` of a custom
 * language pack and exports ONLY keys missing (or blank) in that pack.
 * Ideal for incremental delta translation with AI after new features ship.
 */
export function buildMissingKeysExportPack(
  catalog: Readonly<Record<string, string>>,
  existingMessages: Readonly<Record<string, string>>,
  sourceLocale: BuiltinLocale,
  targetMeta: LanguagePackMetaInput,
  nowIso: string = new Date().toISOString(),
): MissingKeysExportResult {
  const catalogKeys = Object.keys(catalog).sort()
  const missing: Record<string, string> = {}
  let missingCount = 0

  for (const key of catalogKeys) {
    const existing = existingMessages[key]
    if (existing === undefined || existing.trim() === '') {
      const sourceText = catalog[key]
      if (sourceText !== undefined) {
        missing[key] = sourceText
        missingCount++
      }
    }
  }

  return {
    pack: {
      schema_version: LANGUAGE_PACK_SCHEMA_VERSION,
      kind: 'delta',
      source_locale: sourceLocale,
      exported_at: nowIso,
      meta: normalizeMeta(targetMeta),
      messages: missing,
    },
    missingCount,
    totalCatalogKeys: catalogKeys.length,
  }
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function emptyValidationFailure(
  fileError: PackFileErrorCode,
  totalCatalogKeys: number,
  nonStringKeys: readonly string[] = [],
): ImportedPackValidation {
  return {
    ok: false,
    fileError,
    nonStringKeys,
    meta: { code: '', name: '', nativeName: '', bcp47: '', dir: 'ltr' },
    totalCatalogKeys,
    translatedCount: 0,
    missingCount: totalCatalogKeys,
    unknownKeyCount: 0,
    placeholderErrorCount: 0,
    coveragePercent: 0,
    placeholderIssues: [],
    sanitizedMessages: {},
    safeMessages: {},
  }
}

/**
 * Validates an imported language pack JSON string (either full or delta, or a
 * flat key->string map) against the active code catalog, detecting non-string
 * values, unknown/obsolete keys, coverage metrics, and broken `{placeholder}`
 * tokens produced by AI translation tools.
 */
export function validateImportedPack(
  rawText: string,
  catalog: Readonly<Record<string, string>>,
  byteSize?: number,
): ImportedPackValidation {
  const catalogKeys = Object.keys(catalog)
  const totalCatalogKeys = catalogKeys.length
  const effectiveBytes = byteSize ?? new TextEncoder().encode(rawText).byteLength
  if (effectiveBytes > MAX_LANGUAGE_PACK_BYTES) {
    return emptyValidationFailure('too_large', totalCatalogKeys)
  }

  let parsed: unknown
  try {
    parsed = JSON.parse(rawText) as unknown
  } catch {
    return emptyValidationFailure('invalid_json', totalCatalogKeys)
  }
  if (!isPlainObject(parsed)) {
    return emptyValidationFailure('invalid_json', totalCatalogKeys)
  }

  let rawMessages: unknown
  let rawMeta: Record<string, unknown> | null = null
  if ('messages' in parsed) {
    rawMessages = parsed['messages']
    if (isPlainObject(parsed['meta'])) {
      rawMeta = parsed['meta']
    }
  } else {
    // Also accept a flat object `{ "nav.home": "..." }` if a user pasted raw messages.
    rawMessages = parsed
  }

  if (!isPlainObject(rawMessages)) {
    return emptyValidationFailure('missing_messages', totalCatalogKeys)
  }

  const entries = Object.entries(rawMessages)
  if (entries.length > MAX_LANGUAGE_PACK_KEYS) {
    return emptyValidationFailure('too_many_keys', totalCatalogKeys)
  }

  const nonStringKeys: string[] = []
  for (const [key, value] of entries) {
    if (typeof value !== 'string') {
      nonStringKeys.push(key)
    }
  }
  if (nonStringKeys.length > 0) {
    return emptyValidationFailure('non_string_values', totalCatalogKeys, nonStringKeys)
  }

  const codeRaw = typeof rawMeta?.['code'] === 'string' ? rawMeta['code'].trim().toLowerCase() : ''
  const nameRaw = typeof rawMeta?.['name'] === 'string' ? rawMeta['name'].trim() : ''
  const nativeRaw =
    typeof rawMeta?.['native_name'] === 'string' ? rawMeta['native_name'].trim() : ''
  const bcp47Raw = typeof rawMeta?.['bcp47'] === 'string' ? rawMeta['bcp47'].trim() : codeRaw
  const dirRaw = rawMeta?.['dir']
  const dir: TextDirection =
    dirRaw === 'ltr' || dirRaw === 'rtl' ? dirRaw : detectLocaleDirection(codeRaw)

  const sanitizedMessages: Record<string, string> = {}
  const safeMessages: Record<string, string> = {}
  const placeholderIssues: PlaceholderIssue[] = []
  let unknownKeyCount = 0
  let translatedCount = 0

  for (const [key, value] of entries) {
    if (typeof value !== 'string') {
      continue
    }
    const sourceText = catalog[key]
    if (sourceText === undefined) {
      unknownKeyCount++
      continue
    }
    if (value.trim() === '') {
      continue
    }

    sanitizedMessages[key] = value
    translatedCount++

    const expected = extractPlaceholders(sourceText)
    const found = extractPlaceholders(value)
    const expectedSet = new Set(expected)
    const foundSet = new Set(found)
    const missing = expected.filter((token) => !foundSet.has(token))
    const extra = found.filter((token) => !expectedSet.has(token))

    if (missing.length > 0 || extra.length > 0) {
      placeholderIssues.push({
        key,
        expected,
        found,
        missing,
        extra,
        sourceText,
        translatedText: value,
      })
    } else {
      safeMessages[key] = value
    }
  }

  const missingCount = Math.max(0, totalCatalogKeys - translatedCount)
  const coveragePercent =
    totalCatalogKeys === 0 ? 100 : Math.min(100, Math.round((translatedCount / totalCatalogKeys) * 100))

  return {
    ok: true,
    nonStringKeys: [],
    meta: {
      code: codeRaw,
      name: nameRaw,
      nativeName: nativeRaw,
      bcp47: bcp47Raw,
      dir,
    },
    totalCatalogKeys,
    translatedCount,
    missingCount,
    unknownKeyCount,
    placeholderErrorCount: placeholderIssues.length,
    coveragePercent,
    placeholderIssues,
    sanitizedMessages,
    safeMessages,
  }
}

/** Formats a pack object as clean 2-space indented JSON ready for AI translation or archival. */
export function serializeLanguagePackJson(pack: LanguagePackExportFile): string {
  return `${JSON.stringify(pack, null, 2)}\n`
}

/**
 * Generates a copy-paste prompt instructing an AI assistant to translate ONLY
 * string values inside `messages` while keeping keys and `{placeholder}` tokens
 * intact.
 */
export function buildAiTranslationPrompt(
  uiLocale: string,
  targetLanguageHint?: string,
): string {
  const target = targetLanguageHint !== undefined && targetLanguageHint.trim() !== ''
    ? targetLanguageHint.trim()
    : uiLocale === 'en'
      ? '<TARGET LANGUAGE, e.g. Japanese / Arabic / Sundanese>'
      : '<BAHASA TUJUAN, misal: Bahasa Jepang / Bahasa Arab / Bahasa Sunda>'

  if (uiLocale === 'en') {
    return [
      `Translate the attached elgo-lms UI language pack JSON into ${target}.`,
      '',
      'Strict rules:',
      '1. Output ONLY valid UTF-8 JSON with the exact same top-level structure ("schema_version", "meta", "messages").',
      '2. Update "meta.code" (lowercase BCP-47, e.g. "ja", "ar", "zh-cn"), "meta.name", "meta.native_name", "meta.bcp47" (e.g. "ja-JP", "ar-SA"), and "meta.dir" ("rtl" for Arabic/Hebrew/Persian/Urdu, otherwise "ltr").',
      '3. Translate ONLY the string values inside "messages". NEVER rename, remove, or reorder keys.',
      '4. Preserve EVERY {placeholder} token verbatim (e.g. {count}, {name}, {total}, {max}). NEVER translate placeholder names inside curly braces.',
      '5. Keep UI labels concise, natural for an academic LMS, and preserve HTML/punctuation conventions.',
    ].join('\n')
  }

  return [
    `Terjemahkan file JSON paket bahasa UI elgo-lms terlampir ke dalam ${target}.`,
    '',
    'Aturan ketat:',
    '1. Keluarkan HANYA JSON UTF-8 valid dengan struktur yang persis sama ("schema_version", "meta", "messages").',
    '2. Perbarui "meta.code" (kode BCP-47 huruf kecil, misal "ja", "ar", "su"), "meta.name", "meta.native_name", "meta.bcp47" (misal "ja-JP", "ar-SA"), dan "meta.dir" ("rtl" untuk Arab/Ibrani/Persia/Urdu, selain itu "ltr").',
    '3. Terjemahkan HANYA nilai (value) string di dalam "messages". JANGAN pernah mengubah nama key atau menghapus key.',
    '4. Pertahankan SETIAP token {placeholder} persis seperti aslinya (misal {count}, {name}, {total}, {max}). JANGAN pernah menerjemahkan kata di dalam kurung kurawal.',
    '5. Gunakan bahasa antarmuka pendidikan/LMS yang ringkas, alami, dan konsisten.',
  ].join('\n')
}
