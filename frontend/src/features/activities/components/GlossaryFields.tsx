import { Checkbox } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDraft } from '../utils/draft.ts'

export interface GlossaryFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
}

/** Who writes the entries of a glossary, and what is checked before they show. */
export function GlossaryFields({ draft, onChange }: GlossaryFieldsProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-4">
      <Checkbox
        label={t('activity.glossary.allowStudentEntriesLabel')}
        hint={t('activity.glossary.allowStudentEntriesHint')}
        checked={draft.glossaryAllowStudentEntries}
        onChange={(event) => onChange({ glossaryAllowStudentEntries: event.target.checked })}
      />
      {draft.glossaryAllowStudentEntries && (
        <Checkbox
          label={t('activity.glossary.requireApprovalLabel')}
          hint={t('activity.glossary.requireApprovalHint')}
          checked={draft.glossaryRequireApproval}
          onChange={(event) => onChange({ glossaryRequireApproval: event.target.checked })}
        />
      )}
      <Checkbox
        label={t('activity.glossary.allowDuplicatesLabel')}
        hint={t('activity.glossary.allowDuplicatesHint')}
        checked={draft.glossaryAllowDuplicates}
        onChange={(event) => onChange({ glossaryAllowDuplicates: event.target.checked })}
      />
    </div>
  )
}
