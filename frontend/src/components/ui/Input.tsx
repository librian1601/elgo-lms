import { useId } from 'react'
import type { InputHTMLAttributes, ReactNode } from 'react'
import { cn } from './cn.ts'

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  readonly label?: string
  readonly hint?: string
  readonly error?: string
  readonly mono?: boolean
  /** A control inside the field's end edge, such as a show password button. */
  readonly trailing?: ReactNode
}

export function Input({
  label,
  hint,
  error,
  mono = false,
  trailing,
  id,
  className,
  ...props
}: InputProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const errorId = error !== undefined && error.length > 0 ? `${inputId}-error` : undefined
  const hintId = hint !== undefined && hint.length > 0 ? `${inputId}-hint` : undefined
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined

  return (
    <div className="space-y-1.5">
      {label !== undefined && (
        <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
          {label}
        </label>
      )}
      <div className="relative">
        <input
          id={inputId}
          aria-invalid={errorId !== undefined ? true : undefined}
          aria-describedby={describedBy}
          className={cn(
            'block h-9 w-full rounded-sm border bg-surface px-3 text-sm text-foreground placeholder:text-text-muted transition-colors',
            'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary',
            'disabled:cursor-not-allowed disabled:bg-surface-muted disabled:text-text-muted',
            errorId !== undefined ? 'border-danger' : 'border-border',
            mono && 'font-mono tabular-nums',
            trailing !== undefined && 'pe-10',
            className,
          )}
          {...props}
        />
        {trailing !== undefined && (
          <div className="absolute inset-y-0 end-0 flex items-center pe-1">{trailing}</div>
        )}
      </div>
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
