import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Checkbox, Input, Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { SiteLocale, TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import {
  useCreateCategoryMutation,
  useCreateItemMutation,
  useDeleteCategoryMutation,
  useDeleteItemMutation,
  useMoveItemsMutation,
  useUpdateCategoryMutation,
  useUpdateItemMutation,
} from '../hooks/useGradebookQueries.ts'
import type {
  GradebookItem,
  GradeCategory,
  GradeItem,
  UpdateGradeItemRequest,
} from '../types.ts'
import {
  formatPercent,
  formatScore,
  formatWeight,
  getSourceLabel,
  invalidField,
  MAX_CATEGORY_WEIGHT,
  MAX_ITEM_WEIGHT,
  MAX_NAME_LENGTH,
  MAX_SCORE_LIMIT,
  parseHundredths,
} from '../utils/format.ts'

type TranslateFn = (
  key: TranslationKey,
  params?: Readonly<Record<string, string | number>>,
) => string

/**
 * Tells the page whether a row holds edits not yet saved, so that leaving can
 * warn about them. Must keep its identity between renders.
 */
export type ReportDirty = (key: string, dirty: boolean) => void

function useReportDirty(report: ReportDirty, key: string, dirty: boolean): void {
  useEffect(() => {
    report(key, dirty)
  }, [report, key, dirty])
  // A deleted row takes its edits with it.
  useEffect(() => () => report(key, false), [report, key])
}

function checkName(field: string, value: string, t: TranslateFn): string {
  const trimmed = value.trim()
  if (trimmed === '') {
    throw invalidField(field, t('gradebook.settings.required'))
  }
  if ([...trimmed].length > MAX_NAME_LENGTH) {
    throw invalidField(field, t('gradebook.settings.maxChars', { max: MAX_NAME_LENGTH }))
  }
  return trimmed
}

/** Parses a number field; an empty one takes `empty` when given. */
function checkNumber(
  field: string,
  input: string,
  range: { readonly min: number; readonly max: number; readonly above?: boolean },
  t: TranslateFn,
  locale: SiteLocale,
  empty?: number,
): number {
  if (input.trim() === '' && empty !== undefined) {
    return empty
  }
  const value = parseHundredths(input)
  const tooLow = value !== null && (range.above === true ? value <= range.min : value < range.min)
  if (value === null || tooLow || value > range.max) {
    const params = {
      min: formatScore(range.min, locale),
      max: formatScore(range.max, locale),
    }
    throw invalidField(
      field,
      range.above === true
        ? t('gradebook.settings.rangeAbove', params)
        : t('gradebook.settings.rangeFrom', params),
    )
  }
  return value
}

const CATEGORY_WEIGHT = { min: 0, max: MAX_CATEGORY_WEIGHT }
const ITEM_WEIGHT = { min: 0, max: MAX_ITEM_WEIGHT }
const MAX_SCORE = { min: 0, max: MAX_SCORE_LIMIT, above: true }

/** Form state for one row: pending, the server's answer, and focus. */
function useRowForm() {
  const { t, locale } = useI18n()
  const formId = useId()
  const [error, setError] = useState<FormError | null>(null)
  const [pending, setPending] = useState(false)

  const run = async (action: () => Promise<void>) => {
    setPending(true)
    setError(null)
    try {
      await action()
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          {
            403: t('gradebook.settings.err403'),
            404: t('gradebook.settings.err404'),
          },
          {
            grade_item_sourced: t('gradebook.settings.errSourced'),
          },
          locale,
        ),
      )
      focusFirstInvalid(formId)
    } finally {
      setPending(false)
    }
  }

  return { formId, error, fields: error?.fields ?? NO_FIELD_ERRORS, pending, run }
}

