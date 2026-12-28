import { KeyRound, ShieldCheck } from 'lucide-react'
import { API_BASE_URL } from '../../../api/types.ts'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { AuthConfig } from '../registration/types.ts'
import { casStartUrl, googleStartUrl, hasAnyRedirectProvider, oidcStartUrl } from './oauthLogic.ts'

/** In the color of the text around it, so it is as legible in the dark theme. */
export function GoogleIcon({ className }: { readonly className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M12.48 10.92v3.28h7.84c-.24 1.84-.85 3.19-1.79 4.13-1.15 1.15-2.93 2.4-6.05 2.4-4.83 0-8.6-3.89-8.6-8.72s3.77-8.72 8.6-8.72c2.6 0 4.51 1.03 5.91 2.35l2.31-2.31C18.75 1.44 16.13 0 12.48 0 5.87 0 .31 5.39.31 12s5.56 12 12.17 12c3.57 0 6.27-1.17 8.37-3.36 2.16-2.16 2.84-5.21 2.84-7.67 0-.76-.05-1.47-.17-2.05H12.48z" />
    </svg>
  )
}

export interface GoogleSignInProps {
  /** Below another way to sign in or register, with "or" between the two. */
  readonly divided?: boolean
}

/** A link and not a request: the browser itself has to go to Google. */
export function GoogleSignIn({ divided = false }: GoogleSignInProps) {
  const { t } = useI18n()
  return (
    <div className="space-y-4">
      {divided && (
        <div className="flex items-center gap-3">
          <span className="h-px flex-1 bg-border" aria-hidden="true" />
          <span className="text-xs text-text-muted">{t('auth.or')}</span>
          <span className="h-px flex-1 bg-border" aria-hidden="true" />
        </div>
      )}
      <a href={googleStartUrl(API_BASE_URL)} className={buttonClassName('secondary', 'md', 'w-full')}>
        <GoogleIcon className="h-4 w-4" />
        {t('auth.continueWithGoogle')}
      </a>
    </div>
  )
}

export interface SsoSignInButtonsProps {
  readonly config: AuthConfig | undefined
  readonly divided?: boolean
}

/** Renders browser-redirect SSO buttons for every enabled provider (Google, OIDC, CAS). */
export function SsoSignInButtons({ config, divided = false }: SsoSignInButtonsProps) {
  const { t } = useI18n()
  if (config === undefined || !hasAnyRedirectProvider(config)) {
    return null
  }
  return (
    <div className="space-y-3">
      {divided && (
        <div className="flex items-center gap-3">
          <span className="h-px flex-1 bg-border" aria-hidden="true" />
          <span className="text-xs text-text-muted">{t('auth.or')}</span>
          <span className="h-px flex-1 bg-border" aria-hidden="true" />
        </div>
      )}
      <div className="space-y-2.5">
        {config.google_oauth_enabled && (
          <a
            href={googleStartUrl(API_BASE_URL)}
            className={buttonClassName('secondary', 'md', 'w-full')}
          >
            <GoogleIcon className="h-4 w-4" />
            <span>{t('auth.continueWithGoogle')}</span>
          </a>
        )}
        {config.oidc_enabled && (
          <a
            href={oidcStartUrl(API_BASE_URL)}
            className={buttonClassName('secondary', 'md', 'w-full')}
          >
            <ShieldCheck className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span className="truncate">
              {t('auth.continueWithProvider', { name: config.oidc_display_name })}
            </span>
          </a>
        )}
        {config.cas_enabled && (
          <a
            href={casStartUrl(API_BASE_URL)}
            className={buttonClassName('secondary', 'md', 'w-full')}
          >
            <KeyRound className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span className="truncate">
              {t('auth.continueWithProvider', { name: config.cas_display_name })}
            </span>
          </a>
        )}
      </div>
    </div>
  )
}
