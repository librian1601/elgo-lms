import { Eye } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { Button, buttonClassName } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { toFormError } from '../../../courses/utils/format.ts'
import { useQuizPreviewMutations } from '../../hooks/useQuizQueries.ts'
import { forgetLocalAttempt } from '../../offline/examDb.ts'

export interface PreviewBannerProps {
  readonly quizId: string
  readonly attemptId: string
  readonly backTo: string
  /** The quiz is a strict exam: say what participants get that the preview does not. */
  readonly strict?: boolean
}

/** Tells a teacher the exam on screen is a preview, with the ways out of it. */
export function PreviewBanner({ quizId, attemptId, backTo, strict = false }: PreviewBannerProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const { discard } = useQuizPreviewMutations(quizId)
  const [error, setError] = useState<string | null>(null)

  const end = async () => {
    setError(null)
    try {
      await discard.mutateAsync()
      await forgetLocalAttempt(attemptId)
      await navigate(backTo, { replace: true })
    } catch (cause: unknown) {
      setError(toFormError(cause, { 403: t('quiz.preview.forbidden') }, undefined, locale).message)
    }
  }

  return (
    <div
      role="note"
      className="space-y-2 border-s-2 border-accent bg-accent-soft px-4 py-3 text-sm text-accent-foreground"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="flex items-start gap-2.5 font-medium">
          <Eye className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{t('exam.preview.banner')}</span>
        </p>
        <div className="flex flex-wrap gap-2">
          <Link to={backTo} className={buttonClassName('ghost', 'sm')}>
            {t('exam.backToQuiz')}
          </Link>
          <Button size="sm" loading={discard.isPending} onClick={() => void end()}>
            {t('exam.preview.end')}
          </Button>
        </div>
      </div>
      {strict && <p className="ps-6.5">{t('exam.preview.strictNote')}</p>}
      {error !== null && (
        <p role="alert" className="text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
