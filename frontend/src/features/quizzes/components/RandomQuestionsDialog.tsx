import { useMemo, useState } from 'react'
import { Button, Checkbox, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuestionCategoriesQuery, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { QuizQuestion, QuizSection, QuizSlotInput } from '../types.ts'
import { getQuestionKindLabel, MAX_POINTS, parsePoints } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { remainingInPool, suggestedPoints } from '../utils/quizSlots.ts'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'
import { SectionSelect } from './SectionSelect.tsx'

const MATCHING_PAGE_SIZE = 10
const SHOW_ALL_LIMIT = 500

export interface RandomQuestionsDialogProps {
  readonly courseId: string
  /** The quiz's slots now, to tell how many questions a pool has left. */
  readonly slots: readonly QuizQuestion[]
  /** How many more slots the quiz takes. */
  readonly room: number
  /** The quiz's sub-tests, in order; without any, there is no target to choose. */
  readonly sections: readonly QuizSection[]
  readonly initialSectionId: string | null
  readonly errorByCode: Readonly<Record<string, string>>
  readonly onAdd: (slots: readonly QuizSlotInput[], sectionId: string | null) => Promise<void>
  readonly onClose: () => void
}

/** Adds slots that each draw a different question from a bank category per attempt. */
export function RandomQuestionsDialog({
  courseId,
  slots,
  room,
  sections,
  initialSectionId,
  errorByCode,
  onAdd,
  onClose,
}: RandomQuestionsDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const categoriesQuery = useQuestionCategoriesQuery(courseId)
  const categories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data])
  const [chosen, setChosen] = useState('')
  const [includeSubcategories, setIncludeSubcategories] = useState(true)
  const [countText, setCountText] = useState('1')
  // Null until typed: what the questions of the category are worth in the bank.
  const [typedPoints, setTypedPoints] = useState<string | null>(null)
  const [sectionId, setSectionId] = useState(initialSectionId)
  const [page, setPage] = useState(1)
  const [showAll, setShowAll] = useState(false)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const categoryOptions = useMemo(
    () => questionCategorySelectOptions(flattenQuestionCategories(categories), { showCounts: true }),
    [categories],
  )
  const categoryNameById = useMemo(
    () => new Map(categories.map((cat) => [cat.id, cat.name])),
    [categories],
  )
  const fixedQuestionIds = useMemo(
    () =>
      new Set(
        slots
          .map((slot) => slot.question_id)
          .filter((id): id is string => id !== undefined && id !== ''),
      ),
    [slots],
  )

  const categoryId =
    chosen !== ''
      ? chosen
      : (categories.find((category) => category.is_default)?.id ?? categories[0]?.id ?? '')

  const bank = useQuestionsQuery(
    courseId,
    {
      limit: showAll ? SHOW_ALL_LIMIT : MATCHING_PAGE_SIZE,
      offset: showAll ? 0 : (page - 1) * MATCHING_PAGE_SIZE,
      category_id: categoryId,
      include_subcategories: includeSubcategories,
    },
    categoryId !== '',
  )
  const matchingItems = bank.data?.items ?? []
  const matchingTotal = bank.data?.total ?? 0
  const pointsText = typedPoints ?? String(suggestedPoints(matchingItems))
  const available =
    bank.data === undefined
      ? null
      : remainingInPool(bank.data.total, slots, categories, categoryId, includeSubcategories)
  const most = available === null ? room : Math.min(room, available)

  const submit = async () => {
    setError(null)
    const count = Number(countText.trim())
    const points = parsePoints(pointsText)
    const problems: Record<string, string> = {}
    if (!Number.isInteger(count) || count < 1 || count > most) {
      problems['count'] =
        most < 1
          ? t('quiz.random.errNoneLeft')
          : t('quiz.random.errCount', { max: formatNumber(most) })
    }
    if (points === null) {
      problems['points'] = `${formatScore(0.01, locale)}–${formatScore(MAX_POINTS, locale)}`
    }
    setFieldErrors(problems)
    if (Object.keys(problems).length > 0 || points === null || categoryId === '') {
      return
    }
    setPending(true)
    try {
      await onAdd(
        Array.from({ length: count }, () => ({
          slot_type: 'random' as const,
          random_category_id: categoryId,
          random_include_subcategories: includeSubcategories,
          points,
        })),
        sectionId,
      )
      onClose()
    } catch (cause: unknown) {
      setError(
        toFormError(cause, { 403: t('quiz.settings.forbidden') }, errorByCode, locale).message,
      )
      setPending(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.random.title')}
      description={t('quiz.random.desc')}
      size="lg"
      preventClose={pending}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            loading={pending}
            disabled={categoryId === '' || most < 1}
            onClick={() => void submit()}
          >
            {pending ? t('common.saving') : t('quiz.random.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        {error !== null && <ErrorNotice message={error} />}
        {categoriesQuery.isError && (
          <ErrorNotice
            message={toFormError(categoriesQuery.error, undefined, undefined, locale).message}
            onRetry={() => void categoriesQuery.refetch()}
          />
        )}

        <div className="space-y-4">
          {sections.length > 0 && (
            <SectionSelect sections={sections} value={sectionId} onChange={setSectionId} />
          )}
          <Select
            label={t('quiz.random.category')}
            name="random_category_id"
            value={categoryId}
            options={categoryOptions}
            disabled={categoryOptions.length === 0}
            onChange={(event) => {
              setChosen(event.target.value)
              setPage(1)
            }}
          />
          <Checkbox
            label={t('quiz.random.includeSubcategories')}
            checked={includeSubcategories}
            onChange={(event) => {
              setIncludeSubcategories(event.target.checked)
              setPage(1)
            }}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label={t('quiz.random.count')}
              name="count"
              type="number"
              inputMode="numeric"
              min={1}
              max={Math.max(1, most)}
              mono
              value={countText}
              onChange={(event) => setCountText(event.target.value)}
              error={fieldErrors['count']}
              hint={
                available === null
                  ? t('quiz.random.availableLoading')
                  : t('quiz.random.available', { count: formatNumber(available) })
              }
              autoComplete="off"
            />
            <Input
              label={t('quiz.random.points')}
              name="points"
              inputMode="decimal"
              mono
              value={pointsText}
              onChange={(event) => setTypedPoints(event.target.value)}
              error={fieldErrors['points']}
              hint={t('quiz.random.pointsHint')}
              autoComplete="off"
            />
          </div>
        </div>

        {categoryId !== '' && (
          <section
            aria-labelledby="random-matching-heading"
            className="space-y-3 border-t border-border pt-4"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3
                id="random-matching-heading"
                className="text-sm font-medium text-foreground tabular-nums"
              >
                {t('quiz.random.matchingTitle', { total: formatNumber(matchingTotal) })}
              </h3>
              {(matchingTotal > MATCHING_PAGE_SIZE || showAll) && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={bank.isFetching}
                  onClick={() => {
                    setShowAll((current) => !current)
                    setPage(1)
                  }}
                >
                  {showAll
                    ? t('quiz.picker.showPaginated')
                    : t('quiz.picker.showAll', { total: formatNumber(matchingTotal) })}
                </Button>
              )}
            </div>

            {bank.isError && (
              <ErrorNotice
                message={toFormError(bank.error, undefined, undefined, locale).message}
                onRetry={() => void bank.refetch()}
              />
            )}

            {bank.isPending ? (
              <p aria-live="polite" className="py-4 text-sm text-text-muted">
                {t('quiz.bank.loading')}
              </p>
            ) : matchingItems.length === 0 ? (
              <p className="py-4 text-sm text-text-muted">{t('quiz.random.matchingEmpty')}</p>
            ) : (
              <>
                <ul
                  aria-label={t('quiz.random.listAria')}
                  className="max-h-64 divide-y divide-border overflow-y-auto border-y border-border"
                >
                  {matchingItems.map((question) => {
                    const isFixed = fixedQuestionIds.has(question.id)
                    const catName =
                      question.category_id !== undefined
                        ? categoryNameById.get(question.category_id)
                        : undefined
                    return (
                      <li
                        key={question.id}
                        className="flex items-start justify-between gap-3 px-1 py-2.5"
                      >
                        <div className="min-w-0 flex-1 space-y-1">
                          <SafeContent
                            content={question.prompt}
                            format="markdown"
                            className="line-clamp-2 max-w-none text-sm [&_img]:max-h-12 [&_p]:m-0"
                          />
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                            {catName !== undefined && includeSubcategories && (
                              <span className="rounded-sm border border-border bg-surface-muted px-1.5 py-0.5">
                                {catName}
                              </span>
                            )}
                            <span>{getQuestionKindLabel(question.kind, locale)}</span>
                            <span className="font-mono tabular-nums">
                              {formatScore(question.default_points, locale)} {t('quiz.pointsUnit')}
                            </span>
                            {isFixed && <span>{t('quiz.random.alreadyFixed')}</span>}
                          </div>
                        </div>
                        <QuestionPreviewButton courseId={courseId} questionId={question.id} />
                      </li>
                    )
                  })}
                </ul>

                {showAll && matchingTotal > SHOW_ALL_LIMIT && (
                  <p className="text-xs text-text-muted">
                    {t('quiz.picker.showAllCapNote', {
                      shown: formatNumber(matchingItems.length),
                      total: formatNumber(matchingTotal),
                    })}
                  </p>
                )}

                {!showAll && (
                  <Pagination
                    page={page}
                    pageSize={MATCHING_PAGE_SIZE}
                    total={matchingTotal}
                    busy={bank.isFetching}
                    onPageChange={setPage}
                  />
                )}
              </>
            )}
          </section>
        )}
      </div>
    </Dialog>
  )
}
