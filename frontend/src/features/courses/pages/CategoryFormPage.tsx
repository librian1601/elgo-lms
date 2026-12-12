import { useMemo, useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ADMIN_ROUTE } from '../../iam/utils/routes.ts'
import { FormPage } from '../components/FormPage.tsx'
import { FormPageUnavailable } from '../components/FormPageUnavailable.tsx'
import { FormSection } from '../components/FormSection.tsx'
import { useCategoriesQuery, useCategoryMutations } from '../hooks/useCourseQueries.ts'
import type { Category, UpdateCategoryRequest } from '../types.ts'
import { hasChanges } from '../utils/changes.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { slugify } from '../utils/format.ts'
import { CATEGORIES_ROUTE } from '../utils/routes.ts'

interface CategoryDraft {
  readonly name: string
  /** Null while the slug follows the name; set once it is typed by hand. */
  readonly typedSlug: string | null
  readonly description: string
  readonly parentId: string
  readonly sortOrder: string
  readonly isVisible: boolean
}

const EMPTY_DRAFT: CategoryDraft = {
  name: '',
  typedSlug: null,
  description: '',
  parentId: '',
  sortOrder: '0',
  isVisible: true,
}

function draftOf(category: Category): CategoryDraft {
  return {
    name: category.name,
    typedSlug: category.slug,
    description: category.description,
    parentId: category.parent_id ?? '',
    sortOrder: String(category.sort_order),
    isVisible: category.is_visible,
  }
}

