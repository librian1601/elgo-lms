import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDraft } from '../utils/draft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface DatabaseFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
}

/** Database activity settings: approval, participant entry permission, quota, and window. */
export function DatabaseFields({ draft, onChange, errors, editing }: DatabaseFieldsProps) {
  const { t } = useI18n()

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.database.settingsLegend')}</legend>

      <div className="space-y-3">
        <Checkbox
          label={t('activity.database.allowStudentEntriesLabel')}
          hint={t('activity.database.allowStudentEntriesHint')}
          checked={draft.databaseAllowStudentEntries}
          onChange={(event) => onChange({ databaseAllowStudentEntries: event.target.checked })}
        />
        <Checkbox
          label={t('activity.database.requireApprovalLabel')}
          hint={t('activity.database.requireApprovalHint')}
          checked={draft.databaseRequireApproval}
          onChange={(event) => onChange({ databaseRequireApproval: event.target.checked })}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-3">
        <Input
          label={t('activity.database.maxEntriesLabel')}
          name="max_entries_per_user"
          inputMode="numeric"
          mono
          value={draft.databaseMaxEntriesPerUser}
          onChange={(event) => onChange({ databaseMaxEntriesPerUser: event.target.value })}
          hint={t('activity.database.maxEntriesHint')}
          error={errors['max_entries_per_user']}
          autoComplete="off"
        />
        <Input
          label={t('activity.database.openAtLabel')}
          name="open_at"
          type="datetime-local"
          value={draft.databaseOpenAt}
          onChange={(event) => onChange({ databaseOpenAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['open_at']}
        />
        <Input
          label={t('activity.database.closeAtLabel')}
          name="close_at"
          type="datetime-local"
          value={draft.databaseCloseAt}
          onChange={(event) => onChange({ databaseCloseAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['close_at']}
        />
      </div>

      {!editing && (
        <p className="text-sm text-text-muted">{t('activity.database.fieldsAfterCreate')}</p>
      )}
    </fieldset>
  )
}
