import { useId } from 'react'
import { cn } from './cn.ts'

export interface RadioOption<T extends string> {
  readonly value: T
  readonly label: string
  readonly hint?: string
  /** Shown but not selectable, such as an option that is not available yet. */
  readonly disabled?: boolean
}

export interface RadioGroupProps<T extends string> {
  readonly legend: string
  readonly name: string
  readonly value: T
  readonly options: readonly RadioOption<T>[]
  readonly onChange: (value: T) => void
  /** One column suits options whose hints are sentences. */
  readonly columns?: 1 | 2
}

export function RadioGroup<T extends string>({
  legend,
  name,
  value,
  options,
  onChange,
  columns = 2,
}: RadioGroupProps<T>) {
  const id = useId()

  return (
    <fieldset>
      <legend className="mb-1.5 text-sm font-medium text-foreground">{legend}</legend>
      <div className={cn('grid gap-x-4', columns === 2 && 'sm:grid-cols-2')}>
        {options.map((option) => (
          <label
            key={option.value}
            htmlFor={`${id}-${option.value}`}
            className={cn(
              'flex items-start gap-2.5 border-t border-border py-2.5 text-sm text-foreground',
              option.disabled === true ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
            )}
          >
            <input
              id={`${id}-${option.value}`}
              type="radio"
              name={name}
              value={option.value}
              checked={value === option.value}
              disabled={option.disabled}
              onChange={() => onChange(option.value)}
              className="mt-1 h-4 w-4 shrink-0 cursor-pointer accent-primary disabled:cursor-not-allowed"
            />
            <span className="min-w-0">
              <span className="block font-medium">{option.label}</span>
              {option.hint !== undefined && (
                <span className="block text-xs text-text-muted">{option.hint}</span>
              )}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
