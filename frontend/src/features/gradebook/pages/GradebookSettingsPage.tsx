import { useCallback, useState } from 'react'
import { useParams } from 'react-router'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { CategoriesSection, ItemsSection } from '../components/GradebookSettingsSections.tsx'
import type { ReportDirty } from '../components/GradebookSettingsSections.tsx'
import { useGradebookQuery } from '../hooks/useGradebookQueries.ts'
import type { GradebookMatrix } from '../types.ts'
import { gradebookRoute } from '../utils/routes.ts'

interface SettingsEditorProps {
  readonly courseId: string
  /** The gradebook as last read: every saved row reloads it. */
  readonly matrix: GradebookMatrix
  /** Why the latest reload failed, while an older read is shown. */
  readonly refreshError: unknown
  readonly onRetry: () => void
  readonly breadcrumbs: readonly FormPageCrumb[]
}

/**
 * Categories and grade items, each row saved on its own as in a spreadsheet.
 * Leaving warns while any row holds edits not yet saved.
 */
function SettingsEditor({
  courseId,
  matrix,
  refreshError,
  onRetry,
  breadcrumbs,
}: SettingsEditorProps) {
  const { t, locale } = useI18n()
  const navigation = useFormPageNavigation(gradebookRoute(courseId))
  const [dirtyRows, setDirtyRows] = useState<ReadonlySet<string>>(() => new Set())

  const report = useCallback<ReportDirty>((key, dirty) => {
    setDirtyRows((current) => {
      if (current.has(key) === dirty) {
        return current
      }
      const next = new Set(current)
      if (dirty) {
        next.add(key)
      } else {
        next.delete(key)
      }
      return next
    })
  }, [])

  return (
    <FormPageLayout
      title={t('gradebook.settings.title')}
      description={t('gradebook.settings.desc')}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('formPage.back')}
      onLeave={navigation.leave}
      isDirty={dirtyRows.size > 0}
      width="wide"
      doneLabel={t('common.done')}
    >
      <div className="space-y-10">
        {refreshError !== undefined && (
          <ErrorNotice
            message={
              toFormError(refreshError, { 403: t('gradebook.settings.err403') }, undefined, locale)
                .message
            }
            onRetry={onRetry}
          />
        )}
        <CategoriesSection
          courseId={courseId}
          categories={matrix.categories}
          onDirtyChange={report}
        />
        <ItemsSection
          courseId={courseId}
          items={matrix.items}
          categories={matrix.categories}
          onDirtyChange={report}
        />
      </div>
    </FormPageLayout>
  )
}

/** The weighted categories and grade items of a course: /courses/:courseId/gradebook/settings. */
export function GradebookSettingsPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams()
  const access = useTeachingCourse(courseId, 'gradebook:edit', t('gradebook.settings.err403'))
  const query = useGradebookQuery(courseId)
  const title = t('gradebook.settings.title')
  const fallbackPath = gradebookRoute(courseId)

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('gradebook.heading'), to: fallbackPath },
    { label: title },
  ]

  // Once read, the editor stays: a failed reload is reported above the rows.
  if (query.data === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('gradebook.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('gradebook.settings.err403') }}
      />
    )
  }

  return (
    <SettingsEditor
      key={courseId}
      courseId={courseId}
      matrix={query.data}
      refreshError={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      breadcrumbs={breadcrumbs}
    />
  )
}
