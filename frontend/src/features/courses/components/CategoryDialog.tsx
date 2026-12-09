import { useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Checkbox, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCategoryMutations } from '../hooks/useCourseQueries.ts'
import type { Category, UpdateCategoryRequest } from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import { slugify } from '../utils/format.ts'
import { FormDialog } from './FormDialog.tsx'

export interface CategoryDialogProps {
  /** Null creates a category. */
  readonly category: Category | null
  readonly nodes: readonly CategoryNode[]
  readonly onClose: () => void
}

export function CategoryDialog({ category, nodes, onClose }: CategoryDialogProps) {
  const { t } = useI18n()
  const { create, update } = useCategoryMutations()
  const [name, setName] = useState(category?.name ?? '')
  // The slug follows the name until it is typed by hand.
  const [typedSlug, setTypedSlug] = useState<string | null>(category?.slug ?? null)
  const [description, setDescription] = useState(category?.description ?? '')
  const [parentId, setParentId] = useState(category?.parent_id ?? '')
  const [sortOrder, setSortOrder] = useState(String(category?.sort_order ?? 0))
  const [isVisible, setIsVisible] = useState(category?.is_visible ?? true)
  const slug = typedSlug ?? slugify(name)

  // A category cannot move inside itself.
  const parents = nodes.filter(
    (node) => category === null || !node.lineage.includes(category.id),
  )

  const submit = async () => {
    const order = Number(sortOrder)
    if (!Number.isInteger(order)) {
      throw new ApiError(400, 'validation_failed', t('categories.dialog.validationError'), {
        sort_order: t('categories.dialog.orderIntError'),
      })
    }
    if (category === null) {
      await create.mutateAsync({
        name,
        slug,
        description,
        sort_order: order,
        is_visible: isVisible,
        ...(parentId !== '' ? { parent_id: parentId } : {}),
      })
      return
    }
    const body: UpdateCategoryRequest = {
      ...(name !== category.name ? { name } : {}),
      ...(slug !== category.slug ? { slug } : {}),
      ...(description !== category.description ? { description } : {}),
      ...(order !== category.sort_order ? { sort_order: order } : {}),
      ...(isVisible !== category.is_visible ? { is_visible: isVisible } : {}),
      // null moves the category to the top level.
      ...(parentId !== (category.parent_id ?? '') ? { parent_id: parentId || null } : {}),
    }
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ id: category.id, body })
    }
  }

  return (
    <FormDialog
      title={
        category === null ? t('categories.dialog.createTitle') : t('categories.dialog.editTitle')
      }
      submitLabel={category === null ? t('categories.create') : t('common.saveChanges')}
      errorByStatus={{
        403: t('categories.dialog.forbidden'),
        409: t('categories.dialog.slugConflict'),
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <Input
            label={t('categories.dialog.nameLabel')}
            name="name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            error={errors['name']}
            maxLength={200}
            autoComplete="off"
            required
          />
          <Input
            label={t('categories.dialog.slugLabel')}
            name="slug"
            value={slug}
            onChange={(event) => setTypedSlug(event.target.value)}
            hint={t('categories.dialog.slugHint')}
            error={errors['slug']}
            maxLength={100}
            autoComplete="off"
            spellCheck={false}
            required
          />
          <Select
            label={t('categories.dialog.parentLabel')}
            name="parent_id"
            value={parentId}
            onChange={(event) => setParentId(event.target.value)}
            placeholder={t('categories.dialog.parentNone')}
            options={parents.map((node) => ({ value: node.category.id, label: node.path }))}
            error={errors['parent_id']}
          />
          <Textarea
            label={t('categories.dialog.descriptionLabel')}
            name="description"
            value={description}
            onChange={(event) => setDescription(event.target.value)}
            error={errors['description']}
            maxLength={5000}
          />
          <Input
            label={t('categories.dialog.orderLabel')}
            name="sort_order"
            inputMode="numeric"
            value={sortOrder}
            onChange={(event) => setSortOrder(event.target.value)}
            hint={t('categories.dialog.orderHint')}
            error={errors['sort_order']}
            autoComplete="off"
          />
          <Checkbox
            label={t('categories.dialog.visibleLabel')}
            hint={t('categories.dialog.visibleHint')}
            checked={isVisible}
            onChange={(event) => setIsVisible(event.target.checked)}
          />
        </>
      )}
    </FormDialog>
  )
}