function InlineConfirm({
  message,
  confirmLabel,
  pending,
  onConfirm,
  onCancel,
}: {
  readonly message: string
  readonly confirmLabel: string
  readonly pending: boolean
  readonly onConfirm: () => void
  readonly onCancel: () => void
}) {
  const { t } = useI18n()
  return (
    <div
      role="group"
      aria-label={message}
      className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-3 py-2 text-sm text-danger-foreground"
    >
      <span className="min-w-0 break-words">{message}</span>
      <span className="flex gap-2">
        {/* Focus lands on the safe choice. */}
        <Button size="sm" autoFocus onClick={onCancel} disabled={pending}>
          {t('common.cancel')}
        </Button>
        <Button size="sm" variant="danger" loading={pending} onClick={onConfirm}>
          {pending ? t('common.deleting') : confirmLabel}
        </Button>
      </span>
    </div>
  )
}

// Categories

function CategoryRow({
  courseId,
  category,
  total,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly category: GradeCategory
  readonly total: number
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const update = useUpdateCategoryMutation(courseId)
  const remove = useDeleteCategoryMutation(courseId)
  const form = useRowForm()
  const [name, setName] = useState(category.name)
  const [weight, setWeight] = useState(String(category.weight))
  const [confirming, setConfirming] = useState(false)
  const dirty = name !== category.name || weight !== String(category.weight)
  useReportDirty(onDirtyChange, `category:${category.id}`, dirty)

  const save = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.run(async () => {
      const saved = await update.mutateAsync({
        categoryId: category.id,
        body: {
          name: checkName('name', name, t),
          weight: checkNumber('weight', weight, CATEGORY_WEIGHT, t, locale, 0),
        },
      })
      setName(saved.name)
      setWeight(String(saved.weight))
    })
  }

  return (
    <li className="space-y-2 py-3">
      <form
        id={form.formId}
        noValidate
        onSubmit={save}
        className="grid grid-cols-[minmax(0,1fr)_6.5rem_auto] items-start gap-x-3 gap-y-2 sm:grid-cols-[minmax(0,1fr)_6.5rem_4.5rem_auto]"
      >
        <Input
          aria-label={t('gradebook.settings.catNameAria')}
          name="name"
          value={name}
          maxLength={MAX_NAME_LENGTH}
          autoComplete="off"
          onChange={(event) => setName(event.target.value)}
          error={form.fields['name']}
        />
        <Input
          aria-label={t('gradebook.settings.catWeightAria', { name: category.name })}
          name="weight"
          inputMode="decimal"
          mono
          autoComplete="off"
          value={weight}
          onChange={(event) => setWeight(event.target.value)}
          error={form.fields['weight']}
        />
        <p className="hidden h-9 items-center justify-end font-mono text-xs text-text-muted tabular-nums sm:flex">
          {total > 0 && category.weight > 0
            ? `${formatPercent((category.weight / total) * 100, locale)}%`
            : '—'}
        </p>
        <span className="flex gap-1">
          <Button
            type="submit"
            variant={dirty ? 'primary' : 'secondary'}
            disabled={!dirty}
            loading={form.pending}
          >
            {t('common.save')}
          </Button>
          <Button
            variant="ghost-danger"
            aria-label={t('gradebook.settings.catDeleteAria', { name: category.name })}
            onClick={() => setConfirming(true)}
          >
            <Trash2 className="h-4 w-4" aria-hidden="true" />
          </Button>
        </span>
      </form>
      {form.error !== null && <ErrorNotice message={form.error.message} />}
      {confirming && (
        <InlineConfirm
          message={t('gradebook.settings.catDeleteConfirmMsg', { name: category.name })}
          confirmLabel={t('gradebook.settings.catDeleteConfirmBtn')}
          pending={form.pending}
          onCancel={() => setConfirming(false)}
          onConfirm={() =>
            void form.run(async () => {
              await remove.mutateAsync(category.id)
            })
          }
        />
      )}
    </li>
  )
}

