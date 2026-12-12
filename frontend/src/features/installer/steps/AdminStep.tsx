import { Info } from 'lucide-react'
import type { FormEvent } from 'react'
import { Button, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import {
  INSTALLER_ADMIN_USERNAME,
  MAX_ADMIN_PASSWORD_LENGTH,
  MAX_EMAIL_LENGTH,
  MAX_FULL_NAME_LENGTH,
  MIN_ADMIN_PASSWORD_LENGTH,
} from '../draft.ts'
import type { AdminDraft } from '../draft.ts'

export interface AdminStepProps {
  readonly admin: AdminDraft
  readonly fieldErrors: Readonly<Record<string, string>>
  readonly onChange: (changes: Partial<AdminDraft>) => void
  readonly onBack: () => void
  readonly onNext: () => void
}

export function AdminStep({
  admin,
  fieldErrors,
  onChange,
  onBack,
  onNext,
}: AdminStepProps) {
  const { t } = useI18n()

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault()
    onNext()
  }

  return (
    <form onSubmit={handleSubmit} noValidate>
      <div className="space-y-6 px-6 py-6 sm:px-8 sm:py-7">
        <div className="flex items-start gap-2.5 border-s-2 border-primary bg-surface-muted/60 px-4 py-3 text-sm text-foreground">
          <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
          <p className="leading-relaxed">
            {t('install.admin.usernameNote', { username: INSTALLER_ADMIN_USERNAME })}
          </p>
        </div>

        <div className="space-y-4">
          <Input
            label={t('install.admin.fullName')}
            name="admin.full_name"
            value={admin.fullName}
            onChange={(event) => onChange({ fullName: event.target.value })}
            maxLength={MAX_FULL_NAME_LENGTH}
            error={fieldErrors['admin.full_name']}
            autoComplete="name"
            required
            autoFocus
          />

          <Input
            label={t('install.admin.email')}
            name="admin.email"
            type="email"
            value={admin.email}
            onChange={(event) => onChange({ email: event.target.value })}
            maxLength={MAX_EMAIL_LENGTH}
            error={fieldErrors['admin.email']}
            autoComplete="email"
            spellCheck={false}
            required
          />
        </div>

        <div className="grid gap-4 border-t border-border pt-6 sm:grid-cols-2">
          <Input
            label={t('install.admin.password')}
            name="admin.password"
            type="password"
            value={admin.password}
            onChange={(event) => onChange({ password: event.target.value })}
            minLength={MIN_ADMIN_PASSWORD_LENGTH}
            maxLength={MAX_ADMIN_PASSWORD_LENGTH}
            hint={t('install.admin.passwordHint')}
            error={fieldErrors['admin.password']}
            autoComplete="new-password"
            required
          />

          <Input
            label={t('install.admin.confirmPassword')}
            name="admin.confirm_password"
            type="password"
            value={admin.confirmPassword}
            onChange={(event) => onChange({ confirmPassword: event.target.value })}
            maxLength={MAX_ADMIN_PASSWORD_LENGTH}
            error={fieldErrors['admin.confirm_password']}
            autoComplete="new-password"
            required
          />
        </div>
      </div>

      <div className="flex items-center justify-between gap-3 border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="ghost" onClick={onBack}>
          {t('install.back')}
        </Button>
        <Button type="submit" variant="primary">
          {t('install.next')}
        </Button>
      </div>
    </form>
  )
}
