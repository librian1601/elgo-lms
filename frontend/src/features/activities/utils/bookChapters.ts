import type { BookChapter } from '../types.ts'

export interface NumberedBookChapter {
  readonly chapter: BookChapter
  /** Hierarchical display number, e.g. "1", "1.1", "1.2", "2". */
  readonly number: string
  readonly displayIndex: number
}

/**
 * Returns chapters in display position order. When `includeHidden` is false
 * (reading view or students), hidden chapters are excluded.
 */
export function filterVisibleChapters(
  chapters: readonly BookChapter[],
  includeHidden: boolean,
): readonly BookChapter[] {
  const ordered = chapters.toSorted((a, b) => a.position - b.position)
  return includeHidden ? ordered : ordered.filter((chapter) => !chapter.hidden)
}

/** Assigns clean two-level academic numbering (1, 1.1, 1.2, 2, ...). */
export function numberBookChapters(
  chapters: readonly BookChapter[],
): readonly NumberedBookChapter[] {
  let major = 0
  let minor = 0
  return chapters.map((chapter, displayIndex) => {
    if (chapter.is_subchapter) {
      minor += 1
      return {
        chapter,
        number: `${major}.${minor}`,
        displayIndex,
      }
    }
    major += 1
    minor = 0
    return {
      chapter,
      number: String(major),
      displayIndex,
    }
  })
}

export interface ActiveBookChapterSelection {
  readonly active: NumberedBookChapter | null
  readonly prev: NumberedBookChapter | null
  readonly next: NumberedBookChapter | null
  readonly activeIndex: number
}

/** Resolves the active chapter from `?chapter=<id>`, falling back to the first chapter. */
export function resolveActiveChapter(
  entries: readonly NumberedBookChapter[],
  requestedId: string | null,
): ActiveBookChapterSelection {
  if (entries.length === 0) {
    return { active: null, prev: null, next: null, activeIndex: -1 }
  }
  const foundIndex =
    requestedId !== null && requestedId !== ''
      ? entries.findIndex((entry) => entry.chapter.id === requestedId)
      : -1
  const activeIndex = foundIndex >= 0 ? foundIndex : 0
  return {
    active: entries[activeIndex] ?? null,
    prev: activeIndex > 0 ? (entries[activeIndex - 1] ?? null) : null,
    next: activeIndex < entries.length - 1 ? (entries[activeIndex + 1] ?? null) : null,
    activeIndex,
  }
}