function NewCategoryForm({
  courseId,
  sortOrder,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly sortOrder: number
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const create = useCreateCategoryMutation(courseId)
  const form = useRowForm()
  const [name, setName] = useState('')
  const [weight, setWeight] = useState('')
  // A weight alone is not a category yet.
  useReportDirty(onDirtyChange, 'category:new', name.trim() !== '')

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.run(async () => {
      await create.mutateAsync({
        name: checkName('name', name, t),
        weight: checkNumber('weight', weight, CATEGORY_WEIGHT, t, locale, 0),
        sort_order: sortOrder,
      })
      setName('')
      setWeight('')
    })
  }

  return (
    <div className="space-y-2">
      <form
        id={form.formId}
        noValidate
        onSubmit={submit}
        className="grid grid-cols-[minmax(0,1fr)_6.5rem_auto] items-start gap-3"
      >
        <Input
          label={t('gradebook.settings.newCategoryLabel')}
          name="name"
          placeholder={t('gradebook.settings.newCategoryPlaceholder')}
          maxLength={MAX_NAME_LENGTH}
          autoComplete="off"
          value={name}
          onChange={(event) => setName(event.target.value)}
          error={form.fields['name']}
        />
        <Input
          label={t('gradebook.settings.colWeight')}
          name="weight"
          inputMode="decimal"
          mono
          placeholder="0"
          autoComplete="off"
          value={weight}
          onChange={(event) => setWeight(event.target.value)}
          error={form.fields['weight']}
        />
        <Button type="submit" className="mt-6.5" loading={form.pending}>
          {form.pending ? t('gradebook.settings.adding') : t('gradebook.settings.add')}
        </Button>
      </form>
      {form.error !== null && <ErrorNotice message={form.error.message} />}
    </div>
  )
}

