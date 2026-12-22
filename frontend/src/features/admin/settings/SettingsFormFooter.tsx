import { Save } from 'lucide-react'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface SettingsFormFooterProps {
  readonly isDirty: boolean
  readonly isSaving: boolean
  readonly updatedAt: string
  readonly onCancel: () => void
}

/** Save and cancel, with whether anything is left to save. */
export function SettingsFormFooter({
  isDirty,
  isSaving,
  updatedAt,
  onCancel,
}: SettingsFormFooterProps) {
  const { t, formatDate } = useI18n()
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
      <StatusIndicator
        label={
          isDirty
            ? t('admin.general.statusUnsaved')
            : t('admin.general.statusSaved', {
                date: formatDate(updatedAt, {
                  day: 'numeric',
                  month: 'short',
                  year: 'numeric',
                  hour: '2-digit',
                  minute: '2-digit',
                }),
              })
        }
        tone={isDirty ? 'warning' : 'success'}
        variant="quiet"
      />
      <div className="flex items-center gap-2">
        <Button type="button" variant="secondary" disabled={!isDirty || isSaving} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="primary" loading={isSaving} disabled={!isDirty || isSaving}>
          <Save className="h-4 w-4" aria-hidden="true" />
          <span>{isSaving ? t('common.saving') : t('common.saveChanges')}</span>
        </Button>
      </div>
    </div>
  )
}
