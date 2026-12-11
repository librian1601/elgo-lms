import { useEffect, useId, useState } from 'react'
import { Link } from 'react-router'
import { Button, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import { useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'

const PAGE_SIZE = 10
const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

/** The search text, once typing pauses. */
function useSettled(value: string, delayMs = 300): string {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setSettled(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return settled
}

export interface QuestionPickerDialogProps {
  readonly courseId: string
  /** Questions already in the quiz. */
  readonly included: ReadonlySet<string>
  readonly onAdd: (questions: readonly Question[]) => void
  readonly onClose: () => void
}

/** Picks questions from the course's bank, across pages and filters. */
export function QuestionPickerDialog({
  courseId,
  included,
  onAdd,
  onClose,
}: QuestionPickerDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const listId = useId()
  const [search, setSearch] = useState('')
  const [kind, setKind] = useState('')
  const [page, setPage] = useState(1)
  const settledSearch = useSettled(search.trim())
  // Kept in the order picked, whatever page each came from.
  const [picked, setPicked] = useState<ReadonlyMap<string, Question>>(new Map())
  const query = useQuestionsQuery(courseId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(isQuestionKind(kind) ? { kind } : {}),
    ...(settledSearch !== '' ? { search: settledSearch } : {}),
  })
  const items = query.data?.items ?? []
  const filtered = kind !== '' || settledSearch !== ''

  const kindOptions = [
    { value: '', label: t('quiz.bank.allKinds') },
    ...QUESTION_KINDS.map((value) => ({ value, label: getQuestionKindLabel(value, locale) })),
  ]

  const toggle = (question: Question) => {
    setPicked((current) => {
      const next = new Map(current)
      if (next.has(question.id)) {
        next.delete(question.id)
      } else {
        next.set(question.id, question)
      }
      return next
    })
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.picker.title')}
      description={t('quiz.picker.desc')}
      size="lg"
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={picked.size === 0}
            onClick={() => {
              onAdd([...picked.values()])
              onClose()
            }}
          >
            {picked.size === 0
              ? t('quiz.picker.addEmpty')
              : t('quiz.picker.addCount', { count: formatNumber(picked.size) })}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div role="search" className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem]">
          <Input
            aria-label={t('quiz.bank.searchAria')}
            name="picker-search"
            type="search"
            placeholder={t('quiz.bank.searchPlaceholder')}
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
            autoComplete="off"
            maxLength={200}
          />
          <Select
            aria-label={t('quiz.bank.filterKindAria')}
            name="picker-kind"
            value={kind}
            options={kindOptions}
            onChange={(event) => {
              setKind(event.target.value)
              setPage(1)
            }}
          />
        </div>

        {query.isError && (
          <ErrorNotice
            message={toFormError(query.error, undefined, undefined, locale).message}
            onRetry={() => void query.refetch()}
          />
        )}

        {query.isPending ? (
          <p aria-live="polite" className="py-6 text-sm text-text-muted">
            {t('quiz.bank.loading')}
          </p>
        ) : items.length === 0 ? (
          <div className="space-y-2 py-6 text-sm text-text-muted">
            <p>{filtered ? t('quiz.bank.emptyFiltered') : t('quiz.picker.emptyBank')}</p>
            {!filtered && (
              <Link
                to={`/courses/${encodeURIComponent(courseId)}?tab=questions`}
                className="font-medium text-primary underline-offset-4 hover:underline"
              >
                {t('quiz.picker.openBankLink')}
              </Link>
            )}
          </div>
        ) : (
          <ul
            id={listId}
            aria-label={t('quiz.picker.listAria')}
            className="divide-y divide-border border-y border-border"
          >
            {items.map((question) => {
              const already = included.has(question.id)
              const inputId = `${listId}-${question.id}`
              return (
                <li key={question.id}>
                  <label
                    htmlFor={inputId}
                    className="flex cursor-pointer items-start gap-3 px-1 py-3 has-disabled:cursor-not-allowed"
                  >
                    <input
                      id={inputId}
                      type="checkbox"
                      className="mt-1 h-4 w-4 shrink-0 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
                      checked={already || picked.has(question.id)}
                      disabled={already}
                      onChange={() => toggle(question)}
                    />
                    <span className="min-w-0 flex-1 space-y-1">
                      {/* A label holds phrasing content only: the prompt as
                          plain text, escaped like SafeContent's text format. */}
                      <span className="line-clamp-2 text-sm wrap-anywhere whitespace-pre-wrap text-foreground">
                        {question.prompt}
                      </span>
                      <span className="flex flex-wrap gap-x-3 text-xs text-text-muted">
                        <span>{getQuestionKindLabel(question.kind, locale)}</span>
                        <span className="font-mono tabular-nums">
                          {formatScore(question.default_points, locale)} {t('quiz.pointsUnit')}
                        </span>
                        {already && <span>{t('quiz.picker.alreadyInQuiz')}</span>}
                        {question.tags.length > 0 && (
                          <span translate="no">{question.tags.map((tag) => `#${tag}`).join(' ')}</span>
                        )}
                      </span>
                    </span>
                  </label>
                </li>
              )
            })}
          </ul>
        )}

        <Pagination
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          busy={query.isFetching}
          onPageChange={setPage}
        />
      </div>
    </Dialog>
  )
}