export function CategoriesSection({
  courseId,
  categories,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly categories: readonly GradeCategory[]
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const headingId = useId()
  const total = categories.reduce((sum, category) => sum + category.weight, 0)
  const sortOrder = categories.reduce((last, category) => Math.max(last, category.sort_order + 1), 0)

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <div className="space-y-1">
        <h2 id={headingId} className="font-display text-lg font-medium text-foreground">
          {t('gradebook.settings.categoriesTitle')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">
          {t('gradebook.settings.categoriesDesc')}
        </p>
      </div>
      {categories.length > 0 && (
        <div>
          <div
            aria-hidden="true"
            className="grid grid-cols-[minmax(0,1fr)_6.5rem_auto] gap-x-3 border-b border-border pb-1.5 text-xs font-semibold text-text-muted sm:grid-cols-[minmax(0,1fr)_6.5rem_4.5rem_auto]"
          >
            <span>{t('gradebook.settings.colName')}</span>
            <span>{t('gradebook.settings.colWeight')}</span>
            <span className="hidden text-end sm:block">{t('gradebook.settings.colShare')}</span>
            <span />
          </div>
          <ul className="divide-y divide-border border-b border-border">
            {categories.map((category) => (
              <CategoryRow
                key={category.id}
                courseId={courseId}
                category={category}
                total={total}
                onDirtyChange={onDirtyChange}
              />
            ))}
          </ul>
          <p className="pt-2 text-xs text-text-muted">
            {t('gradebook.settings.totalWeight')}{' '}
            <span className="font-mono text-foreground tabular-nums">
              {formatWeight(total, locale)}
            </span>
            {total === 0 && t('gradebook.settings.totalWeightZeroHint')}
          </p>
        </div>
      )}
      <NewCategoryForm
        courseId={courseId}
        sortOrder={sortOrder}
        onDirtyChange={onDirtyChange}
      />
    </section>
  )
}

// Items

function categoryOptions(
  categories: readonly GradeCategory[],
  uncategorizedLabel: string,
): SelectOption[] {
  return [
    { value: '', label: uncategorizedLabel },
    ...categories.map((category) => ({ value: category.id, label: category.name })),
  ]
}

interface ItemDraft {
  readonly title: string
  readonly categoryId: string
  readonly weight: string
  readonly maxScore: string
  readonly hidden: boolean
}

function draftOf(item: GradeItem): ItemDraft {
  return {
    title: item.title,
    categoryId: item.category_id ?? '',
    weight: String(item.weight),
    maxScore: String(item.max_score),
    hidden: item.is_hidden,
  }
}

/** Only what changed, so a sourced item never sends its title. */
function changesOf(
  item: GradeItem,
  draft: ItemDraft,
  t: TranslateFn,
  locale: SiteLocale,
): UpdateGradeItemRequest {
  const manual = item.source_type === 'manual'
  const title = manual ? checkName('title', draft.title, t) : item.title
  const weight = checkNumber('weight', draft.weight, ITEM_WEIGHT, t, locale)
  const maxScore = checkNumber('max_score', draft.maxScore, MAX_SCORE, t, locale)
  return {
    ...(title !== item.title ? { title } : {}),
    ...(draft.categoryId !== (item.category_id ?? '')
      ? { category_id: draft.categoryId === '' ? null : draft.categoryId }
      : {}),
    ...(weight !== item.weight ? { weight } : {}),
    ...(maxScore !== item.max_score ? { max_score: maxScore } : {}),
    ...(draft.hidden !== item.is_hidden ? { is_hidden: draft.hidden } : {}),
  }
}

function ItemRow({
  courseId,
  item,
  options,
  first,
  last,
  moving,
  onMove,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly item: GradebookItem
  readonly options: readonly SelectOption[]
  readonly first: boolean
  readonly last: boolean
  readonly moving: boolean
  readonly onMove: (direction: -1 | 1) => void
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const update = useUpdateItemMutation(courseId)
  const remove = useDeleteItemMutation(courseId)
  const form = useRowForm()
  const [draft, setDraft] = useState(() => draftOf(item))
  const [confirming, setConfirming] = useState(false)
  const manual = item.source_type === 'manual'
  const saved = draftOf(item)
  const dirty =
    draft.title !== saved.title ||
    draft.categoryId !== saved.categoryId ||
    draft.weight !== saved.weight ||
    draft.maxScore !== saved.maxScore ||
    draft.hidden !== saved.hidden
  useReportDirty(onDirtyChange, `item:${item.id}`, dirty)
  const edit = (patch: Partial<ItemDraft>) => setDraft((current) => ({ ...current, ...patch }))

  const save = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.run(async () => {
      const result = await update.mutateAsync({
        itemId: item.id,
        body: changesOf(item, draft, t, locale),
      })
      setDraft(draftOf(result))
    })
  }

  return (
    <li className="space-y-2 py-4">
      <form id={form.formId} noValidate onSubmit={save} className="space-y-3">
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1 space-y-1">
            {manual ? (
              <Input
                aria-label={t('gradebook.settings.itemTitleAria')}
                name="title"
                maxLength={MAX_NAME_LENGTH}
                autoComplete="off"
                value={draft.title}
                onChange={(event) => edit({ title: event.target.value })}
                error={form.fields['title']}
              />
            ) : (
              <p className="pt-1.5 font-medium break-words text-foreground">{item.title}</p>
            )}
            <p className="text-xs text-text-muted">
              {getSourceLabel(item.source_type, locale)}
              {!manual && t('gradebook.settings.followsActivity')}
              {item.counts ? (
                <>
                  {', '}
                  <span className="font-mono tabular-nums">
                    {t('gradebook.teacher.shareShort', {
                      percent: formatPercent(item.nominal_weight, locale),
                    })}
                  </span>
                </>
              ) : (
                `, ${t('gradebook.student.notCounted')}`
              )}
            </p>
          </div>
          <span className="flex shrink-0 gap-1">
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('gradebook.settings.moveUpAria', { title: item.title })}
              disabled={first || moving}
              onClick={() => onMove(-1)}
            >
              <ArrowUp className="h-4 w-4" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('gradebook.settings.moveDownAria', { title: item.title })}
              disabled={last || moving}
              onClick={() => onMove(1)}
            >
              <ArrowDown className="h-4 w-4" aria-hidden="true" />
            </Button>
            {manual && (
              <Button
                variant="ghost-danger"
                size="sm"
                aria-label={t('gradebook.settings.deleteItemAria', { title: item.title })}
                onClick={() => setConfirming(true)}
              >
                <Trash2 className="h-4 w-4" aria-hidden="true" />
              </Button>
            )}
          </span>
        </div>

        <div className="grid grid-cols-2 items-start gap-3 sm:grid-cols-[minmax(0,1fr)_6.5rem_6.5rem]">
          <div className="col-span-2 sm:col-span-1">
            <Select
              label={t('gradebook.settings.categoryLabel')}
              name="category_id"
              options={options}
              value={draft.categoryId}
              onChange={(event) => edit({ categoryId: event.target.value })}
              error={form.fields['category_id']}
            />
          </div>
          <Input
            label={t('gradebook.settings.colWeight')}
            name="weight"
            inputMode="decimal"
            mono
            autoComplete="off"
            value={draft.weight}
            onChange={(event) => edit({ weight: event.target.value })}
            error={form.fields['weight']}
          />
          <Input
            label={t('gradebook.settings.maxScoreLabel')}
            name="max_score"
            inputMode="decimal"
            mono
            autoComplete="off"
            value={draft.maxScore}
            onChange={(event) => edit({ maxScore: event.target.value })}
            error={form.fields['max_score']}
          />
        </div>
        {draft.maxScore !== saved.maxScore && form.fields['max_score'] === undefined && (
          <p className="text-xs text-text-muted">{t('gradebook.settings.rescaleHint')}</p>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          <Checkbox
            label={t('gradebook.settings.hideFromStudents')}
            hint={t('gradebook.settings.hideHint')}
            checked={draft.hidden}
            onChange={(event) => edit({ hidden: event.target.checked })}
          />
          <span className="flex gap-2">
            {dirty && (
              <Button onClick={() => setDraft(saved)} disabled={form.pending}>
                {t('gradebook.settings.undo')}
              </Button>
            )}
            <Button
              type="submit"
              variant={dirty ? 'primary' : 'secondary'}
              disabled={!dirty}
              loading={form.pending}
            >
              {form.pending ? t('common.saving') : t('common.save')}
            </Button>
          </span>
        </div>
      </form>
      {form.error !== null && <ErrorNotice message={form.error.message} />}
      {confirming && (
        <InlineConfirm
          message={t('gradebook.settings.deleteItemConfirmMsg', { title: item.title })}
          confirmLabel={t('gradebook.settings.deleteItemConfirmBtn')}
          pending={form.pending}
          onCancel={() => setConfirming(false)}
          onConfirm={() =>
            void form.run(async () => {
              await remove.mutateAsync(item.id)
            })
          }
        />
      )}
    </li>
  )
}

function NewItemForm({
  courseId,
  options,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly options: readonly SelectOption[]
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const create = useCreateItemMutation(courseId)
  const form = useRowForm()
  const [title, setTitle] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [weight, setWeight] = useState('1')
  const [maxScore, setMaxScore] = useState('100')
  // The other fields keep their values between items: only a title is work.
  useReportDirty(onDirtyChange, 'item:new', title.trim() !== '')

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void form.run(async () => {
      await create.mutateAsync({
        title: checkName('title', title, t),
        ...(categoryId !== '' ? { category_id: categoryId } : {}),
        weight: checkNumber('weight', weight, ITEM_WEIGHT, t, locale),
        max_score: checkNumber('max_score', maxScore, MAX_SCORE, t, locale),
        is_hidden: false,
      })
      setTitle('')
    })
  }

  return (
    <div className="space-y-2 rounded-sm bg-surface-muted p-4">
      <form id={form.formId} noValidate onSubmit={submit} className="space-y-3">
        <Input
          label={t('gradebook.settings.newItemLabel')}
          hint={t('gradebook.settings.newItemHint')}
          name="title"
          placeholder={t('gradebook.settings.newItemPlaceholder')}
          maxLength={MAX_NAME_LENGTH}
          autoComplete="off"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          error={form.fields['title']}
        />
        <div className="grid grid-cols-2 items-start gap-3 sm:grid-cols-[minmax(0,1fr)_6.5rem_6.5rem_auto]">
          <div className="col-span-2 sm:col-span-1">
            <Select
              label={t('gradebook.settings.categoryLabel')}
              name="category_id"
              options={options}
              value={categoryId}
              onChange={(event) => setCategoryId(event.target.value)}
              error={form.fields['category_id']}
            />
          </div>
          <Input
            label={t('gradebook.settings.colWeight')}
            name="weight"
            inputMode="decimal"
            mono
            autoComplete="off"
            value={weight}
            onChange={(event) => setWeight(event.target.value)}
            error={form.fields['weight']}
          />
          <Input
            label={t('gradebook.settings.maxScoreLabel')}
            name="max_score"
            inputMode="decimal"
            mono
            autoComplete="off"
            value={maxScore}
            onChange={(event) => setMaxScore(event.target.value)}
            error={form.fields['max_score']}
          />
          <Button
            type="submit"
            variant="primary"
            className="col-span-2 sm:col-span-1 sm:mt-6.5"
            loading={form.pending}
          >
            {form.pending ? t('gradebook.settings.adding') : t('gradebook.settings.addItem')}
          </Button>
        </div>
      </form>
      {form.error !== null && <ErrorNotice message={form.error.message} />}
    </div>
  )
}

/**
 * The PATCHes that swap two neighbours. Equal positions cannot be swapped, so
 * then every item is renumbered in its new order.
 */
function movesFor(items: readonly GradebookItem[], from: number, to: number) {
  const moving = items[from]
  const other = items[to]
  if (moving === undefined || other === undefined) {
    return []
  }
  if (moving.position !== other.position) {
    return [
      { itemId: moving.id, position: other.position },
      { itemId: other.id, position: moving.position },
    ]
  }
  const order = [...items]
  order[from] = other
  order[to] = moving
  return order.flatMap((item, index) =>
    item.position === index ? [] : [{ itemId: item.id, position: index }],
  )
}

export function ItemsSection({
  courseId,
  items,
  categories,
  onDirtyChange,
}: {
  readonly courseId: string
  readonly items: readonly GradebookItem[]
  readonly categories: readonly GradeCategory[]
  readonly onDirtyChange: ReportDirty
}) {
  const { t, locale } = useI18n()
  const headingId = useId()
  const move = useMoveItemsMutation(courseId)
  const options = categoryOptions(categories, t('gradebook.student.uncategorized'))
  const moveError =
    move.error === null
      ? null
      : toFormError(
          move.error,
          {
            403: t('gradebook.settings.err403'),
            404: t('gradebook.settings.err404'),
          },
          undefined,
          locale,
        ).message

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <div className="space-y-1">
        <h2 id={headingId} className="font-display text-lg font-medium text-foreground">
          {t('gradebook.settings.itemsTitle')}
        </h2>
        <p className="max-w-prose text-sm text-text-muted">{t('gradebook.settings.itemsDesc')}</p>
      </div>
      {moveError !== null && <ErrorNotice message={moveError} />}
      {items.length === 0 ? (
        <p className="border-y border-border py-6 text-sm text-text-muted">
          {t('gradebook.settings.emptyItems')}
        </p>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {items.map((item, index) => (
            <ItemRow
              key={item.id}
              courseId={courseId}
              item={item}
              options={options}
              first={index === 0}
              last={index === items.length - 1}
              moving={move.isPending}
              onMove={(direction) => move.mutate(movesFor(items, index, index + direction))}
              onDirtyChange={onDirtyChange}
            />
          ))}
        </ul>
      )}
      <NewItemForm courseId={courseId} options={options} onDirtyChange={onDirtyChange} />
    </section>
  )
}
