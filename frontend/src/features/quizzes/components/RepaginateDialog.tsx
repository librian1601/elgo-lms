import { useState } from 'react'
import { Button, Dialog, RadioGroup } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { QUESTIONS_PER_PAGE_CHOICES } from '../utils/quizSlots.ts'

export interface RepaginateDialogProps {
  readonly slotCount: number
  readonly errorByCode: Readonly<Record<string, string>>
  readonly onConfirm: (questionsPerPage: number) => Promise<void>
  readonly onClose: () => void
}

/** Spreads the quiz's questions over pages of equal size, in their order. */
export function RepaginateDialog({ slotCount, errorByCode, onConfirm, onClose }: RepaginateDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const [choice, setChoice] = useState('1')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const perPage = Number(choice)
  const pages = perPage === 0 || slotCount === 0 ? 1 : Math.ceil(slotCount / perPage)

  const options = QUESTIONS_PER_PAGE_CHOICES.map((count) => ({
    value: String(count),
    label:
      count === 0
        ? t('quiz.repaginate.allOnOnePage')
        : t('quiz.repaginate.perPage', { count: formatNumber(count) }),
  }))

  const confirm = async () => {
    setPending(true)
    setError(null)
    try {
      await onConfirm(perPage)
      onClose()
    } catch (cause: unknown) {
      setError(
        toFormError(cause, { 403: t('quiz.settings.forbidden') }, errorByCode, locale).message,
      )
      setPending(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.repaginate.title')}
      description={t('quiz.repaginate.desc')}
      size="sm"
      preventClose={pending}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" loading={pending} onClick={() => void confirm()}>
            {pending ? t('common.saving') : t('quiz.repaginate.submit')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error !== null && <ErrorNotice message={error} />}
        <RadioGroup
          legend={t('quiz.repaginate.legend')}
          name="questions_per_page"
          value={choice}
          options={options}
          onChange={setChoice}
        />
        <p className="text-sm text-text-muted tabular-nums" aria-live="polite">
          {t('quiz.repaginate.result', {
            questions: formatNumber(slotCount),
            pages: formatNumber(pages),
          })}
        </p>
      </div>
    </Dialog>
  )
}
