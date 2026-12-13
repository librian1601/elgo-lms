import { useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { validateSessionFormDraft } from '../attendance/guards.ts'
import type { AttendanceSession, SessionFormDraft } from '../attendance/types.ts'
import {
  useAttendanceSessionMutations,
  useAttendanceSessionQuery,
} from '../attendance/useAttendanceQueries.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import { useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import { activityRoute, invalidField, toLocalInput } from '../utils/format.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

function defaultNewSessionDraft(): SessionFormDraft {
  const start = new Date()
  start.setMinutes(0, 0, 0)
  const end = new Date(start.getTime() + 90 * 60_000)
  return {
    title: '',
    description: '',
    startsAt: toLocalInput(start.toISOString()),
    endsAt: toLocalInput(end.toISOString()),
    allowSelfMark: false,
    selfMarkCode: '',
  }
}

function draftFromSession(session: AttendanceSession): SessionFormDraft {
  return {
    title: session.title,
    description: session.description,
    startsAt: toLocalInput(session.starts_at),
    endsAt: toLocalInput(session.ends_at),
    allowSelfMark: session.allow_self_mark,
    selfMarkCode: session.self_mark_code ?? '',
  }
}

function SessionForm({
  activity,
  sessionId,
  initial,
  breadcrumbs,
}: {
  readonly activity: Activity
  readonly sessionId?: string
  readonly initial: SessionFormDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const { create, update } = useAttendanceSessionMutations(activity.id)
  const [draft, setDraft] = useState<SessionFormDraft>(initial)
  const editing = sessionId !== undefined

  const change = (patch: Partial<SessionFormDraft>) =>
    setDraft((current) => ({ ...current, ...patch }))

  const submit = async (): Promise<string> => {
    const validated = validateSessionFormDraft(draft)
    if (!validated.ok) {
      const message =
        validated.problem.kind === 'starts_required'
          ? t('activity.attendance.errStartsAtRequired')
          : validated.problem.kind === 'ends_required'
            ? t('activity.attendance.errEndsAtRequired')
            : validated.problem.kind === 'ends_before_starts'
              ? t('activity.attendance.errEndsBeforeStarts')
              : t('activity.attendance.errCodeWhitespace')
      throw invalidField(validated.problem.field, message)
    }

    if (editing) {
      await update.mutateAsync({ sessionId, body: validated.payload })
    } else {
      await create.mutateAsync(validated.payload)
    }
    return activityRoute(activity)
  }

  return (
    <FormPage
      title={
        editing
          ? t('activity.attendance.sessionFormEditTitle')
          : t('activity.attendance.sessionFormCreateTitle')
      }
      description={t('activity.attendance.sessionFormDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={
        editing ? t('common.saveChanges') : t('activity.attendance.sessionSubmitCreate')
      }
      errorByStatus={{ 403: t('activity.attendance.sessionForbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <Input
            label={t('activity.attendance.sessionTitleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) => change({ title: event.target.value })}
            placeholder={t('activity.attendance.sessionTitlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
          />

          <Textarea
            label={t('activity.attendance.sessionDescLabel')}
            name="description"
            rows={3}
            value={draft.description}
            onChange={(event) => change({ description: event.target.value })}
            placeholder={t('activity.attendance.sessionDescPlaceholder')}
            error={errors['description']}
            maxLength={2000}
          />

          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label={t('activity.attendance.startsAtLabel')}
              name="starts_at"
              type="datetime-local"
              value={draft.startsAt}
              onChange={(event) => change({ startsAt: event.target.value })}
              hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
              error={errors['starts_at']}
              required
            />
            <Input
              label={t('activity.attendance.endsAtLabel')}
              name="ends_at"
              type="datetime-local"
              value={draft.endsAt}
              onChange={(event) => change({ endsAt: event.target.value })}
              hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
              error={errors['ends_at']}
              required
            />
          </div>

          <div className="space-y-4 border-t border-border pt-4">
            <Checkbox
              label={t('activity.attendance.allowSelfMarkLabel')}
              hint={t('activity.attendance.allowSelfMarkHint')}
              checked={draft.allowSelfMark}
              onChange={(event) => change({ allowSelfMark: event.target.checked })}
            />

            {draft.allowSelfMark && (
              <Input
                label={t('activity.attendance.selfMarkCodeLabel')}
                name="self_mark_code"
                value={draft.selfMarkCode}
                onChange={(event) => change({ selfMarkCode: event.target.value })}
                placeholder={t('activity.attendance.selfMarkCodePlaceholder')}
                hint={t('activity.attendance.selfMarkCodeHint')}
                error={errors['self_mark_code']}
                maxLength={32}
                autoComplete="off"
                spellCheck={false}
              />
            )}
          </div>
        </>
      )}
    </FormPage>
  )
}

function SessionEditLoader({
  activity,
  sessionId,
  breadcrumbs,
}: {
  readonly activity: Activity
  readonly sessionId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const query = useAttendanceSessionQuery(sessionId)
  const [initial, setInitial] = useState<SessionFormDraft | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setInitial(draftFromSession(query.data))
  }

  if (initial !== null) {
    return (
      <SessionForm
        activity={activity}
        sessionId={sessionId}
        initial={initial}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={t('activity.attendance.sessionFormEditTitle')}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('activity.attendance.loading')}
      notFound={{
        title: t('activity.attendance.sessionNotFoundTitle'),
        body: t('activity.attendance.sessionNotFoundBody'),
      }}
    />
  )
}

/** Dedicated full-page form (with useBlocker) to create or edit an attendance session. */
export function AttendanceSessionFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', sessionId } = useParams()
  const editing = sessionId !== undefined && sessionId !== ''
  const pageTitle = editing
    ? t('activity.attendance.sessionFormEditTitle')
    : t('activity.attendance.sessionFormCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const activityQuery = useActivityQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  const activity = activityQuery.data

  if (activity === undefined) {
    return (
      <FormPageUnavailable
        title={pageTitle}
        breadcrumbs={[{ label: pageTitle }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={activityQuery.isError ? activityQuery.error : undefined}
        onRetry={() => void activityQuery.refetch()}
        loadingLabel={t('common.loadingActivity')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  if (activity.course_id !== courseId || activity.kind !== 'attendance') {
    return <Navigate to={activityRoute(activity)} replace />
  }

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={pageTitle}
        breadcrumbs={[{ label: pageTitle }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: activity.title, to: activityRoute(activity) },
    { label: pageTitle },
  ]

  if (editing) {
    return (
      <SessionEditLoader
        key={sessionId}
        activity={activity}
        sessionId={sessionId}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <SessionForm
      key={activity.id}
      activity={activity}
      initial={defaultNewSessionDraft()}
      breadcrumbs={breadcrumbs}
    />
  )
}
