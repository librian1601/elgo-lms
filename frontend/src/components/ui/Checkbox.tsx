import { useId } from 'react'
import type { InputHTMLAttributes } from 'react'

export interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
  readonly label: string
  readonly hint?: string
}

export function Checkbox({ label, hint, id, ...props }: CheckboxProps) {
  const generatedId = useId()
  const checkboxId = id ?? generatedId
  const hintId = hint ? `${checkboxId}-hint` : undefined

  return (
    <div className="space-y-1">
      <label
        htmlFor={checkboxId}
        className="flex cursor-pointer items-center gap-2.5 text-sm font-medium text-foreground"
      >
        <input
          id={checkboxId}
          type="checkbox"
          aria-describedby={hintId}
          className="h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
          {...props}
        />
        <span>{label}</span>
      </label>
      {hintId !== undefined && (
        <p id={hintId} className="pl-6.5 text-xs text-text-muted">
          {hint}
        </p>
      )}
    </div>
  )
}
