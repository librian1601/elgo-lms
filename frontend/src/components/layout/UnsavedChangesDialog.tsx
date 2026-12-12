import { Button, Dialog } from '../ui/index.ts'
import { useI18n } from '../../core/i18n/index.ts'

export interface UnsavedChangesDialogProps {
  readonly open: boolean
  readonly onStay: () => void
  readonly onDiscard: () => void
}

/** Asks before a form page is left with changes that were not saved. */
export function UnsavedChangesDialog({ open, onStay, onDiscard }: UnsavedChangesDialogProps) {
  const { t } = useI18n()

  return (
    <Dialog
      open={open}
      onClose={onStay}
      title={t('formPage.unsaved.title')}
      size="sm"
      footer={
        <>
          <Button onClick={onStay}>{t('formPage.unsaved.stay')}</Button>
          <Button variant="danger" onClick={onDiscard}>
            {t('formPage.unsaved.discard')}
          </Button>
        </>
      }
    >
      <p className="text-sm text-foreground">{t('formPage.unsaved.body')}</p>
    </Dialog>
  )
}
