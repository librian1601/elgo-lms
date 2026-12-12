import type { ReactNode } from 'react'
import { ApiError } from '../../../api/types.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb, FormPageWidth } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { toFormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

export interface FormPageMessage {
  readonly title: string
  readonly body: ReactNode
}

export interface FormPageUnavailableProps {
  /** The title of the form, kept while loading and for other failures. */
  readonly title: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  readonly fallbackPath: string
  readonly width?: FormPageWidth
  /** Why the form cannot be shown; undefined while it is still loading. */
  readonly error?: unknown
  readonly onRetry?: () => void
  readonly loadingLabel?: string
  /** Replaces the default wording for a refusal (403). */
  readonly forbidden?: FormPageMessage
  /** Replaces the default wording for something missing (404). */
  readonly notFound?: FormPageMessage
  /** A reason found by the page itself, such as a section missing from its course. */
  readonly message?: FormPageMessage
}

/** The frame of a form page that is loading, refused, missing, or failed to load. */
export function FormPageUnavailable({
  title,
  breadcrumbs,
  fallbackPath,
  width,
  error,
  onRetry,
  loadingLabel,
  forbidden,
  notFound,
  message,
}: FormPageUnavailableProps) {
  const { t, locale } = useI18n()
  const navigation = useFormPageNavigation(fallbackPath)
  const status = error instanceof ApiError ? error.status : 0
  const explained =
    message ??
    (status === 403
      ? (forbidden ?? { title: t('formPage.forbiddenTitle'), body: t('formPage.forbiddenBody') })
      : status === 404
        ? (notFound ?? { title: t('formPage.notFoundTitle'), body: t('formPage.notFoundBody') })
        : undefined)

  return (
    <FormPageLayout
      title={explained?.title ?? title}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('formPage.back')}
      onLeave={navigation.leave}
      width={width}
    >
      {explained !== undefined ? (
        <p className="max-w-prose text-sm leading-relaxed text-text-muted">{explained.body}</p>
      ) : error !== undefined ? (
        <ErrorNotice message={toFormError(error, {}, {}, locale).message} onRetry={onRetry} />
      ) : (
        <p role="status" aria-live="polite" className="text-sm text-text-muted">
          {loadingLabel ?? t('formPage.loading')}
        </p>
      )}
    </FormPageLayout>
  )
}
