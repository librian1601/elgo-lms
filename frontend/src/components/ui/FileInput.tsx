import { useId } from 'react'
import type { InputHTMLAttributes } from 'react'
import { cn } from './cn.ts'

export interface FileInputProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'value' | 'onChange'> {
  readonly label: string
  readonly hint?: string
  readonly error?: string
  readonly onFileChange: (file: File | null) => void
}

export function FileInput({
  label,
  hint,
  error,
  id,
  className,
  onFileChange,
  ...props
}: FileInputProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const errorId = error ? `${inputId}-error` : undefined
  const hintId = hint ? `${inputId}-hint` : undefined

  return (
    <div className="space-y-1.5">
      <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
        {label}
      </label>
      <input
        id={inputId}
        type="file"
        aria-invalid={errorId !== undefined ? true : undefined}
        aria-describedby={errorId ?? hintId}
        onChange={(event) => onFileChange(event.target.files?.[0] ?? null)}
        className={cn(
          'block w-full rounded-sm border bg-surface p-1.5 text-sm text-foreground',
          'file:mr-3 file:cursor-pointer file:rounded-sm file:border file:border-border file:bg-surface-muted file:px-3 file:py-1 file:text-sm file:font-medium file:text-foreground',
          'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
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
