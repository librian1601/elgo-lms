import { Button, Dialog } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'

export interface LeaveBlockedDialogProps {
  /** Cancels the held navigation: the participant stays in the exam. */
  readonly onStay: () => void
}

/**
 * Shown when a participant of a strict exam tries to leave the exam page
 * (Back, Alt+Left, a swipe back). There is deliberately no way out here:
 * every way of closing it keeps the exam on screen.
 */
export function LeaveBlockedDialog({ onStay }: LeaveBlockedDialogProps) {
  const { t } = useI18n()
  return (
    <Dialog
      open
      onClose={onStay}
      title={t('exam.leaveBlocked.title')}
      size="sm"
      footer={
        <Button variant="primary" onClick={onStay}>
          {t('exam.leaveBlocked.back')}
        </Button>
      }
    >
      <p className="text-sm text-foreground">{t('exam.leaveBlocked.body')}</p>
    </Dialog>
  )
}
