import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { MAX_PAGE_TITLE } from '../wiki/guards.ts'

export interface WikiFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
}

/** Initial home page title and wiki-wide lock settings. */
export function WikiFields({ draft, onChange, errors }: WikiFieldsProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-4">
      <Input
        label={t('activity.wiki.firstPageTitleLabel')}
        name="first_page_title"
        value={draft.wikiFirstPageTitle}
        onChange={(event) => onChange({ wikiFirstPageTitle: event.target.value })}
        placeholder={t('activity.wiki.firstPageTitlePlaceholder')}
        hint={t('activity.wiki.firstPageTitleHint')}
        error={errors['first_page_title']}
        maxLength={MAX_PAGE_TITLE}
        autoComplete="off"
      />
      <Checkbox
        label={t('activity.wiki.lockedLabel')}
        hint={t('activity.wiki.lockedHint')}
        checked={draft.wikiLocked}
        onChange={(event) => onChange({ wikiLocked: event.target.checked })}
      />
    </div>
  )
}
