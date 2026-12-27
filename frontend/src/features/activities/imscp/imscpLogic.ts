import { ApiError } from '../../../api/types.ts'
import type { ActivitiesTranslationKey } from '../../../core/i18n/locales/activities.id.ts'
import type { PackageLaunch, PackageTocItem } from './types.ts'

/** Asked for this long before a launch token expires. */
const RENEW_BEFORE_MS = 5 * 60_000
/** Shortest pause between two attempts to renew a token. */
const RENEW_RETRY_MS = 60_000
/** A token this close to its end is not used for another page. */
const EXPIRY_MARGIN_MS = 45_000

export interface TocRow {
  readonly id: string
  readonly title: string
  /** Null for a heading, which opens nothing. */
  readonly href: string | null
  readonly depth: number
}

export interface TocPage extends TocRow {
  readonly href: string
}

/** The table of contents as a list in reading order, each row with its depth. */
export function flattenToc(items: readonly PackageTocItem[], depth = 0): readonly TocRow[] {
  return items.flatMap((item) => [
    { id: item.id, title: item.title, href: item.href, depth },
    ...flattenToc(item.items, depth + 1),
  ])
}

/** The rows that open a page: what Previous and Next step through. */
export function tocPages(rows: readonly TocRow[]): readonly TocPage[] {
  return rows.filter((row): row is TocPage => row.href !== null)
}

export interface PagePosition {
  readonly index: number
  readonly current: TocPage
  readonly previous: TocPage | null
  readonly next: TocPage | null
}

/** Where to be: the page asked for, else the last one read, else the first. */
export function resolvePage(
  pages: readonly TocPage[],
  ...candidates: readonly (string | null)[]
): PagePosition | null {
  const wanted = candidates.find((id) => id !== null && pages.some((page) => page.id === id))
  const index = Math.max(
    pages.findIndex((page) => page.id === wanted),
    0,
  )
  const current = pages[index]
  if (current === undefined) {
    return null
  }
  return { index, current, previous: pages[index - 1] ?? null, next: pages[index + 1] ?? null }
}

export function countVisited(pages: readonly TocPage[], visited: readonly string[]): number {
  const ids = new Set(visited)
  return pages.filter((page) => ids.has(page.id)).length
}

/** The address of a page for the frame; `href` arrives escaped. */
export function packagePageUrl(
  apiBaseUrl: string,
  launch: Pick<PackageLaunch, 'base_path'>,
  href: string,
): string {
  return `${apiBaseUrl}${launch.base_path}${href}`
}

/** How long to wait before asking for the next token. */
export function renewDelay(expiresAt: string, now: number): number {
  const delay = Date.parse(expiresAt) - RENEW_BEFORE_MS - now
  return Number.isNaN(delay) ? RENEW_RETRY_MS : Math.max(delay, RENEW_RETRY_MS)
}

/**
 * The launch for the frame. A new token does not reload the page someone is
 * reading: it takes over with the next page, a new revision, or the end of the
 * token in use.
 */
export function selectLaunch(
  inUse: PackageLaunch | null,
  latest: PackageLaunch,
  now: number,
): PackageLaunch {
  const usable =
    inUse !== null &&
    inUse.revision_id === latest.revision_id &&
    Date.parse(inUse.expires_at) - EXPIRY_MARGIN_MS > now
  return usable ? inUse : latest
}

export type PackageFileProblem = 'missing' | 'wrong_type' | 'empty' | 'too_large'

/** H5P packages are ZIP files with a name of their own. */
export type PackageExtension = 'zip' | 'h5p'

/** What can be told about a package before it is uploaded. */
export function checkPackageFile(
  file: Pick<File, 'name' | 'size'> | null,
  limitBytes: number,
  extension: PackageExtension = 'zip',
): PackageFileProblem | null {
  if (file === null) {
    return 'missing'
  }
  // Browsers disagree on the MIME type of a ZIP file, so the name decides.
  if (!file.name.trim().toLowerCase().endsWith(`.${extension}`)) {
    return 'wrong_type'
  }
  if (file.size === 0) {
    return 'empty'
  }
  return file.size > limitBytes ? 'too_large' : null
}

const PROBLEM_KEYS: Readonly<Record<string, ActivitiesTranslationKey>> = {
  package_invalid_zip: 'activity.package.errInvalidZip',
  package_too_large: 'activity.package.errTooLarge',
  package_unsafe_path: 'activity.package.errUnsafePath',
  package_unsafe_entry: 'activity.package.errUnsafeEntry',
  package_forbidden_file: 'activity.package.errForbiddenFile',
  package_too_many_files: 'activity.package.errTooManyFiles',
  package_expands_too_much: 'activity.package.errExpandsTooMuch',
  package_unsafe_xml: 'activity.package.errUnsafeXml',
  package_manifest_missing: 'activity.package.errManifestMissing',
  package_manifest_invalid: 'activity.package.errManifestInvalid',
  package_broken_reference: 'activity.package.errBrokenReference',
  package_no_entry: 'activity.package.errNoEntry',
  package_not_scorm: 'activity.package.errNotScorm',
  package_no_sco: 'activity.package.errNoSco',
  package_not_h5p: 'activity.package.errNotH5p',
  package_h5p_invalid: 'activity.package.errH5pInvalid',
  package_library_missing: 'activity.package.errLibraryMissing',
  package_library_cycle: 'activity.package.errLibraryCycle',
}

export interface PackageProblem {
  readonly key: ActivitiesTranslationKey
  /** The file or reference at fault, if the server named one. */
  readonly subject: string | null
}

/** Explains why the server refused a package, or null for any other error. */
export function describePackageProblem(error: unknown): PackageProblem | null {
  if (!(error instanceof ApiError) || !Object.hasOwn(PROBLEM_KEYS, error.code)) {
    return null
  }
  const key = PROBLEM_KEYS[error.code]
  if (key === undefined) {
    return null
  }
  // The server's reason reads "what is wrong: which file".
  const reason = error.details?.['file'] ?? ''
  const split = reason.indexOf(': ')
  return { key, subject: split < 0 ? null : reason.slice(split + 2) }
}
