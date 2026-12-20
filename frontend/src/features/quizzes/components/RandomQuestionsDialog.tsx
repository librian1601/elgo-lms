import { useMemo, useState } from 'react'
import { Button, Checkbox, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuestionCategoriesQuery, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { QuizQuestion, QuizSlotInput } from '../types.ts'
import { MAX_POINTS, parsePoints } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { remainingInPool } from '../utils/quizSlots.ts'

export interface RandomQuestionsDialogProps {
  readonly courseId: string
  /** The quiz's slots now, to tell how many questions a pool has left. */
  readonly slots: readonly QuizQuestion[]
  /** How many more slots the quiz takes. */
  readonly room: number
  readonly errorByCode: Readonly<Record<string, string>>
  readonly onAdd: (slots: readonly QuizSlotInput[]) => Promise<void>
  readonly onClose: () => void
}

/** Adds slots that each draw a different question from a bank category per attempt. */
export function RandomQuestionsDialog({
  courseId,
  slots,
  room,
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
  const [pointsText, setPointsText] = useState('1')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const categoryOptions = useMemo(
    () => questionCategorySelectOptions(flattenQuestionCategories(categories), { showCounts: true }),
    [categories],
  )
  const categoryId =
    chosen !== ''
      ? chosen
      : (categories.find((category) => category.is_default)?.id ?? categories[0]?.id ?? '')
  const bank = useQuestionsQuery(
    courseId,
    {
      limit: 1,
      offset: 0,
      category_id: categoryId,
      include_subcategories: includeSubcategories,
    },
    categoryId !== '',
  )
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
      size="md"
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
      <div className="space-y-4">
        {error !== null && <ErrorNotice message={error} />}
        {categoriesQuery.isError && (
          <ErrorNotice
            message={toFormError(categoriesQuery.error, undefined, undefined, locale).message}
            onRetry={() => void categoriesQuery.refetch()}
          />
        )}
        <Select
          label={t('quiz.random.category')}
          name="random_category_id"
          value={categoryId}
          options={categoryOptions}
          disabled={categoryOptions.length === 0}
          onChange={(event) => setChosen(event.target.value)}
        />
        <Checkbox
          label={t('quiz.random.includeSubcategories')}
          checked={includeSubcategories}
          onChange={(event) => setIncludeSubcategories(event.target.checked)}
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
            onChange={(event) => setPointsText(event.target.value)}
            error={fieldErrors['points']}
            hint={t('quiz.random.pointsHint')}
            autoComplete="off"
          />
        </div>
      </div>
    </Dialog>
  )
}
