import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { buttonClassName } from './buttonStyles.ts'
import type { ButtonSize, ButtonVariant } from './buttonStyles.ts'

export type { ButtonSize, ButtonVariant } from './buttonStyles.ts'

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  readonly variant?: ButtonVariant
  readonly size?: ButtonSize
  readonly loading?: boolean
  readonly children: ReactNode
}

export function Button({
  variant = 'secondary',
  size = 'md',
  loading = false,
  disabled,
  type = 'button',
  className,
  children,
  ...props
}: ButtonProps) {
  const isDisabled = Boolean(disabled || loading)

  return (
    <button
      type={type}
      disabled={isDisabled}
      aria-busy={loading || undefined}
      className={buttonClassName(variant, size, className)}
      {...props}
    >
      {children}
    </button>
  )
}