interface CategoryFormProps {
  /** Null creates a category. */
  readonly category: Category | null
  readonly initial: CategoryDraft
  /** The tree as last read, for the parent choice. */
  readonly nodes: readonly CategoryNode[]
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CategoryForm({ category, initial, nodes, breadcrumbs }: CategoryFormProps) {
  const { t } = useI18n()
  const { create, update } = useCategoryMutations()
  const [draft, setDraft] = useState(initial)
  const slug = draft.typedSlug ?? slugify(draft.name)
  const change = (changes: Partial<CategoryDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  // A category cannot move inside itself or below one of its own descendants.
  const parents = nodes.filter(
    (node) => category === null || !node.lineage.includes(category.id),
  )

  const submit = async (): Promise<string> => {
    const order = Number(draft.sortOrder)
    if (!Number.isInteger(order)) {
      throw new ApiError(400, 'validation_failed', t('categories.dialog.validationError'), {
        sort_order: t('categories.dialog.orderIntError'),
      })
    }
    if (category === null) {
      await create.mutateAsync({
        name: draft.name,
        slug,
        description: draft.description,
        sort_order: order,
        is_visible: draft.isVisible,
        ...(draft.parentId !== '' ? { parent_id: draft.parentId } : {}),
      })
      return CATEGORIES_ROUTE
    }
    const body: UpdateCategoryRequest = {
      ...(draft.name !== category.name ? { name: draft.name } : {}),
      ...(slug !== category.slug ? { slug } : {}),
      ...(draft.description !== category.description ? { description: draft.description } : {}),
      ...(order !== category.sort_order ? { sort_order: order } : {}),
      ...(draft.isVisible !== category.is_visible ? { is_visible: draft.isVisible } : {}),
      // null moves the category to the top level.
      ...(draft.parentId !== (category.parent_id ?? '')
        ? { parent_id: draft.parentId === '' ? null : draft.parentId }
        : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ id: category.id, body })
    }
    return CATEGORIES_ROUTE
  }

  return (
    <FormPage
      title={
        category === null ? t('categories.dialog.createTitle') : t('categories.dialog.editTitle')
      }
      description={
        category === null ? t('categories.dialog.createDesc') : t('categories.dialog.editDesc')
      }
      breadcrumbs={breadcrumbs}
      fallbackPath={CATEGORIES_ROUTE}
      isDirty={hasChanges(draft, initial)}
      submitLabel={category === null ? t('categories.create') : t('common.saveChanges')}
      errorByStatus={{
        403: t('categories.dialog.forbidden'),
        404: t('categories.dialog.notFoundBody'),
        409: t('categories.dialog.slugConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('categories.dialog.sectionIdentity')}>
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('categories.dialog.nameLabel')}
                name="name"
                value={draft.name}
                onChange={(event) => change({ name: event.target.value })}
                error={errors['name']}
                maxLength={200}
                autoComplete="off"
                required
              />
              <Input
                label={t('categories.dialog.slugLabel')}
                name="slug"
                value={slug}
                onChange={(event) => change({ typedSlug: event.target.value })}
                hint={t('categories.dialog.slugHint')}
                error={errors['slug']}
                maxLength={100}
                mono
                autoComplete="off"
                spellCheck={false}
                required
              />
            </div>
            <Textarea
              label={t('categories.dialog.descriptionLabel')}
              name="description"
              rows={4}
              value={draft.description}
              onChange={(event) => change({ description: event.target.value })}
              error={errors['description']}
              maxLength={5000}
            />
          </FormSection>

          <FormSection title={t('categories.dialog.sectionPlacement')} divided>
            <Select
              label={t('categories.dialog.parentLabel')}
              name="parent_id"
              value={draft.parentId}
              onChange={(event) => change({ parentId: event.target.value })}
              placeholder={t('categories.dialog.parentNone')}
              options={parents.map((node) => ({ value: node.category.id, label: node.path }))}
              error={errors['parent_id']}
            />
            <div className="sm:w-48">
              <Input
                label={t('categories.dialog.orderLabel')}
                name="sort_order"
                inputMode="numeric"
                mono
                value={draft.sortOrder}
                onChange={(event) => change({ sortOrder: event.target.value })}
                hint={t('categories.dialog.orderHint')}
                error={errors['sort_order']}
                autoComplete="off"
              />
            </div>
            <Checkbox
              label={t('categories.dialog.visibleLabel')}
              hint={t('categories.dialog.visibleHint')}
              checked={draft.isVisible}
              onChange={(event) => change({ isVisible: event.target.checked })}
            />
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

/**
 * The category list is read again when the page opens: it holds the category
 * being edited (there is no read of a single one), and the parents it may
 * move under. The form starts from that read; later refetches, failed ones
 * included, leave it alone.
 */
function CategoryEditor({ categoryId }: { readonly categoryId: string | undefined }) {
  const { t } = useI18n()
  const query = useCategoriesQuery(true, true)
  const nodes = useMemo(() => buildCategoryTree(query.data?.items ?? []), [query.data])
  const creating = categoryId === undefined
  const [taken, setTaken] = useState<
    { readonly category: Category | null; readonly initial: CategoryDraft } | 'missing' | null
  >(creating ? { category: null, initial: EMPTY_DRAFT } : null)
  const title = creating ? t('categories.dialog.createTitle') : t('categories.dialog.editTitle')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('categories.title'), to: CATEGORIES_ROUTE },
  ]

  if (taken === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    const category = query.data.items.find((candidate) => candidate.id === categoryId)
    setTaken(category === undefined ? 'missing' : { category, initial: draftOf(category) })
  }

  // A new category waits only for the parent list, cached or not.
  if (taken !== null && taken !== 'missing' && query.data !== undefined) {
    return (
      <CategoryForm
        category={taken.category}
        initial={taken.initial}
        nodes={nodes}
        breadcrumbs={[...crumbs, { label: taken.category?.name ?? title }]}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={CATEGORIES_ROUTE}
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('categories.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('categories.dialog.forbidden') }}
      message={
        taken === 'missing'
          ? {
              title: t('categories.dialog.notFoundTitle'),
              body: t('categories.dialog.notFoundBody'),
            }
          : undefined
      }
    />
  )
}

/** Creates or edits a category: /admin/categories/new, /admin/categories/:categoryId/edit. */
export function CategoryFormPage() {
  const { categoryId } = useParams()
  // Keyed so that the form never carries over between categories.
  return <CategoryEditor key={categoryId ?? 'new'} categoryId={categoryId} />
}
