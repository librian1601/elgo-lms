import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  CornerDownRight,
  Eye,
  EyeOff,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, StatusIndicator, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useBookChapterMutations, useBookChaptersQuery } from '../hooks/useActivityQueries.ts'
import type { BookChapter } from '../types.ts'
import {
  filterVisibleChapters,
  numberBookChapters,
  resolveActiveChapter,
} from '../utils/bookChapters.ts'
import { editBookChapterRoute, newBookChapterRoute } from '../utils/format.ts'

export interface BookViewProps {
  readonly courseId: string
  readonly activityId: string
  readonly initialChapters?: readonly BookChapter[]
  readonly canManage: boolean
  readonly effectiveEditMode: boolean
}

/**
 * Two-column editorial Book reader (Table of Contents + SafeContent reading
 * canvas with Previous/Next chapter navigation). When Edit Mode is ON, authors
 * see hidden chapters alongside Add, Edit, Hide/Show, Reorder, and Delete tools.
 * Loaded lazily in its own chunk via ActivityRegistryView.
 */
export function BookView({
  courseId,
  activityId,
  initialChapters,
  canManage,
  effectiveEditMode,
}: BookViewProps) {
  const { t, locale, formatNumber } = useI18n()
  const [searchParams, setSearchParams] = useSearchParams()
  const returnTo = useReturnToState()
  const articleRef = useRef<HTMLElement>(null)

  const chaptersQuery = useBookChaptersQuery(activityId, initialChapters)
  const { update, remove, reorder } = useBookChapterMutations(activityId)
  const [deleting, setDeleting] = useState<BookChapter | null>(null)
  const [togglingId, setTogglingId] = useState<string | null>(null)

  const canEditChapters = canManage && effectiveEditMode
  const allChapters = useMemo(
    () => (chaptersQuery.data?.items ?? []).toSorted((a, b) => a.position - b.position),
    [chaptersQuery.data?.items],
  )
  const visibleChapters = useMemo(
    () => filterVisibleChapters(allChapters, canEditChapters),
    [allChapters, canEditChapters],
  )
  const entries = useMemo(() => numberBookChapters(visibleChapters), [visibleChapters])

  const requestedChapterId = searchParams.get('chapter')
  const { active, prev, next } = useMemo(
    () => resolveActiveChapter(entries, requestedChapterId),
    [entries, requestedChapterId],
  )

  const selectChapter = (chapterId: string, scrollToTop = false) => {
    setSearchParams(
      (current) => {
        const nextParams = new URLSearchParams(current)
        nextParams.set('chapter', chapterId)
        return nextParams
      },
      { replace: false },
    )
    if (scrollToTop && articleRef.current !== null) {
      const reduced =
        typeof window !== 'undefined' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches
      articleRef.current.scrollIntoView({
        behavior: reduced ? 'auto' : 'smooth',
        block: 'start',
      })
    }
  }

  const move = (index: number, offset: -1 | 1) => {
    const nextOrder = [...allChapters]
    const current = nextOrder[index]
    const target = nextOrder[index + offset]
    if (current === undefined || target === undefined) {
      return
    }
    nextOrder[index] = target
    nextOrder[index + offset] = current
    reorder.mutate(nextOrder)
  }

  const toggleHidden = async (chapter: BookChapter) => {
    setTogglingId(chapter.id)
    try {
      await update.mutateAsync({
        chapterId: chapter.id,
        body: { hidden: !chapter.hidden },
      })
    } finally {
      setTogglingId(null)
    }
  }

  const handleConfirmDelete = async () => {
    if (deleting === null) {
      return
    }
    const deletedId = deleting.id
    await remove.mutateAsync(deletedId)
    if (requestedChapterId === deletedId) {
      setSearchParams(
        (current) => {
          const nextParams = new URLSearchParams(current)
          nextParams.delete('chapter')
          return nextParams
        },
        { replace: true },
      )
    }
  }

  if (chaptersQuery.isPending && allChapters.length === 0) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('activity.book.loading')}
      </p>
    )
  }

  if (chaptersQuery.isError && allChapters.length === 0) {
    return (
      <ErrorNotice
        message={toFormError(chaptersQuery.error, {}, {}, locale).message}
        onRetry={() => void chaptersQuery.refetch()}
      />
    )
  }

  if (allChapters.length === 0) {
    return (
      <section className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
        <p className="max-w-prose text-sm text-text-muted">
          {canEditChapters
            ? t('activity.book.emptyTeacher')
            : canManage
              ? t('activity.book.emptyTeacherEditHint')
              : t('activity.book.emptyStudent')}
        </p>
        {canEditChapters && (
          <div>
            <Link
              to={newBookChapterRoute(courseId, activityId)}
              state={returnTo}
              className={buttonClassName('primary', 'sm')}
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('activity.book.addChapter')}</span>
            </Link>
          </div>
        )}
      </section>
    )
  }

  if (entries.length === 0 || active === null) {
    return (
      <section className="rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
        <p className="max-w-prose text-sm text-text-muted">
          {canManage ? t('activity.book.allHiddenHint') : t('activity.book.emptyStudent')}
        </p>
      </section>
    )
  }

  const chapterCountLabel =
    entries.length === 1
      ? t('activity.book.chapterCountOne')
      : t('activity.book.chapterCount', { count: formatNumber(entries.length) })

  return (
    <div className="space-y-4">
      {reorder.isError && <ErrorNotice message={t('activity.book.reorderError')} />}
      {update.isError && <ErrorNotice message={t('activity.book.visibilityError')} />}

      <div className="grid gap-6 lg:grid-cols-[19rem_minmax(0,1fr)] lg:items-start">
        {/* Table of Contents */}
        <aside
          aria-label={t('activity.book.tocAria')}
          className="overflow-hidden rounded-md border border-border bg-surface shadow-card lg:sticky lg:top-20"
        >
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3.5">
            <div className="min-w-0">
              <h2 className="font-display text-base font-medium text-foreground">
                {t('activity.book.tocTitle')}
              </h2>
              <p className="text-xs tabular-nums text-text-muted">{chapterCountLabel}</p>
            </div>
            {canEditChapters && (
              <Link
                to={newBookChapterRoute(courseId, activityId)}
                state={returnTo}
                className={buttonClassName('primary', 'sm')}
              >
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('activity.book.addChapter')}</span>
              </Link>
            )}
          </div>

          <ol className="divide-y divide-border">
            {entries.map((entry, index) => {
              const { chapter } = entry
              const isActive = chapter.id === active.chapter.id
              const isToggling = togglingId === chapter.id

              return (
                <li
                  key={chapter.id}
                  className={cn(
                    'px-2 py-1.5 transition-colors',
                    isActive && 'bg-surface-muted/75',
                  )}
                >
                  <button
                    type="button"
                    aria-current={isActive ? 'page' : undefined}
                    onClick={() => selectChapter(chapter.id, true)}
                    className={cn(
                      'flex w-full cursor-pointer items-start gap-2 rounded-sm px-2 py-1.5 text-start text-sm transition-colors',
                      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                      chapter.is_subchapter && 'ps-6',
                      isActive
                        ? 'font-semibold text-primary'
                        : 'text-foreground hover:bg-surface-muted/80',
                      chapter.hidden && 'opacity-75',
                    )}
                  >
                    {chapter.is_subchapter && (
                      <CornerDownRight
                        className="mt-0.5 h-3.5 w-3.5 shrink-0 text-text-muted"
                        aria-hidden="true"
                      />
                    )}
                    <span className="mt-0.5 shrink-0 font-mono text-xs tabular-nums text-text-muted">
                      {entry.number}
                    </span>
                    <span className="min-w-0 flex-1 wrap-anywhere leading-snug">
                      {chapter.title}
                    </span>
                  </button>

                  {chapter.hidden && (
                    <div className={cn('px-2 pb-1', chapter.is_subchapter && 'ps-6')}>
                      <StatusIndicator label={t('course.sections.hiddenBadge')} />
                    </div>
                  )}

                  {canEditChapters && (
                    <div
                      className={cn(
                        'flex flex-wrap items-center gap-0.5 px-1 pt-0.5',
                        chapter.is_subchapter && 'ps-5',
                      )}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={index === 0 || reorder.isPending}
                        aria-label={t('activity.book.moveUpAria', { title: chapter.title })}
                        onClick={() => move(index, -1)}
                      >
                        <ChevronUp className="h-3.5 w-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={index === entries.length - 1 || reorder.isPending}
                        aria-label={t('activity.book.moveDownAria', { title: chapter.title })}
                        onClick={() => move(index, 1)}
                      >
                        <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={isToggling}
                        aria-label={
                          chapter.hidden
                            ? t('activity.book.showChapterAria', { title: chapter.title })
                            : t('activity.book.hideChapterAria', { title: chapter.title })
                        }
                        onClick={() => void toggleHidden(chapter)}
                      >
                        {chapter.hidden ? (
                          <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                        ) : (
                          <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                        )}
                      </Button>
                      <Link
                        to={editBookChapterRoute(courseId, activityId, chapter.id)}
                        state={returnTo}
                        aria-label={t('activity.book.editChapterAria', { title: chapter.title })}
                        className={buttonClassName('ghost', 'sm')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                      </Link>
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={t('activity.book.deleteChapterAria', { title: chapter.title })}
                        onClick={() => setDeleting(chapter)}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      </Button>
                    </div>
                  )}
                </li>
              )
            })}
          </ol>
        </aside>

        {/* Chapter Reading Canvas */}
        <article
          ref={articleRef}
          className="min-w-0 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8"
        >
          <header className="flex flex-wrap items-start justify-between gap-4 border-b border-border pb-5">
            <div className="min-w-0 space-y-1.5">
              <p className="font-mono text-xs tabular-nums text-text-muted">
                {active.chapter.is_subchapter
                  ? t('activity.book.subchapterLabel', { number: active.number })
                  : t('activity.book.chapterLabel', { number: active.number })}
              </p>
              <h2 className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground">
                {active.chapter.title}
              </h2>
              {active.chapter.hidden && (
                <StatusIndicator label={t('course.sections.hiddenBadge')} />
              )}
            </div>

            {canEditChapters && (
              <Link
                to={editBookChapterRoute(courseId, activityId, active.chapter.id)}
                state={returnTo}
                className={buttonClassName('secondary', 'sm')}
              >
                <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('activity.book.editChapter')}</span>
              </Link>
            )}
          </header>

          <div className="py-6">
            {active.chapter.content_html.trim() === '' ? (
              <p className="text-sm text-text-muted">{t('activity.book.emptyChapterContent')}</p>
            ) : (
              <SafeContent content={active.chapter.content_html} format="html" />
            )}
          </div>

          {(prev !== null || next !== null) && (
            <nav
              aria-label={t('activity.book.chapterNavAria')}
              className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5"
            >
              {prev !== null ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => selectChapter(prev.chapter.id, true)}
                  className="max-w-full"
                >
                  <ChevronLeft className="h-4 w-4 shrink-0 rtl:rotate-180" aria-hidden="true" />
                  <span className="truncate">
                    {t('activity.book.prevChapter')}: {prev.number} {prev.chapter.title}
                  </span>
                </Button>
              ) : (
                <span />
              )}

              {next !== null && (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => selectChapter(next.chapter.id, true)}
                  className="ms-auto max-w-full"
                >
                  <span className="truncate">
                    {t('activity.book.nextChapter')}: {next.number} {next.chapter.title}
                  </span>
                  <ChevronRight className="h-4 w-4 shrink-0 rtl:rotate-180" aria-hidden="true" />
                </Button>
              )}
            </nav>
          )}
        </article>
      </div>

      {deleting !== null && (
        <ConfirmDialog
          title={t('activity.book.deleteTitle')}
          confirmLabel={t('activity.book.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.book.deleteForbidden') }}
          onConfirm={handleConfirmDelete}
          onClose={() => setDeleting(null)}
        >
          <p>{t('activity.book.deleteBody', { title: deleting.title })}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
