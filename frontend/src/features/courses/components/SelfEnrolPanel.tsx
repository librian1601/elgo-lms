import { LogIn } from 'lucide-react'
import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useLocation } from 'react-router'
import { Button, buttonClassName, Input } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useIsEnrolled } from '../hooks/useCoursePermissions.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { Course } from '../types.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../utils/format.ts'
import type { FormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

export function SelfEnrolPanel({ course }: { readonly course: Course }) {
  const { t, locale } = useI18n()
  const location = useLocation()
  const formId = useId()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const isEnrolled = useIsEnrolled(course.id)
  const { selfEnrol } = useEnrollmentMutations(course.id)
  const [key, setKey] = useState('')
  const [error, setError] = useState<FormError | null>(null)

  if (selfEnrol.isSuccess) {
    return (
      <p role="status" className="text-sm font-medium text-success-foreground">
        {t('course.selfEnrol.success')}
      </p>
    )
  }

  if (course.status !== 'published' || !course.self_enrol_enabled || isEnrolled) {
    return null
  }

  const fieldErrors = error?.fields ?? NO_FIELD_ERRORS

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    try {
      await selfEnrol.mutateAsync(course.has_enrollment_key ? { enrollment_key: key } : {})
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          {
            400: t('course.selfEnrol.err400'),
            403: t('course.selfEnrol.err403'),
            409: t('course.selfEnrol.err409'),
          },
          {
            already_enrolled: t('course.selfEnrol.errAlready'),
            course_full: t('course.selfEnrol.errFull'),
            rate_limited: t('course.selfEnrol.errRateLimit'),
          },
          locale,
        ),
      )
      focusFirstInvalid(formId)
    }
  }

  return (
    <section
      aria-labelledby="self-enrol-heading"
      className="space-y-3 rounded-md border border-border bg-surface p-4 shadow-card"
    >
      <div className="space-y-0.5">
        <h2 id="self-enrol-heading" className="text-sm font-semibold text-foreground">
          {t('course.selfEnrol.title')}
        </h2>
        <p className="text-sm text-text-muted">
          {course.has_enrollment_key
            ? t('course.selfEnrol.needsKey')
            : t('course.selfEnrol.openNote')}
        </p>
      </div>

      {error !== null && <ErrorNotice message={error.message} />}

      {isSignedIn ? (
        <form
          id={formId}
          noValidate
          onSubmit={(event) => void submit(event)}
          className="flex flex-col gap-3 sm:flex-row sm:items-start"
        >
          {course.has_enrollment_key && (
            <div className="sm:w-72">
              <Input
                aria-label={t('course.selfEnrol.keyLabel')}
                name="enrollment_key"
                value={key}
                onChange={(event) => setKey(event.target.value)}
                placeholder={t('course.selfEnrol.keyPlaceholder')}
                error={fieldErrors['enrollment_key']}
                maxLength={128}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
          )}
          <Button type="submit" variant="primary" loading={selfEnrol.isPending}>
            {selfEnrol.isPending ? t('course.selfEnrol.submitting') : t('course.selfEnrol.submit')}
          </Button>
        </form>
      ) : (
        <Link to="/login" state={{ from: location }} className={buttonClassName('primary')}>
          <LogIn className="h-4 w-4" aria-hidden="true" />
          <span>{t('course.selfEnrol.loginToEnrol')}</span>
        </Link>
      )}
    </section>
  )
}
