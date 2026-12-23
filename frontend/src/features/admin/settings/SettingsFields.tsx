import type { ReactNode } from 'react'
import { Button, PasswordInput, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { SecretAction } from './settingsLogic.ts'

export interface FormGroupProps {
  readonly title: string
  readonly description?: string
  readonly children: ReactNode
}

/** A titled part of a settings form, set off by a line rather than a box. */
export function FormGroup({ title, description, children }: FormGroupProps) {
  return (
    <section className="space-y-4 border-t border-border pt-6">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-medium tracking-tight text-foreground">{title}</h2>
        {description !== undefined && <p className="text-sm text-text-muted">{description}</p>}
      </div>
      {children}
    </section>
  )
}

export interface StoredSecretFieldProps {
  readonly name: string
  readonly label: string
  readonly hint: string
  /** That there is one, that saving removes it, and the way back from either change. */
  readonly storedText: string
  readonly removingText: string
  readonly keepText: string
  readonly value: string
  readonly action: SecretAction
  readonly isStored: boolean
  readonly error: string | undefined
  readonly onChange: (value: string, action: SecretAction) => void
}

/** A stored secret never comes back from the server: only that there is one. */
export function StoredSecretField({
  name,
  label,
  hint,
  storedText,
  removingText,
  keepText,
  value,
  action,
  isStored,
  error,
  onChange,
}: StoredSecretFieldProps) {
  const { t } = useI18n()

  if (action !== 'replace') {
    const isRemoving = action === 'clear'
    return (
      <div className="space-y-1.5">
        <p className="text-sm font-medium text-foreground">{label}</p>
        <div className="flex min-h-9 flex-wrap items-center gap-x-3 gap-y-1">
          <StatusIndicator
            label={isRemoving ? removingText : storedText}
            tone={isRemoving ? 'warning' : 'success'}
          />
          {isRemoving ? (
            <Button size="sm" variant="ghost" onClick={() => onChange('', 'keep')}>
              {keepText}
            </Button>
          ) : (
            <span className="inline-flex items-center gap-1">
              <Button size="sm" variant="secondary" onClick={() => onChange('', 'replace')}>
                {t('admin.smtp.passwordChange')}
              </Button>
              <Button size="sm" variant="ghost-danger" onClick={() => onChange('', 'clear')}>
                {t('admin.smtp.passwordRemove')}
              </Button>
            </span>
          )}
        </div>
        {error !== undefined && (
          <p role="alert" className="text-xs text-danger">
            {error}
          </p>
        )}
      </div>
    )
  }

  return (
    <div className="space-y-1.5">
      <PasswordInput
        label={label}
        name={name}
        value={value}
        onChange={(event) => onChange(event.target.value, 'replace')}
        showLabel={t('auth.showPassword')}
        hideLabel={t('auth.hidePassword')}
        hint={hint}
        error={error}
        // Keeps browsers from filling in the administrator's own password.
        autoComplete="new-password"
        autoFocus={isStored}
      />
      {isStored && (
        <Button size="sm" variant="ghost" onClick={() => onChange('', 'keep')}>
          {keepText}
        </Button>
      )}
    </div>
  )
}
