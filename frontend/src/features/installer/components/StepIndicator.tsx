import { Check } from 'lucide-react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { INSTALLER_STEPS, STEP_LABEL_KEYS } from '../draft.ts'
import type { InstallerStepId } from '../draft.ts'

export interface StepIndicatorProps {
  readonly currentStep: InstallerStepId
  readonly disabled?: boolean
  readonly onSelectStep: (step: InstallerStepId) => void
}

export function StepIndicator({
  currentStep,
  disabled = false,
  onSelectStep,
}: StepIndicatorProps) {
  const { t } = useI18n()
  const currentIndex = INSTALLER_STEPS.indexOf(currentStep)
  const total = INSTALLER_STEPS.length
  const currentLabel = t(STEP_LABEL_KEYS[currentStep])

  return (
    <nav aria-label={t('install.stepsAria')} className="mb-6">
      {/* Compact mobile progress header */}
      <div className="space-y-2.5 md:hidden">
        <div className="flex items-baseline justify-between gap-3">
          <p className="text-xs font-medium text-text-muted tabular-nums">
            {t('install.stepCounter', { current: currentIndex + 1, total })}
          </p>
          <p className="text-sm font-medium text-foreground">{currentLabel}</p>
        </div>
        <div className="grid grid-cols-5 gap-1.5" aria-hidden="true">
          {INSTALLER_STEPS.map((step, index) => (
            <span
              key={step}
              className={cn(
                'h-1 rounded-sm transition-colors',
                index <= currentIndex ? 'bg-primary' : 'bg-border',
              )}
            />
          ))}
        </div>
      </div>

      {/* Editorial desktop rail */}
      <ol className="hidden grid-cols-5 gap-3 md:grid">
        {INSTALLER_STEPS.map((step, index) => {
          const isCompleted = index < currentIndex
          const isCurrent = index === currentIndex
          const canNavigate = isCompleted && !disabled
          const label = t(STEP_LABEL_KEYS[step])

          const marker = (
            <span
              aria-hidden="true"
              className={cn(
                'inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-sm border font-mono text-xs font-medium tabular-nums transition-colors',
                isCurrent && 'border-primary bg-primary text-primary-foreground',
                isCompleted && 'border-primary bg-surface text-primary',
                !isCurrent && !isCompleted && 'border-border bg-surface text-text-muted',
              )}
            >
              {isCompleted ? <Check className="h-3.5 w-3.5" /> : index + 1}
            </span>
          )

          const srStatus = isCompleted
            ? `, ${t('install.stepCompleted')}`
            : isCurrent
              ? `, ${t('install.stepCurrent')}`
              : ''

          return (
            <li key={step} className="min-w-0">
              {canNavigate ? (
                <button
                  type="button"
                  onClick={() => onSelectStep(step)}
                  className={cn(
                    'group flex w-full cursor-pointer flex-col gap-1.5 rounded-sm border-t-2 border-primary pt-2.5 text-start transition-colors',
                    'hover:opacity-85 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  )}
                >
                  <span className="flex items-center gap-2">
                    {marker}
                    <span className="truncate text-xs font-medium text-foreground group-hover:text-primary">
                      {label}
                    </span>
                  </span>
                  <span className="sr-only">{srStatus}</span>
                </button>
              ) : (
                <div
                  aria-current={isCurrent ? 'step' : undefined}
                  className={cn(
                    'flex flex-col gap-1.5 border-t-2 pt-2.5',
                    isCurrent ? 'border-primary' : 'border-border',
                  )}
                >
                  <span className="flex items-center gap-2">
                    {marker}
                    <span
                      className={cn(
                        'truncate text-xs font-medium',
                        isCurrent ? 'text-foreground' : 'text-text-muted',
                      )}
                    >
                      {label}
                    </span>
                  </span>
                  {srStatus.length > 0 && <span className="sr-only">{srStatus}</span>}
                </div>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
