import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { RegistrationMode } from '../../iam/registration/types.ts'
import type {
  AuthSettings,
  SmtpEncryption,
  SmtpFailure,
  SmtpSettings,
  UpdateAuthSettingsRequest,
  UpdateSmtpSettingsRequest,
} from './types.ts'

// The rules of the email and registration settings, without React or Vite, so
// that the node test runner can load them.

const MAX_PORT = 65535

const USUAL_PORTS: Readonly<Record<SmtpEncryption, string>> = {
  starttls: '587',
  tls: '465',
  none: '25',
}

export function isSmtpEncryption(value: unknown): value is SmtpEncryption {
  return value === 'starttls' || value === 'tls' || value === 'none'
}

/** What happens to a stored password or secret on saving. It can never be read back. */
export type SecretAction = 'keep' | 'replace' | 'clear'

export interface SmtpDraft {
  readonly enabled: boolean
  readonly host: string
  readonly port: string
  readonly encryption: SmtpEncryption
  readonly username: string
  readonly passwordAction: SecretAction
  readonly password: string
  readonly fromName: string
  readonly fromAddress: string
}

export function smtpDraftOf(settings: SmtpSettings): SmtpDraft {
  return {
    enabled: settings.enabled,
    host: settings.host,
    port: String(settings.port),
    encryption: settings.encryption,
    username: settings.username,
    // Without a stored password the field is simply open.
    passwordAction: settings.has_password ? 'keep' : 'replace',
    password: '',
    fromName: settings.from_name,
    fromAddress: settings.from_address,
  }
}

/** Another encryption brings its usual port along, unless the port is a custom one. */
export function withEncryption(
  draft: SmtpDraft,
  encryption: SmtpEncryption,
): Pick<SmtpDraft, 'encryption' | 'port'> {
  const isUsual = draft.port.trim() === USUAL_PORTS[draft.encryption]
  return { encryption, port: isUsual ? USUAL_PORTS[encryption] : draft.port }
}

/** Zero for anything that is not a port, which the server refuses by name. */
function portNumber(text: string): number {
  const port = Number(text.trim())
  return Number.isInteger(port) && port >= 1 && port <= MAX_PORT ? port : 0
}

export function smtpRequestOf(draft: SmtpDraft): UpdateSmtpSettingsRequest {
  return {
    enabled: draft.enabled,
    host: draft.host.trim(),
    port: portNumber(draft.port),
    encryption: draft.encryption,
    username: draft.username.trim(),
    from_name: draft.fromName.trim(),
    from_address: draft.fromAddress.trim(),
    // Left out, the server keeps the password it has.
    ...(draft.passwordAction === 'replace' && draft.password !== ''
      ? { password: draft.password }
      : {}),
    ...(draft.passwordAction === 'clear' ? { clear_password: true } : {}),
  }
}

/** Whether saving the draft would change anything. */
export function isSmtpDraftDirty(draft: SmtpDraft, settings: SmtpSettings): boolean {
  return (
    JSON.stringify(smtpRequestOf(draft)) !== JSON.stringify(smtpRequestOf(smtpDraftOf(settings)))
  )
}

/** A test needs a stored server and sender; the settings may still be off. */
export function canTestSmtp(settings: SmtpSettings): boolean {
  return settings.host !== '' && settings.from_address !== ''
}

/** What to do about a failed test email, by the step that failed. */
export const SMTP_FAILURE_KEYS: Readonly<Record<SmtpFailure, TranslationKey>> = {
  host_not_found: 'admin.smtp.failure.hostNotFound',
  connection_failed: 'admin.smtp.failure.connectionFailed',
  timeout: 'admin.smtp.failure.timeout',
  starttls_unsupported: 'admin.smtp.failure.starttlsUnsupported',
  tls_failed: 'admin.smtp.failure.tlsFailed',
  insecure_auth: 'admin.smtp.failure.insecureAuth',
  auth_failed: 'admin.smtp.failure.authFailed',
  sender_rejected: 'admin.smtp.failure.senderRejected',
  recipient_rejected: 'admin.smtp.failure.recipientRejected',
  message_rejected: 'admin.smtp.failure.messageRejected',
  invalid_message: 'admin.smtp.failure.invalidMessage',
  password_unreadable: 'admin.smtp.failure.passwordUnreadable',
}

export function isSmtpFailure(value: unknown): value is SmtpFailure {
  return typeof value === 'string' && Object.hasOwn(SMTP_FAILURE_KEYS, value)
}

/** Domains written one per line or separated by commas, spaces or semicolons. */
export function parseDomains(text: string): string[] {
  const domains = text
    .split(/[\s,;]+/)
    .map((domain) => domain.replace(/^@/, '').toLowerCase())
    .filter((domain) => domain !== '')
  return [...new Set(domains)]
}

/** Registering by email does nothing while the server cannot send email. */
export function isRegistrationBlocked(mode: RegistrationMode, smtpConfigured: boolean): boolean {
  return mode !== 'closed' && !smtpConfigured
}

export interface AuthDraft {
  readonly mode: RegistrationMode
  readonly domains: string
  readonly googleEnabled: boolean
  readonly googleClientId: string
  readonly googleSecretAction: SecretAction
  readonly googleSecret: string
}

export function authDraftOf(settings: AuthSettings): AuthDraft {
  return {
    mode: settings.registration_mode,
    domains: settings.allowed_email_domains.join('\n'),
    googleEnabled: settings.google_oauth_enabled,
    googleClientId: settings.google_client_id,
    googleSecretAction: settings.has_google_client_secret ? 'keep' : 'replace',
    googleSecret: '',
  }
}

export function authRequestOf(draft: AuthDraft): UpdateAuthSettingsRequest {
  // Google's secrets hold no blanks, so any around one came with the copying.
  const secret = draft.googleSecret.trim()
  return {
    registration_mode: draft.mode,
    allowed_email_domains: parseDomains(draft.domains),
    google_oauth_enabled: draft.googleEnabled,
    google_client_id: draft.googleClientId.trim(),
    // Left out, the server keeps the secret it has.
    ...(draft.googleSecretAction === 'replace' && secret !== ''
      ? { google_client_secret: secret }
      : {}),
    ...(draft.googleSecretAction === 'clear' ? { clear_google_client_secret: true } : {}),
  }
}

/** Whether saving the draft would change anything. */
export function isAuthDraftDirty(draft: AuthDraft, settings: AuthSettings): boolean {
  return (
    JSON.stringify(authRequestOf(draft)) !== JSON.stringify(authRequestOf(authDraftOf(settings)))
  )
}

export type GoogleField = 'google_client_id' | 'google_client_secret'

/**
 * What is missing before Google sign-in can be turned on, by the names the
 * server uses. It would refuse the same; turned off, both may stay empty.
 */
export function validateGoogle(
  draft: AuthDraft,
  hasStoredSecret: boolean,
): Readonly<Partial<Record<GoogleField, TranslationKey>>> {
  if (!draft.googleEnabled) {
    return {}
  }
  const request = authRequestOf(draft)
  const hasSecret =
    request.google_client_secret !== undefined ||
    (hasStoredSecret && request.clear_google_client_secret !== true)
  return {
    ...(request.google_client_id === '' ? { google_client_id: 'admin.auth.googleIdMissing' } : {}),
    ...(hasSecret ? {} : { google_client_secret: 'admin.auth.googleSecretMissing' }),
  }
}

/** Turned on and saved, yet unusable: the stored secret can no longer be read. */
export function isGoogleSecretUnreadable(settings: AuthSettings): boolean {
  return (
    settings.google_oauth_enabled && settings.has_google_client_secret && !settings.google_configured
  )
}
