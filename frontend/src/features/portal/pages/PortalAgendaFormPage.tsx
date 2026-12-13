import { useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CourseDateTimeField } from '../../courses/components/CourseDateTimeField.tsx'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { ADMIN_ROUTE } from '../../iam/utils/routes.ts'
import {
  usePortalAgendaItemQuery,
  usePortalAgendaMutations,
} from '../hooks/usePortalQueries.ts'
import type { PortalAgendaItem } from '../types.ts'
import {
  buildCreateAgendaRequest,
  buildUpdateAgendaRequest,
  createInitialAgendaDraft,
  draftFromAgendaItem,
  isAgendaDraftDirty,
  validateAgendaDraft,
} from '../utils/portalDraft.ts'
import type { AgendaDraft } from '../utils/portalDraft.ts'
import { ADMIN_PORTAL_AGENDA_ROUTE } from '../utils/routes.ts'

const LOCAL_TIMEZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

interface AgendaFormBodyProps {
  readonly item: PortalAgendaItem | null
  readonly initial: AgendaDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function AgendaFormBody({ item, initial, breadcrumbs }: AgendaFormBodyProps) {
  const { t } = useI18n()
  const { create, update } = usePortalAgendaMutations()
  const [draft, setDraft] = useState<AgendaDraft>(initial)

  const change = (patch: Partial<AgendaDraft>) =>
    setDraft((current) => ({ ...current, ...patch }))

  const submit = async (): Promise<string> => {
    const clientErrors = validateAgendaDraft(draft)
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      if (clientErrors.title === 'title_required') {
        mapped['title'] = t('portal.agendaForm.titleRequired')
      }
      if (clientErrors.starts_at === 'starts_at_required') {
        mapped['starts_at'] = t('portal.agendaForm.startsAtRequired')
      }
      if (clientErrors.ends_at === 'ends_at_required') {
        mapped['ends_at'] = t('portal.agendaForm.endsAtRequired')
      } else if (clientErrors.ends_at === 'ends_at_before_start') {
        mapped['ends_at'] = t('portal.agendaForm.endsAtBeforeStart')
      }
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), mapped)
    }

    if (item === null) {
      await create.mutateAsync(buildCreateAgendaRequest(draft))
      return ADMIN_PORTAL_AGENDA_ROUTE
    }
    const body = buildUpdateAgendaRequest(draft, item)
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ id: item.id, body })
    }
    return ADMIN_PORTAL_AGENDA_ROUTE
  }

  return (
    <FormPage
      title={
        item === null
          ? t('portal.agendaForm.createTitle')
          : t('portal.agendaForm.editTitle')
      }
      description={
        item === null
          ? t('portal.agendaForm.createDesc')
          : t('portal.agendaForm.editDesc')
      }
      breadcrumbs={breadcrumbs}
      fallbackPath={ADMIN_PORTAL_AGENDA_ROUTE}
      width="wide"
      isDirty={isAgendaDraftDirty(draft, initial)}
      submitLabel={
        item === null ? t('portal.agendaForm.submitCreate') : t('common.saveChanges')
      }
      errorByStatus={{
        403: t('portal.admin.forbidden'),
        404: t('portal.agendaForm.notFoundBody'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="space-y-5">
          <Input
            label={t('portal.agendaForm.titleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) => change({ title: event.target.value })}
            placeholder={t('portal.agendaForm.titlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />

          <div className="grid gap-5 sm:grid-cols-2">
            <CourseDateTimeField
              label={t('portal.agendaForm.startsAtLabel')}
              name="starts_at"
              value={draft.startsAt}
              onChange={(startsAt) => change({ startsAt })}
              hint={t('portal.agendaForm.timezoneHint', { tz: LOCAL_TIMEZONE })}
              error={errors['starts_at']}
            />

            <CourseDateTimeField
              label={t('portal.agendaForm.endsAtLabel')}
              name="ends_at"
              value={draft.endsAt}
              onChange={(endsAt) => change({ endsAt })}
              enableable={{
                checked: draft.endsAtEnabled,
                onChange: (endsAtEnabled) => change({ endsAtEnabled }),
                label: t('portal.agendaForm.enableEndsAt'),
              }}
              error={errors['ends_at']}
            />
          </div>

          <Input
            label={t('portal.agendaForm.locationLabel')}
            name="location"
            value={draft.location}
            onChange={(event) => change({ location: event.target.value })}
            placeholder={t('portal.agendaForm.locationPlaceholder')}
            error={errors['location']}
            maxLength={200}
            autoComplete="off"
          />

          <Textarea
            label={t('portal.agendaForm.descriptionLabel')}
            name="description"
            rows={5}
            value={draft.description}
            onChange={(event) => change({ description: event.target.value })}
            placeholder={t('portal.agendaForm.descriptionPlaceholder')}
            error={errors['description']}
            maxLength={10000}
          />

          <div className="border-t border-border pt-4">
            <Checkbox
              label={t('portal.agendaForm.publishedLabel')}
              hint={t('portal.agendaForm.publishedHint')}
              checked={draft.published}
              onChange={(event) => change({ published: event.target.checked })}
            />
          </div>
        </div>
      )}
    </FormPage>
  )
}

function AgendaEditor({ agendaId }: { readonly agendaId: string | undefined }) {
  const { t } = useI18n()
  const creating = agendaId === undefined
  const query = usePortalAgendaItemQuery(agendaId ?? '', !creating)

  const [taken, setTaken] = useState<{
    readonly item: PortalAgendaItem | null
    readonly initial: AgendaDraft
  } | null>(() => (creating ? { item: null, initial: createInitialAgendaDraft() } : null))

  if (!creating && taken === null && query.data !== undefined && query.isFetchedAfterMount) {
    setTaken({ item: query.data, initial: draftFromAgendaItem(query.data) })
  }

  const title = creating
    ? t('portal.agendaForm.createTitle')
    : t('portal.agendaForm.editTitle')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('portal.admin.title'), to: ADMIN_PORTAL_AGENDA_ROUTE },
  ]

  if (taken !== null) {
    return (
      <AgendaFormBody
        item={taken.item}
        initial={taken.initial}
        breadcrumbs={[...crumbs, { label: taken.item?.title ?? title }]}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={ADMIN_PORTAL_AGENDA_ROUTE}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('portal.agendaForm.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('portal.admin.forbidden') }}
      notFound={{
        title: t('portal.agendaForm.notFoundTitle'),
        body: t('portal.agendaForm.notFoundBody'),
      }}
    />
  )
}

/** Dedicated full page for creating or editing a portal academic agenda item (`useBlocker`). */
export function PortalAgendaFormPage() {
  const { agendaId } = useParams()
  return <AgendaEditor key={agendaId ?? 'new'} agendaId={agendaId} />
}
