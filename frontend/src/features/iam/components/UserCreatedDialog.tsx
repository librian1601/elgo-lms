import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { Button, Dialog } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

export interface CreatedAccount {
  readonly username: string
  readonly email?: string
  /** The generated password, shown this once. */
  readonly password?: string
  /** Whether the administrator asked to email the generated password. */
  readonly notifyRequested?: boolean
  /** Whether the SMTP server accepted the credentials email. */
  readonly emailNotified?: boolean
  /** Why the picture was not saved, if it was not. */
  readonly pictureError?: string
}

export interface UserCreatedDialogProps {
  readonly account: CreatedAccount | null
  readonly onDone: () => void
}

type CopyState = 'idle' | 'copied' | 'failed'

/**
 * What the administrator must know before leaving the new account: its
 * generated password, which cannot be read again, and a picture that failed.
 */
export function UserCreatedDialog({ account, onDone }: UserCreatedDialogProps) {
  const { t } = useI18n()
  const [copy, setCopy] = useState<CopyState>('idle')
  const password = account?.password

  const copyPassword = async () => {
    if (password === undefined) {
      return
    }
    try {
      await navigator.clipboard.writeText(password)
      setCopy('copied')
    } catch {
      setCopy('failed')
    }
  }

  return (
    <Dialog
      open={account !== null}
      onClose={onDone}
      title={t('userForm.createdTitle')}
      description={t('userForm.createdBody', { username: account?.username ?? '' })}
      closeOnBackdrop={false}
      footer={
        <Button variant="primary" onClick={onDone}>
          {t('userForm.done')}
        </Button>
      }
    >
      <div className="space-y-4">
        {password !== undefined && (
          <div className="space-y-3">
            <div className="space-y-1.5">
              <p className="text-sm font-medium text-foreground">{t('userForm.generatedPassword')}</p>
              <div className="flex items-center gap-2">
                <output
                  aria-live="off"
                  className="block min-w-0 flex-1 select-all truncate rounded-sm border border-border bg-surface-muted px-3 py-2 font-mono text-sm text-foreground"
                >
                  {password}
                </output>
                <Button variant="secondary" onClick={() => void copyPassword()}>
                  {copy === 'copied' ? (
                    <Check className="h-4 w-4" aria-hidden="true" />
                  ) : (
                    <Copy className="h-4 w-4" aria-hidden="true" />
                  )}
                  {copy === 'copied' ? t('userForm.copied') : t('userForm.copy')}
                </Button>
              </div>
              <p role="status" className="text-xs text-text-muted">
                {copy === 'failed' ? t('userForm.copyFailed') : t('userForm.generatedPasswordOnce')}
              </p>
            </div>
            {account?.emailNotified === true ? (
              <p
                role="status"
                className="rounded-sm border border-success bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
              >
                {t('userForm.passwordEmailSent', { email: account.email ?? '' })}
              </p>
            ) : account?.notifyRequested === true ? (
              <p
                role="status"
                className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
              >
                {t('userForm.passwordEmailFallback')}
              </p>
            ) : (
              <p className="rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm text-text-muted">
                {t('userForm.smtpInactive')}
              </p>
            )}
          </div>
        )}
        {account?.pictureError !== undefined && (
          <p
            role="alert"
            className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
          >
            {t('userForm.pictureFailedAfterCreate', { message: account.pictureError })}
          </p>
        )}
      </div>
    </Dialog>
  )
}
