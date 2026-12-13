import { ArrowLeft, ChevronRight } from 'lucide-react'
import { useId } from 'react'
import type { MouseEvent, ReactNode } from 'react'
import { Link } from 'react-router'
import { Button, StatusIndicator, buttonClassName, cn } from '../ui/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { UnsavedChangesDialog } from './UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from './useUnsavedChangesGuard.ts'

export interface FormPageCrumb {
  readonly label: string
  /** Omitted for the current page, the last crumb. */
  readonly to?: string
}

/** `default` suits short forms; `wide` gives long writing room. */
export type FormPageWidth = 'default' | 'wide'

export interface FormPageActions {
  /** The id of the form the Save button submits. */
  readonly formId: string
  readonly submitLabel: string
  readonly pendingLabel: string
  readonly pending: boolean
  readonly submitDisabled?: boolean
}

export interface FormPageLayoutProps {
  readonly title: string
  readonly description?: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  /** The address of the Back link, for opening it in a new tab. */
  readonly backTo: string
  readonly backLabel: string
  /** Goes back. Unsaved changes are guarded by the router, which asks first. */
  readonly onLeave: () => void
  readonly isDirty?: boolean
  readonly width?: FormPageWidth
  /**
   * Material to read while filling in the form, such as a student's
   * submission: beside the form on wide screens, above it on narrow ones.
   */
  readonly reference?: ReactNode
  /** Omitted while the form cannot be shown, such as during loading. */
  readonly actions?: FormPageActions
  /**
   * For a page whose parts each save on their own: the label of the one
   * button that leaves, shown in place of Cancel and Save. Ignored with actions.
   */
  readonly doneLabel?: string
  /**
   * Optional supplementary block rendered below the main form card inside the
   * same width container (outside `<form>`), e.g. live folder file management.
   */
  readonly afterCard?: ReactNode
  readonly children: ReactNode
}

const WIDTH_CLASSES: Readonly<Record<FormPageWidth, string>> = {
  default: 'max-w-3xl',
  wide: 'max-w-4xl',
}

/** A plain left click, which the page may handle; others open a new tab or window. */
function isPlainClick(event: MouseEvent<HTMLAnchorElement>): boolean {
  return (
    event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
  )
}

/**
 * The frame of a page that holds one form: where it sits, what it is, and the
 * way back. While changes are unsaved, any way out of the page asks first:
 * Back, Cancel, the breadcrumbs, the app's other links and the browser's back
 * button. The browser warns on closing or reloading the tab.
 */
export function FormPageLayout({
  title,
  description,
  breadcrumbs,
  backTo,
  backLabel,
  onLeave,
  isDirty = false,
  width = 'default',
  reference,
  actions,
  doneLabel,
  afterCard,
  children,
}: FormPageLayoutProps) {
  const { t } = useI18n()
  const titleId = useId()
  const pending = actions?.pending ?? false
  // Still armed while saving: leaving then would abandon the request's outcome.
  const guard = useUnsavedChangesGuard(isDirty)

  // Back steps through history when it can; other clicks open a new tab.
  const goBack = (event: MouseEvent<HTMLAnchorElement>): void => {
    if (!isPlainClick(event)) {
      return
    }
    event.preventDefault()
    if (!pending) {
      onLeave()
    }
  }

  const hasReference = reference !== undefined

  return (
    <div className={cn('mx-auto w-full space-y-6', hasReference ? undefined : WIDTH_CLASSES[width])}>
      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <Link
            to={backTo}
            onClick={goBack}
            aria-disabled={pending || undefined}
            className={buttonClassName('ghost', 'sm', '-ms-2.5 shrink-0')}
          >
            <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
            <span>{backLabel}</span>
          </Link>
          <span aria-hidden="true" className="hidden h-4 w-px bg-border sm:block" />
          <nav aria-label={t('formPage.breadcrumbAria')} className="min-w-0">
            <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-text-muted">
              {breadcrumbs.map((crumb, index) => (
                <li key={`${index}-${crumb.label}`} className="flex min-w-0 items-center gap-1.5">
                  {index > 0 && (
                    <ChevronRight
                      className="h-3.5 w-3.5 shrink-0 text-text-muted rtl:rotate-180"
                      aria-hidden="true"
                    />
                  )}
                  {crumb.to !== undefined ? (
                    <Link
                      to={crumb.to}
                      className="block max-w-56 truncate rounded-sm underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                    >
                      {crumb.label}
                    </Link>
                  ) : (
                    <span aria-current="page" className="block max-w-64 truncate text-foreground">
                      {crumb.label}
                    </span>
                  )}
                </li>
              ))}
            </ol>
          </nav>
        </div>

        <header className="space-y-1.5">
          <h1
            id={titleId}
            className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground sm:text-3xl"
          >
            {title}
          </h1>
          {description !== undefined && (
            <p className="max-w-prose text-sm leading-relaxed wrap-anywhere text-text-muted">
              {description}
            </p>
          )}
        </header>
      </div>

      <div
        className={
          hasReference
            ? 'grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] lg:items-start'
            : undefined
        }
      >
        {hasReference && <div className="min-w-0">{reference}</div>}

        <section
          aria-labelledby={titleId}
          className={cn(
            'rounded-md border border-border bg-surface shadow-card',
            hasReference && 'lg:sticky lg:top-20',
          )}
        >
          <div className="px-5 py-6 sm:px-8 sm:py-7">{children}</div>

          {(actions !== undefined || doneLabel !== undefined) && (
            <div className="sticky bottom-0 z-10 flex flex-col-reverse gap-2 rounded-b-md border-t border-border bg-surface px-5 py-3.5 sm:flex-row sm:items-center sm:justify-end sm:px-8">
              {isDirty && !pending && (
                <StatusIndicator
                  label={t('formPage.unsavedIndicator')}
                  tone="warning"
                  className="justify-center sm:me-auto sm:justify-start"
                />
              )}
              {actions !== undefined ? (
                <>
                  <Button
                    onClick={onLeave}
                    disabled={pending}
                    className="w-full sm:w-auto"
                  >
                    {t('common.cancel')}
                  </Button>
                  <Button
                    type="submit"
                    form={actions.formId}
                    variant="primary"
                    loading={pending}
                    disabled={actions.submitDisabled}
                    className="w-full sm:w-auto"
                  >
                    {pending ? actions.pendingLabel : actions.submitLabel}
                  </Button>
                </>
              ) : (
                <Button variant="primary" onClick={onLeave} className="w-full sm:w-auto">
                  {doneLabel}
                </Button>
              )}
            </div>
          )}
        </section>
      </div>

      {afterCard}

      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </div>
  )
}
