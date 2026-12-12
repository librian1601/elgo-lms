import { Eye, EyeOff } from 'lucide-react'
import { useState } from 'react'
import { Input } from './Input.tsx'
import type { InputProps } from './Input.tsx'

export interface PasswordInputProps extends Omit<InputProps, 'type' | 'trailing'> {
  /** Name of the button while the password is hidden. */
  readonly showLabel: string
  /** Name of the button while the password is shown. */
  readonly hideLabel: string
}

/** A password field whose writing the user can reveal to check it. */
export function PasswordInput({ showLabel, hideLabel, disabled, ...props }: PasswordInputProps) {
  const [visible, setVisible] = useState(false)
  const Icon = visible ? EyeOff : Eye

  return (
    <Input
      {...props}
      disabled={disabled}
      type={visible ? 'text' : 'password'}
      spellCheck={false}
      autoCapitalize="off"
      trailing={
        <button
          type="button"
          disabled={disabled}
          aria-pressed={visible}
          aria-label={visible ? hideLabel : showLabel}
          title={visible ? hideLabel : showLabel}
          onClick={() => setVisible((current) => !current)}
          className="inline-flex h-7 w-8 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Icon className="h-4 w-4" aria-hidden="true" />
        </button>
      }
    />
  )
}
