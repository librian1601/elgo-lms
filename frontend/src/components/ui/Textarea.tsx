import { useId } from 'react'
import type { TextareaHTMLAttributes } from 'react'
import { cn } from './cn.ts'

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  readonly label: string
  readonly hint?: string
  readonly error?: string
}

export function Textarea({ label, hint, error, id, className, ...props }: TextareaProps) {
  const generatedId = useId()
  const textareaId = id ?? generatedId
  const errorId = error ? `${textareaId}-error` : undefined
  const hintId = hint ? `${textareaId}-hint` : undefined

  return (
    <div className="space-y-1.5">
      <label htmlFor={textareaId} className="block text-sm font-medium text-foreground">
        {label}
      </label>
      <textarea
        id={textareaId}
        rows={3}
        aria-invalid={errorId !== undefined ? true : undefined}
        aria-describedby={errorId ?? hintId}
        className={cn(
          'block w-full rounded-sm border bg-surface px-3 py-2 text-sm text-foreground placeholder:text-text-muted transition-colors',
          'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary',
          errorId !== undefined ? 'border-danger' : 'border-border',
          className,
        )}
        {...props}
      />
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
