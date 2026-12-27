import { ArrowRight, ChevronDown, ChevronUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { moveItem } from '../feedback/guards.ts'
import { MAX_PAGES, pageType, summarizeJump } from '../lesson/guards.ts'
import type { LessonBranch, LessonPage } from '../lesson/types.ts'
import { useLessonPageMutations, useLessonPagesQuery } from '../lesson/useLessonQueries.ts'
import { editLessonPageRoute, formatScore, newLessonPageRoute } from '../utils/format.ts'

function JumpText({
  branch,
  pages,
}: {
  readonly branch: LessonBranch
  readonly pages: readonly LessonPage[]
}) {
  const { t } = useI18n()
  const jump = summarizeJump(branch, pages)
  switch (jump.kind) {
    case 'next':
      return t('activity.lesson.jump_next_page')
    case 'previous':
      return t('activity.lesson.jump_previous_page')
    case 'this':
      return t('activity.lesson.jump_this_page')
    case 'end':
      return t('activity.lesson.jump_end_of_lesson')
    case 'page':
      return t('activity.lesson.jumpToPage', { number: jump.number, title: jump.title })
    case 'missing':
      return t('activity.lesson.jumpMissing')
  }
}

function BranchList({
  page,
  pages,
}: {
  readonly page: LessonPage
  readonly pages: readonly LessonPage[]
}) {
  const { t, locale } = useI18n()
  if (page.branches.length === 0) {
    return (
      <p className="flex flex-wrap items-center gap-x-2 text-sm text-text-muted">
        <span>{t('activity.lesson.continue')}</span>
        <ArrowRight className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
        <span>{t('activity.lesson.jump_next_page')}</span>
      </p>
    )
  }
  return (
    <ul className="space-y-1.5 text-sm">
      {page.branches.map((branch) => (
        <li key={branch.id} className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
          <span className="min-w-0 wrap-anywhere text-foreground">
            {page.question_type === 'short_text'
              ? (branch.answer_text ?? t('activity.lesson.anyOtherAnswer'))
              : branch.label}
          </span>
          <ArrowRight
            className="h-3.5 w-3.5 shrink-0 text-text-muted rtl:rotate-180"
            role="img"
            aria-label={t('activity.lesson.leadsTo')}
          />
          <span className="min-w-0 wrap-anywhere text-text-muted">
            <JumpText branch={branch} pages={pages} />
          </span>
          {branch.is_correct && (
            <StatusIndicator label={t('activity.lesson.correctLabel')} tone="success" />
          )}
          {branch.score > 0 && (
            <span className="text-xs text-text-muted tabular-nums">
              {t('activity.lesson.points', { points: formatScore(branch.score, locale) })}
            </span>
          )}
        </li>
      ))}
    </ul>
  )
}

export interface LessonPagesPanelProps {
  readonly courseId: string
  readonly activityId: string
}

/** The map of a lesson: its pages, and where every button and answer leads. */
export function LessonPagesPanel({ courseId, activityId }: LessonPagesPanelProps) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const query = useLessonPagesQuery(activityId)
  const { reorder, remove } = useLessonPageMutations(activityId)
  const [deleting, setDeleting] = useState<LessonPage | null>(null)

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.lesson.pagesLoading')}
      </p>
    )
  }

  const pages = query.data.items
  const move = (index: number, offset: -1 | 1) => {
    const ordered = moveItem(pages, index, offset)
    if (ordered !== null) {
      reorder.mutate(ordered)
    }
  }

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.lesson.pagesHeading')}
        </h2>
        {pages.length < MAX_PAGES && (
          <Link
            to={newLessonPageRoute(courseId, activityId)}
            state={returnTo}
            className={buttonClassName('primary', 'sm')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('activity.lesson.addPage')}</span>
          </Link>
        )}
      </div>

      {reorder.isError && <ErrorNotice message={t('activity.lesson.reorderFailed')} />}

      {pages.length === 0 ? (
        <p className="max-w-prose text-sm text-text-muted">{t('activity.lesson.pagesEmpty')}</p>
      ) : (
        <ol className="divide-y divide-border">
          {pages.map((page, index) => (
            <li
              key={page.id}
              className="flex flex-col gap-3 py-4 first:pt-1 last:pb-1 sm:flex-row sm:items-start sm:justify-between"
            >
              <div className="min-w-0 space-y-2">
                <div className="space-y-0.5">
                  <h3 className="text-sm font-semibold wrap-anywhere text-foreground">
                    {index + 1}. {page.title}
                  </h3>
                  <p className="text-xs text-text-muted">
                    {[
                      page.kind === 'content'
                        ? t('activity.lesson.kindContent')
                        : `${t('activity.lesson.kindQuestion')} · ${t(`activity.lesson.type_${pageType(page)}`)}`,
                      ...(page.answer_count > 0
                        ? [t('activity.lesson.answerCount', { count: page.answer_count })]
                        : []),
                    ].join(' · ')}
                  </p>
                </div>
                <BranchList page={page} pages={pages} />
              </div>

              <div className="flex shrink-0 items-center gap-0.5">
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={index === 0 || reorder.isPending}
                  aria-label={t('activity.lesson.movePageUp', { title: page.title })}
                  onClick={() => move(index, -1)}
                >
                  <ChevronUp className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={index === pages.length - 1 || reorder.isPending}
                  aria-label={t('activity.lesson.movePageDown', { title: page.title })}
                  onClick={() => move(index, 1)}
                >
                  <ChevronDown className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Link
                  to={editLessonPageRoute(courseId, activityId, page.id)}
                  state={returnTo}
                  aria-label={t('activity.lesson.editPage', { title: page.title })}
                  className={buttonClassName('ghost', 'sm')}
                >
                  <Pencil className="h-4 w-4" aria-hidden="true" />
                </Link>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  aria-label={t('activity.lesson.deletePage', { title: page.title })}
                  onClick={() => setDeleting(page)}
                >
                  <Trash2 className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>
            </li>
          ))}
        </ol>
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('activity.lesson.deletePageTitle')}
          confirmLabel={t('activity.lesson.deletePageTitle')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.lesson.pageForbidden') }}
          errorByCode={{
            lesson_page_has_answers: t('activity.lesson.errPageAnswered'),
            lesson_page_referenced: t('activity.lesson.errPageReferenced'),
          }}
          onConfirm={async () => {
            await remove.mutateAsync(deleting.id)
          }}
          onClose={() => setDeleting(null)}
        >
          <p>{t('activity.lesson.deletePageBody')}</p>
          <p className="font-medium wrap-anywhere">{deleting.title}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
