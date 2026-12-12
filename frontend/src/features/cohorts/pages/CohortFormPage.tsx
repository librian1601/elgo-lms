import { useMemo, useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, RadioGroup, Select } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { useCategoriesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { buildCategoryTree } from '../../courses/utils/categoryTree.ts'
import type { CategoryNode } from '../../courses/utils/categoryTree.ts'
import { ADMIN_ROUTE } from '../../iam/utils/routes.ts'
import { useCohortMutations, useCohortQuery } from '../hooks/useCohortQueries.ts'
import type { Cohort, CohortScope } from '../types.ts'
import {
  buildCreateCohortRequest,
  buildUpdateCohortRequest,
  draftFromCohort,
  EMPTY_COHORT_DRAFT,
  isCohortDraftDirty,
  validateCohortDraft,
} from '../utils/cohortDraft.ts'
import type { CohortDraft } from '../utils/cohortDraft.ts'
import { COHORTS_ROUTE } from '../utils/routes.ts'

interface CohortFormProps {
  readonly cohort: Cohort | null
  readonly initial: CohortDraft
  readonly categories: readonly CategoryNode[]
  readonly categoriesLoading: boolean
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function CohortForm({
  cohort,
  initial,
  categories,
  categoriesLoading,
  breadcrumbs,
}: CohortFormProps) {
  const { t } = useI18n()
  const { create, update } = useCohortMutations()
  const [draft, setDraft] = useState<CohortDraft>(initial)

  const change = (patch: Partial<CohortDraft>): void =>
    setDraft((current) => ({ ...current, ...patch }))

  const handleScopeChange = (nextScope: CohortScope): void => {
    change({
      scope: nextScope,
      ...(nextScope === 'system' ? { categoryId: '' } : {}),
    })
  }

  const submit = async (): Promise<string> => {
    const clientErrors = validateCohortDraft(draft)
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      if (clientErrors.name === 'name_required') {
        mapped['name'] = t('cohorts.form.nameRequired')
      }
      if (clientErrors.category_id === 'category_required') {
        mapped['category_id'] = t('cohorts.form.categoryRequired')
      }
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), mapped)
    }

    if (cohort === null) {
      await create.mutateAsync(buildCreateCohortRequest(draft))
      return COHORTS_ROUTE
    }
    const body = buildUpdateCohortRequest(draft, cohort)
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ id: cohort.id, body })
    }
    return COHORTS_ROUTE
  }

  return (
    <FormPage
      title={cohort === null ? t('cohorts.form.createTitle') : t('cohorts.form.editTitle')}
      description={cohort === null ? t('cohorts.form.createDesc') : t('cohorts.form.editDesc')}
      breadcrumbs={breadcrumbs}
      fallbackPath={COHORTS_ROUTE}
      isDirty={isCohortDraftDirty(draft, initial)}
      submitLabel={cohort === null ? t('cohorts.create') : t('common.saveChanges')}
      errorByStatus={{
        403: t('cohorts.form.forbidden'),
        404: t('cohorts.form.notFoundBody'),
      }}
      errorByCode={{
        id_number_taken: t('cohorts.form.idNumberConflict'),
        cohort_in_use_by_sync: t('cohorts.form.inUseBySyncConflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('cohorts.form.sectionIdentity')}>
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('cohorts.form.nameLabel')}
                name="name"
                value={draft.name}
                onChange={(event) => change({ name: event.target.value })}
                placeholder={t('cohorts.form.namePlaceholder')}
                error={errors['name']}
                maxLength={200}
                autoComplete="off"
                required
              />
              <Input
                label={t('cohorts.form.idNumberLabel')}
                name="id_number"
                value={draft.idNumber}
                onChange={(event) => change({ idNumber: event.target.value })}
                placeholder={t('cohorts.form.idNumberPlaceholder')}
                hint={t('cohorts.form.idNumberHint')}
                error={errors['id_number']}
                maxLength={100}
                mono
                autoComplete="off"
                spellCheck={false}
              />
            </div>

            <RichTextEditor
              label={t('cohorts.form.descriptionLabel')}
              value={draft.description}
              onChange={(html) => change({ description: html })}
              placeholder={t('cohorts.form.descriptionPlaceholder')}
              error={errors['description']}
            />
          </FormSection>

          <FormSection title={t('cohorts.form.sectionScope')} divided>
            <div className="space-y-1.5">
              <RadioGroup
                legend={t('cohorts.form.scopeLabel')}
                name="scope"
                value={draft.scope}
                onChange={(value) => {
                  if (value === 'system' || value === 'category') {
                    handleScopeChange(value)
                  }
                }}
                options={[
                  {
                    value: 'system',
                    label: t('cohorts.form.scopeSystemLabel'),
                    hint: t('cohorts.form.scopeSystemDesc'),
                  },
                  {
                    value: 'category',
                    label: t('cohorts.form.scopeCategoryLabel'),
                    hint: t('cohorts.form.scopeCategoryDesc'),
                  },
                ]}
              />
              {errors['scope'] !== undefined && (
                <p role="alert" className="text-xs text-danger">
                  {errors['scope']}
                </p>
              )}
            </div>

            {draft.scope === 'category' && (
              <Select
                label={t('cohorts.form.categoryLabel')}
                name="category_id"
                value={draft.categoryId}
                onChange={(event) => change({ categoryId: event.target.value })}
                placeholder={
                  categoriesLoading
                    ? t('cohorts.form.categoryLoading')
                    : t('cohorts.form.categoryPlaceholder')
                }
                options={categories.map((node) => ({
                  value: node.category.id,
                  label: node.path,
                }))}
                error={errors['category_id']}
                required
              />
            )}

            <Checkbox
              label={t('cohorts.form.visibleLabel')}
              hint={t('cohorts.form.visibleHint')}
              checked={draft.visible}
              onChange={(event) => change({ visible: event.target.checked })}
            />
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

function CohortEditor({ cohortId }: { readonly cohortId: string | undefined }) {
  const { t } = useI18n()
  const creating = cohortId === undefined
  const canManageCategories = useHasCapability('category:manage')
  const categoriesQuery = useCategoriesQuery(canManageCategories, true)
  const cohortQuery = useCohortQuery(cohortId ?? '')
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )

  const [taken, setTaken] = useState<
    { readonly cohort: Cohort | null; readonly initial: CohortDraft } | null
  >(creating ? { cohort: null, initial: EMPTY_COHORT_DRAFT } : null)

  if (!creating && taken === null && cohortQuery.data !== undefined && cohortQuery.isFetchedAfterMount) {
    setTaken({ cohort: cohortQuery.data, initial: draftFromCohort(cohortQuery.data) })
  }

  const title = creating ? t('cohorts.form.createTitle') : t('cohorts.form.editTitle')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('cohorts.title'), to: COHORTS_ROUTE },
  ]

  if (taken !== null) {
    return (
      <CohortForm
        cohort={taken.cohort}
        initial={taken.initial}
        categories={categories}
        categoriesLoading={categoriesQuery.isPending}
        breadcrumbs={[...crumbs, { label: taken.cohort?.name ?? title }]}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={COHORTS_ROUTE}
      error={cohortQuery.isError ? cohortQuery.error : undefined}
      onRetry={() => void cohortQuery.refetch()}
      loadingLabel={t('cohorts.form.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('cohorts.form.forbidden') }}
      notFound={{
        title: t('cohorts.form.notFoundTitle'),
        body: t('cohorts.form.notFoundBody'),
      }}
    />
  )
}

/** Dedicated full page for creating or editing a cohort with useBlocker via FormPage. */
export function CohortFormPage() {
  const { cohortId } = useParams()
  return <CohortEditor key={cohortId ?? 'new'} cohortId={cohortId} />
}
