import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Checkbox, Dialog, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore, parseDecimal } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { CreateQuizSectionRequest, QuizSection } from '../types.ts'
import { MAX_POINTS, parsePoints } from '../utils/format.ts'

const MAX_TITLE = 200

/** A passing score: like points, but 0 is allowed. */
function parsePassing(input: string): number | null {
  return parsePoints(input) ?? (parseDecimal(input) === 0 ? 0 : null)
}

export interface QuizSectionDialogProps {
  /** Null adds a sub-test. */
  readonly section: QuizSection | null
  readonly errorByCode: Readonly<Record<string, string>>
  readonly onSave: (body: CreateQuizSectionRequest) => Promise<void>
  readonly onClose: () => void
}

/** Adds a sub-test to a quiz, or edits one. */
export function QuizSectionDialog({
  section,
  errorByCode,
  onSave,
  onClose,
}: QuizSectionDialogProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const [title, setTitle] = useState(section?.title ?? '')
  const [maxText, setMaxText] = useState(String(section?.max_score ?? ''))
  const [passingText, setPassingText] = useState(String(section?.passing_score ?? ''))
  const [shuffle, setShuffle] = useState(section?.shuffle_questions ?? false)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError(null)
    const limit = formatScore(MAX_POINTS, locale)
    const maxScore = maxText.trim() === '' ? null : parsePoints(maxText)
    const passingScore = passingText.trim() === '' ? null : parsePassing(passingText)
    const problems: Record<string, string> = {}
    if (title.trim() === '') {
      problems['title'] = t('quiz.sections.errTitle')
    }
    if (maxText.trim() !== '' && maxScore === null) {
      problems['max_score'] = t('quiz.sections.errMaxScore', { max: limit })
    }
    if (passingText.trim() !== '' && passingScore === null) {
      problems['passing_score'] = t('quiz.sections.errPassing', { max: limit })
    } else if (passingScore !== null && maxScore !== null && passingScore > maxScore) {
      problems['passing_score'] = t('quiz.sections.errPassingAboveMax')
    }
    setFieldErrors(problems)
    if (Object.keys(problems).length > 0) {
      focusFirstInvalid(formId)
      return
    }
    setPending(true)
    try {
      await onSave({
        title: title.trim(),
        max_score: maxScore,
        passing_score: passingScore,
        shuffle_questions: shuffle,
      })
      onClose()
    } catch (cause: unknown) {
      const failure = toFormError(
        cause,
        { 403: t('quiz.settings.forbidden') },
        errorByCode,
        locale,
      )
      setFieldErrors(failure.fields)
      // Problems of a field show beside it; any other needs the notice.
      const shown = ['title', 'max_score', 'passing_score'].some(
        (field) => failure.fields[field] !== undefined,
      )
      setError(shown ? null : (failure.fields['sections'] ?? failure.message))
      setPending(false)
      focusFirstInvalid(formId)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={section === null ? t('quiz.sections.createTitle') : t('quiz.sections.editTitle')}
      description={section === null ? t('quiz.sections.createDesc') : t('quiz.sections.editDesc')}
      preventClose={pending}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {pending
              ? t('common.saving')
              : section === null
                ? t('quiz.sections.createSubmit')
                : t('common.saveChanges')}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        className="space-y-4"
        onSubmit={(event) => void submit(event)}
      >
        {error !== null && <ErrorNotice message={error} />}
        <Input
          label={t('quiz.sections.titleLabel')}
          name="title"
          value={title}
          placeholder={t('quiz.sections.titlePlaceholder')}
          onChange={(event) => setTitle(event.target.value)}
          error={fieldErrors['title']}
          maxLength={MAX_TITLE}
          autoComplete="off"
          required
        />
        <div className="grid items-start gap-4 sm:grid-cols-2">
          <Input
            label={t('quiz.sections.maxScoreLabel')}
            name="max_score"
            inputMode="decimal"
            mono
            value={maxText}
            onChange={(event) => setMaxText(event.target.value)}
            error={fieldErrors['max_score']}
            hint={
              section === null || section.question_count === 0
                ? t('quiz.sections.maxScoreHint')
                : t('quiz.sections.maxScoreHintPoints', {
                    points: formatScore(section.total_points, locale),
                  })
            }
            autoComplete="off"
          />
          <Input
            label={t('quiz.sections.passingLabel')}
            name="passing_score"
            inputMode="decimal"
            mono
            value={passingText}
            onChange={(event) => setPassingText(event.target.value)}
            error={fieldErrors['passing_score']}
            hint={t('quiz.sections.passingHint')}
            autoComplete="off"
          />
        </div>
        <Checkbox
          label={t('quiz.sections.shuffleLabel')}
          hint={t('quiz.sections.shuffleHint')}
          checked={shuffle}
          onChange={(event) => setShuffle(event.target.checked)}
        />
      </form>
    </Dialog>
  )
}
