import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDraft } from '../utils/draft.ts'

export interface StickyNotesFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
}

/** Voting, anonymity, per-participant quota, and lock controls for Sticky Notes. */
export function StickyNotesFields({
  draft,
  onChange,
  errors,
  editing,
}: StickyNotesFieldsProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-4">
      <Checkbox
        label={t('activity.stickyNotes.allowVotesLabel')}
        hint={t('activity.stickyNotes.allowVotesHint')}
        checked={draft.stickyNotesAllowVotes}
        onChange={(event) => onChange({ stickyNotesAllowVotes: event.target.checked })}
      />
      <Checkbox
        label={t('activity.stickyNotes.anonymousLabel')}
        hint={t('activity.stickyNotes.anonymousHint')}
        checked={draft.stickyNotesAnonymousAuthors}
        onChange={(event) => onChange({ stickyNotesAnonymousAuthors: event.target.checked })}
      />
      <Input
        label={t('activity.stickyNotes.maxNotesLabel')}
        name="max_notes_per_user"
        inputMode="numeric"
        mono
        value={draft.stickyNotesMaxNotesPerUser}
        onChange={(event) => onChange({ stickyNotesMaxNotesPerUser: event.target.value })}
        hint={t('activity.stickyNotes.maxNotesHint')}
        error={errors['max_notes_per_user']}
        autoComplete="off"
      />
      <Checkbox
        label={t('activity.stickyNotes.lockedLabel')}
        hint={t('activity.stickyNotes.lockedHint')}
        checked={draft.stickyNotesLocked}
        onChange={(event) => onChange({ stickyNotesLocked: event.target.checked })}
      />
      {!editing && (
        <p className="text-sm text-text-muted">{t('activity.stickyNotes.columnsAfterCreate')}</p>
      )}
    </div>
  )
}
