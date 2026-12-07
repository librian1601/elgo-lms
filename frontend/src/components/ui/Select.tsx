import { useId } from 'react'
import type { SelectHTMLAttributes } from 'react'
import { cn } from './cn.ts'

export interface SelectOption {
  readonly value: string
  readonly label: string
  readonly disabled?: boolean
}

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  readonly label?: string
  readonly hint?: string
  readonly error?: string
  readonly options: readonly SelectOption[]
  readonly placeholder?: string
}

export function Select({
  label,
  hint,
  error,
  options,
  placeholder,
  id,
  className,
  ...props
}: SelectProps) {
  const generatedId = useId()
  const selectId = id ?? generatedId
  const errorId = error !== undefined && error.length > 0 ? `${selectId}-error` : undefined
  const hintId = hint !== undefined && hint.length > 0 ? `${selectId}-hint` : undefined
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined

  return (
    <div className="space-y-1.5">
      {label !== undefined && (
        <label htmlFor={selectId} className="block text-sm font-medium text-foreground">
          {label}
        </label>
      )}
      <select
        id={selectId}
        aria-invalid={errorId !== undefined ? true : undefined}
        aria-describedby={describedBy}
        className={cn(
          'block h-9 w-full rounded-sm border bg-surface px-3 text-sm text-foreground transition-colors',
          'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary',
          'disabled:cursor-not-allowed disabled:bg-surface-muted disabled:text-text-muted',
          errorId !== undefined ? 'border-danger' : 'border-border',
          className,
        )}
        {...props}
      >
        {placeholder !== undefined && <option value="">{placeholder}</option>}
        {options.map((option) => (
          <option key={option.value} value={option.value} disabled={option.disabled}>
            {option.label}
          </option>
        ))}
      </select>
      {hintId !== undefined && errorId === undefined && (
        <p id={hintId} className="text-xs text-text-muted">
          {hint}
        </p>
      )}
      {errorId !== undefined && (
        <p id={errorId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
