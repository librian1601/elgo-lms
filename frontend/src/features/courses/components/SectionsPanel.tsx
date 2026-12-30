import { Plus } from 'lucide-react'
import { lazy, Suspense, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CompletionView } from '../../activities/components/ActivityRow.tsx'
import { useCourseActivitiesQuery, useViewerId } from '../../activities/hooks/useActivityQueries.ts'
import { CourseProgressBar } from '../../completion/components/CourseProgressBar.tsx'
import { useCourseCompletionQuery } from '../../completion/hooks/useCompletionQueries.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { toFormError } from '../utils/format.ts'
import { newSectionRoute } from '../utils/routes.ts'
import { syllabusSections } from '../utils/syllabus.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { SyllabusReader } from './SyllabusReader.tsx'
import type { SyllabusViewProps } from './SyllabusReader.tsx'

export interface SectionsPanelProps {
  readonly courseId: string
  readonly sections: readonly Section[]
  readonly canEdit: boolean
  readonly canManageActivities: boolean
  readonly canManageQuizzes?: boolean
  /** Shows an "enable Edit mode" empty-state hint when the viewer can edit this course. */
  readonly canEnableEditHint?: boolean
  readonly completionEnabled?: boolean
  readonly showCompletionConditions?: boolean
  readonly isStaff?: boolean
}

const ActivityChooserModal = lazy(async () => {
  const module = await import('../../activities/chooser/ActivityChooserModal.tsx')
  return { default: module.ActivityChooserModal }
})

// Loaded only for people who may edit, once Edit Mode is on: it brings @dnd-kit.
const SyllabusEditor = lazy(async () => {
  const module = await import('./SyllabusEditor.tsx')
  return { default: module.SyllabusEditor }
})

/** Why the materials are not listed, when they are not. */
function ActivitiesNotice({ courseId }: { readonly courseId: string }) {
  const { t, locale } = useI18n()
  const viewer = useViewerId()
  const query = useCourseActivitiesQuery(courseId)

  if (viewer === null) {
    return <p className="text-sm text-text-muted">{t('course.sections.loginToView')}</p>
  }
  if (query.data !== undefined) {
    return null
  }
  if (query.isError) {
    return query.error instanceof ApiError && query.error.status === 403 ? (
      <p className="text-sm text-text-muted">{t('course.sections.enrolToView')}</p>
    ) : (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      {t('common.loadingActivity')}
    </p>
  )
}

export function SectionsPanel({
  courseId,
  sections,
  canEdit,
  canManageActivities,
  canManageQuizzes = canManageActivities,
  canEnableEditHint = false,
  completionEnabled = false,
  showCompletionConditions = false,
  isStaff = false,
}: SectionsPanelProps) {
  const { t } = useI18n()
  const viewer = useViewerId()
  const { remove } = useSectionMutations(courseId)
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Section | null>(null)
  const [chooserSection, setChooserSection] = useState<Section | null>(null)
  const [collapsedIds, setCollapsedIds] = useState<ReadonlySet<string>>(() => new Set())

  const ordered = useMemo(() => sections.toSorted((a, b) => a.position - b.position), [sections])
  const activities = useCourseActivitiesQuery(courseId).data?.items
  const completionQuery = useCourseCompletionQuery(
    courseId,
    completionEnabled && viewer !== null && activities !== undefined,
  )
  const completionSummary = completionQuery.data
  const completionByActivity = useMemo(() => {
    const map = new Map<string, CourseActivityCompletion>()
    for (const item of completionSummary?.activities ?? []) {
      map.set(item.activity_id, item)
    }
    return map
  }, [completionSummary])
  const contents = useMemo(
    () => (activities === undefined ? undefined : syllabusSections(ordered, activities)),
    [activities, ordered],
  )
  const completion = useMemo<CompletionView>(
    () => ({
      enabled: completionEnabled,
      showConditions: showCompletionConditions,
      isStaff,
      byActivity: completionByActivity,
    }),
    [completionByActivity, completionEnabled, isStaff, showCompletionConditions],
  )

  const toggleSection = (sectionId: string): void => {
    setCollapsedIds((current) => {
      const next = new Set(current)
      if (next.has(sectionId)) {
        next.delete(sectionId)
      } else {
        next.add(sectionId)
      }
      return next
    })
  }

  const view: SyllabusViewProps = {
    courseId,
    sections: ordered,
    contents,
    collapsedIds,
    onToggleSection: toggleSection,
    completion,
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">{t('course.tabSections')}</h2>
      {ordered.length > 0 && <ActivitiesNotice courseId={courseId} />}

      {completionEnabled &&
        !isStaff &&
        completionSummary !== undefined &&
        completionSummary.tracked_count > 0 && (
          <CourseProgressBar
            completedCount={completionSummary.completed_count}
            trackedCount={completionSummary.tracked_count}
            progressPercent={completionSummary.progress_percent}
          />
        )}

      {ordered.length === 0 ? (
        <p className="rounded-md border border-border bg-surface px-6 py-8 text-sm text-text-muted shadow-card">
          {canEdit
            ? t('course.sections.emptyTeacher')
            : canEnableEditHint
              ? t('course.sections.emptyEditHint')
              : t('course.sections.emptyStudent')}
        </p>
      ) : canEdit || canManageActivities ? (
        // The syllabus stays readable, in the same place, while the editor loads.
        <Suspense
          fallback={
            <SyllabusReader
              {...view}
              onAddActivity={canManageActivities ? setChooserSection : undefined}
            />
          }
        >
          <SyllabusEditor
            {...view}
            canEditSections={canEdit}
            canManageActivities={canManageActivities}
            onAddActivity={setChooserSection}
            onDeleteSection={setDeleting}
          />
        </Suspense>
      ) : (
        <SyllabusReader {...view} />
      )}

      {canEdit && (
        <Link
          to={newSectionRoute(courseId)}
          state={returnTo}
          className={buttonClassName('secondary')}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('course.sections.addSection')}</span>
        </Link>
      )}

      {canManageActivities && chooserSection !== null && (
        <Suspense fallback={null}>
          <ActivityChooserModal
            open
            onClose={() => setChooserSection(null)}
            courseId={courseId}
            sectionId={chooserSection.id}
            sectionTitle={chooserSection.title}
            canManageActivities={canManageActivities}
            canManageQuizzes={canManageQuizzes}
          />
        </Suspense>
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('course.sections.deleteTitle')}
          confirmLabel={t('course.sections.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('course.sections.deleteForbidden') }}
          errorByCode={{ section_not_empty: t('course.sections.deleteNotEmpty') }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            {t('course.sections.deleteBodyPrefix')}{' '}
            <span className="font-semibold">{deleting.title}</span>{' '}
            {t('course.sections.deleteBodyMid')}
          </p>
          <p className="text-text-muted">{t('course.sections.deleteBodyWarning')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
