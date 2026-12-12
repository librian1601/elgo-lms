import { useId, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb, FormPageWidth } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../utils/format.ts'
import type { FormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

export interface FormPageProps {
  readonly title: string
  readonly description?: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  /** Where Back and Cancel lead when the page was not opened from within the app. */
  readonly fallbackPath: string
  readonly backLabel?: string
  readonly width?: FormPageWidth
  readonly isDirty: boolean
  readonly submitLabel: string
  readonly pendingLabel?: string
  readonly submitDisabled?: boolean
  readonly errorByStatus?: Readonly<Record<number, string>>
  readonly errorByCode?: Readonly<Record<string, string>>
  /** Saves the form and resolves with the path to show next. */
  readonly onSubmit: () => Promise<string>
  readonly children: (fieldErrors: Readonly<Record<string, string>>) => ReactNode
}

/** Shows a failure where it can be seen: the first rejected field, else the notice. */
function revealError(formId: string): void {
  focusFirstInvalid(formId)
  window.requestAnimationFrame(() => {
    const form = document.getElementById(formId)
    if (form?.querySelector('[aria-invalid="true"]') === null) {
      form.querySelector<HTMLElement>('[data-form-error]')?.scrollIntoView({ block: 'center' })
    }
  })
}

/** A page around one form: submit state, server errors, focus, and the way back. */
export function FormPage({
  title,
  description,
  breadcrumbs,
  fallbackPath,
  backLabel,
  width,
  isDirty,
  submitLabel,
  pendingLabel,
  submitDisabled,
  errorByStatus,
  errorByCode,
  onSubmit,
  children,
}: FormPageProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const navigation = useFormPageNavigation(fallbackPath)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<FormError | null>(null)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      const next = await onSubmit()
      navigation.finish(next)
    } catch (cause: unknown) {
      setError(toFormError(cause, errorByStatus, errorByCode, locale))
      setPending(false)
      revealError(formId)
    }
  }

  return (
    <FormPageLayout
      title={title}
      description={description}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={backLabel ?? t('formPage.back')}
      onLeave={navigation.leave}
      isDirty={isDirty}
      width={width}
      actions={{
        formId,
        submitLabel,
        pendingLabel: pendingLabel ?? t('common.saving'),
        pending,
        submitDisabled,
      }}
    >
      <form id={formId} noValidate onSubmit={(event) => void submit(event)} className="space-y-5">
        {error !== null && (
          <div data-form-error="">
            <ErrorNotice message={error.message} />
          </div>
        )}
        {children(error?.fields ?? NO_FIELD_ERRORS)}
      </form>
    </FormPageLayout>
  )
}
