import { useId } from 'react'
import { Checkbox, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { DateTimeParts } from '../utils/courseDraft.ts'

const HOURS: readonly string[] = Array.from({ length: 24 }, (_, idx) =>
  String(idx).padStart(2, '0'),
)
const MINUTES: readonly string[] = Array.from({ length: 60 }, (_, idx) =>
  String(idx).padStart(2, '0'),
)

export interface CourseDateTimeFieldProps {
  readonly label: string
  readonly name: string
  readonly value: DateTimeParts
  readonly onChange: (next: DateTimeParts) => void
  /** When set, renders an Enable checkbox that toggles the picker controls. */
  readonly enableable?: {
    readonly checked: boolean
    readonly onChange: (enabled: boolean) => void
    readonly label: string
  }
  readonly hint?: string
  readonly error?: string
}

/**
 * Accessible date + hour + minute picker in the user's local timezone.
 * Values are converted to UTC ISO-8601 when submitted to the API.
 */
export function CourseDateTimeField({
  label,
  name,
  value,
  onChange,
  enableable,
  hint,
  error,
}: CourseDateTimeFieldProps) {
  const { t } = useI18n()
  const baseId = useId()
  const errId = `${baseId}-err`
  const hintId = `${baseId}-hint`
  const disabled = enableable !== undefined && !enableable.checked
  const hasError = error !== undefined && error !== ''

  const controlClass = cn(
    'rounded-sm border bg-surface px-2.5 py-2 text-sm text-foreground tabular-nums',
    'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25',
    'disabled:cursor-not-allowed disabled:bg-surface-muted disabled:text-text-muted',
    hasError ? 'border-danger' : 'border-border',
  )

  return (
    <fieldset className="space-y-2" aria-describedby={hasError ? errId : hint !== undefined ? hintId : undefined}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <legend className="text-sm font-medium text-foreground">{label}</legend>
        {enableable !== undefined && (
          <Checkbox
            label={enableable.label}
            checked={enableable.checked}
            onChange={(event) => enableable.onChange(event.target.checked)}
          />
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-40 flex-1 sm:max-w-52">
          <label htmlFor={`${baseId}-date`} className="sr-only">
            {t('course.form.datePartAria', { field: label })}
          </label>
          <input
            id={`${baseId}-date`}
            name={name}
            type="date"
            value={value.date}
            disabled={disabled}
            aria-invalid={hasError ? true : undefined}
            onChange={(event) => onChange({ ...value, date: event.target.value })}
            className={cn(controlClass, 'w-full')}
          />
        </div>

        <div className="flex items-center gap-1.5">
          <label htmlFor={`${baseId}-hour`} className="sr-only">
            {t('course.form.hourPartAria', { field: label })}
          </label>
          <select
            id={`${baseId}-hour`}
            value={value.hour}
            disabled={disabled}
            onChange={(event) => onChange({ ...value, hour: event.target.value })}
            className={controlClass}
          >
            {HOURS.map((h) => (
              <option key={h} value={h}>
                {h}
              </option>
            ))}
          </select>

          <span className="text-sm font-medium text-text-muted" aria-hidden="true">
            :
          </span>

          <label htmlFor={`${baseId}-minute`} className="sr-only">
            {t('course.form.minutePartAria', { field: label })}
          </label>
          <select
            id={`${baseId}-minute`}
            value={value.minute}
            disabled={disabled}
            onChange={(event) => onChange({ ...value, minute: event.target.value })}
            className={controlClass}
          >
            {MINUTES.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </div>
      </div>

      {hasError ? (
        <p id={errId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : (
        hint !== undefined && (
          <p id={hintId} className="text-xs text-text-muted">
            {hint}
          </p>
        )
      )}
    </fieldset>
  )
}
