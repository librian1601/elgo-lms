import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { RegistrationMode } from '../../iam/registration/types.ts'
import type {
  AuthSettings,
  CasVersion,
  LdapEncryption,
  SmtpEncryption,
  SmtpFailure,
  SmtpSettings,
  UpdateAuthSettingsRequest,
  UpdateSmtpSettingsRequest,
} from './types.ts'

// The rules of the email, registration, and enterprise auth settings, without
// React or Vite, so that the node test runner can load them directly.

const MAX_PORT = 65535

const USUAL_PORTS: Readonly<Record<SmtpEncryption, string>> = {
  starttls: '587',
  tls: '465',
  none: '25',
}

const USUAL_LDAP_PORTS: Readonly<Record<LdapEncryption, string>> = {
  ldaps: '636',
  starttls: '389',
  none: '389',
}

export function isSmtpEncryption(value: unknown): value is SmtpEncryption {
  return value === 'starttls' || value === 'tls' || value === 'none'
}

export function isLdapEncryption(value: unknown): value is LdapEncryption {
  return value === 'ldaps' || value === 'starttls' || value === 'none'
}

export function isCasVersion(value: unknown): value is CasVersion {
  return value === '2.0' || value === '3.0'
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

  readonly oidcEnabled: boolean
  readonly oidcDisplayName: string
  readonly oidcIssuerUrl: string
  readonly oidcClientId: string
  readonly oidcSecretAction: SecretAction
  readonly oidcSecret: string
  readonly oidcScopes: string

  readonly ldapEnabled: boolean
  readonly ldapDisplayName: string
  readonly ldapHost: string
  readonly ldapPort: string
  readonly ldapEncryption: LdapEncryption
  readonly ldapBindDn: string
  readonly ldapPasswordAction: SecretAction
  readonly ldapPassword: string
  readonly ldapBaseDn: string
  readonly ldapUserFilter: string
  readonly ldapAttrId: string
  readonly ldapAttrUsername: string
  readonly ldapAttrEmail: string
  readonly ldapAttrFirstName: string
  readonly ldapAttrLastName: string
  readonly ldapTlsSkipVerify: boolean

  readonly casEnabled: boolean
  readonly casDisplayName: string
  readonly casBaseUrl: string
  readonly casVersion: CasVersion
  readonly casAttrEmail: string
  readonly casAttrFirstName: string
  readonly casAttrLastName: string
  readonly casEmailDomainFallback: string
}

export function authDraftOf(settings: AuthSettings): AuthDraft {
  return {
    mode: settings.registration_mode,
    domains: settings.allowed_email_domains.join('\n'),

    googleEnabled: settings.google_oauth_enabled,
    googleClientId: settings.google_client_id,
    googleSecretAction: settings.has_google_client_secret ? 'keep' : 'replace',
    googleSecret: '',

    oidcEnabled: settings.oidc_enabled,
    oidcDisplayName: settings.oidc_display_name,
    oidcIssuerUrl: settings.oidc_issuer_url,
    oidcClientId: settings.oidc_client_id,
    oidcSecretAction: settings.has_oidc_client_secret ? 'keep' : 'replace',
    oidcSecret: '',
    oidcScopes: settings.oidc_scopes,

    ldapEnabled: settings.ldap_enabled,
    ldapDisplayName: settings.ldap_display_name,
    ldapHost: settings.ldap_host,
    ldapPort: String(settings.ldap_port),
    ldapEncryption: settings.ldap_encryption,
    ldapBindDn: settings.ldap_bind_dn,
    ldapPasswordAction: settings.has_ldap_bind_password ? 'keep' : 'replace',
    ldapPassword: '',
    ldapBaseDn: settings.ldap_base_dn,
    ldapUserFilter: settings.ldap_user_filter,
    ldapAttrId: settings.ldap_attr_id,
    ldapAttrUsername: settings.ldap_attr_username,
    ldapAttrEmail: settings.ldap_attr_email,
    ldapAttrFirstName: settings.ldap_attr_first_name,
    ldapAttrLastName: settings.ldap_attr_last_name,
    ldapTlsSkipVerify: settings.ldap_tls_skip_verify,

    casEnabled: settings.cas_enabled,
    casDisplayName: settings.cas_display_name,
    casBaseUrl: settings.cas_base_url,
    casVersion: settings.cas_version,
    casAttrEmail: settings.cas_attr_email,
    casAttrFirstName: settings.cas_attr_first_name,
    casAttrLastName: settings.cas_attr_last_name,
    casEmailDomainFallback: settings.cas_email_domain_fallback,
  }
}

export function withLdapEncryption(
  draft: AuthDraft,
  ldapEncryption: LdapEncryption,
): Pick<AuthDraft, 'ldapEncryption' | 'ldapPort'> {
  const isUsual = draft.ldapPort.trim() === USUAL_LDAP_PORTS[draft.ldapEncryption]
  return { ldapEncryption, ldapPort: isUsual ? USUAL_LDAP_PORTS[ldapEncryption] : draft.ldapPort }
}

export function authRequestOf(draft: AuthDraft): UpdateAuthSettingsRequest {
  const googleSecret = draft.googleSecret.trim()
  const oidcSecret = draft.oidcSecret.trim()
  return {
    registration_mode: draft.mode,
    allowed_email_domains: parseDomains(draft.domains),

    google_oauth_enabled: draft.googleEnabled,
    google_client_id: draft.googleClientId.trim(),
    ...(draft.googleSecretAction === 'replace' && googleSecret !== ''
      ? { google_client_secret: googleSecret }
      : {}),
    ...(draft.googleSecretAction === 'clear' ? { clear_google_client_secret: true } : {}),

    oidc_enabled: draft.oidcEnabled,
    oidc_display_name: draft.oidcDisplayName.trim(),
    oidc_issuer_url: draft.oidcIssuerUrl.trim().replace(/\/+$/, ''),
    oidc_client_id: draft.oidcClientId.trim(),
    oidc_scopes: draft.oidcScopes.trim(),
    ...(draft.oidcSecretAction === 'replace' && oidcSecret !== ''
      ? { oidc_client_secret: oidcSecret }
      : {}),
    ...(draft.oidcSecretAction === 'clear' ? { clear_oidc_client_secret: true } : {}),

    ldap_enabled: draft.ldapEnabled,
    ldap_display_name: draft.ldapDisplayName.trim(),
    ldap_host: draft.ldapHost.trim(),
    ldap_port: portNumber(draft.ldapPort),
    ldap_encryption: draft.ldapEncryption,
    ldap_bind_dn: draft.ldapBindDn.trim(),
    ...(draft.ldapPasswordAction === 'replace' && draft.ldapPassword !== ''
      ? { ldap_bind_password: draft.ldapPassword }
      : {}),
    ...(draft.ldapPasswordAction === 'clear' ? { clear_ldap_bind_password: true } : {}),
    ldap_base_dn: draft.ldapBaseDn.trim(),
    ldap_user_filter: draft.ldapUserFilter.trim(),
    ldap_attr_id: draft.ldapAttrId.trim(),
    ldap_attr_username: draft.ldapAttrUsername.trim(),
    ldap_attr_email: draft.ldapAttrEmail.trim(),
    ldap_attr_first_name: draft.ldapAttrFirstName.trim(),
    ldap_attr_last_name: draft.ldapAttrLastName.trim(),
    ldap_tls_skip_verify: draft.ldapTlsSkipVerify,

    cas_enabled: draft.casEnabled,
    cas_display_name: draft.casDisplayName.trim(),
    cas_base_url: draft.casBaseUrl.trim().replace(/\/+$/, ''),
    cas_version: draft.casVersion,
    cas_attr_email: draft.casAttrEmail.trim(),
    cas_attr_first_name: draft.casAttrFirstName.trim(),
    cas_attr_last_name: draft.casAttrLastName.trim(),
    cas_email_domain_fallback: draft.casEmailDomainFallback.trim().replace(/^@/, '').toLowerCase(),
  }
}

/** Whether saving the draft would change anything. */
export function isAuthDraftDirty(draft: AuthDraft, settings: AuthSettings): boolean {
  return (
    JSON.stringify(authRequestOf(draft)) !== JSON.stringify(authRequestOf(authDraftOf(settings)))
  )
}

export type GoogleField = 'google_client_id' | 'google_client_secret'
export type EnterpriseAuthField =
  | GoogleField
  | 'oidc_issuer_url'
  | 'oidc_client_id'
  | 'oidc_scopes'
  | 'ldap_host'
  | 'ldap_port'
  | 'ldap_base_dn'
  | 'ldap_user_filter'
  | 'cas_base_url'

function isValidHttpUrl(raw: string): boolean {
  if (raw === '' || /\s/.test(raw) || !URL.canParse(raw)) {
    return false
  }
  const parsed = new URL(raw)
  return (
    (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
    parsed.host !== '' &&
    parsed.search === '' &&
    parsed.hash === ''
  )
}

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

/** Validates Google, Generic OIDC, LDAP / AD, and CAS settings before submit. */
export function validateEnterpriseAuth(
  draft: AuthDraft,
  settings: Pick<AuthSettings, 'has_google_client_secret'>,
): Readonly<Partial<Record<EnterpriseAuthField, TranslationKey>>> {
  const req = authRequestOf(draft)
  const problems: Partial<Record<EnterpriseAuthField, TranslationKey>> = {
    ...validateGoogle(draft, settings.has_google_client_secret),
  }

  // OIDC
  const issuer = req.oidc_issuer_url ?? ''
  if (issuer !== '' && !isValidHttpUrl(issuer)) {
    problems.oidc_issuer_url = 'admin.auth.errInvalidUrl'
  }
  if (draft.oidcEnabled) {
    if (issuer === '') {
      problems.oidc_issuer_url = 'admin.auth.oidcIssuerMissing'
    }
    if ((req.oidc_client_id ?? '') === '') {
      problems.oidc_client_id = 'admin.auth.oidcClientIdMissing'
    }
    const scopes = (req.oidc_scopes ?? '').split(/\s+/).filter((s) => s !== '')
    if (scopes.length > 0 && !scopes.includes('openid')) {
      problems.oidc_scopes = 'admin.auth.oidcScopesMissingOpenid'
    }
  } else {
    const scopes = (req.oidc_scopes ?? '').split(/\s+/).filter((s) => s !== '')
    if (scopes.length > 0 && !scopes.includes('openid')) {
      problems.oidc_scopes = 'admin.auth.oidcScopesMissingOpenid'
    }
  }

  // LDAP
  const ldapPort = req.ldap_port ?? 0
  if (ldapPort < 1 || ldapPort > MAX_PORT) {
    problems.ldap_port = 'admin.auth.ldapPortInvalid'
  }
  const filter = req.ldap_user_filter ?? ''
  if (filter !== '' && !filter.includes('{{username}}')) {
    problems.ldap_user_filter = 'admin.auth.ldapFilterMissingToken'
  }
  if (draft.ldapEnabled) {
    if ((req.ldap_host ?? '') === '') {
      problems.ldap_host = 'admin.auth.ldapHostMissing'
    }
    if ((req.ldap_base_dn ?? '') === '') {
      problems.ldap_base_dn = 'admin.auth.ldapBaseDnMissing'
    }
    if (!filter.includes('{{username}}')) {
      problems.ldap_user_filter = 'admin.auth.ldapFilterMissingToken'
    }
  }

  // CAS
  const casUrl = req.cas_base_url ?? ''
  if (casUrl !== '' && !isValidHttpUrl(casUrl)) {
    problems.cas_base_url = 'admin.auth.errInvalidUrl'
  }
  if (draft.casEnabled && casUrl === '') {
    problems.cas_base_url = 'admin.auth.casBaseUrlMissing'
  }

  return problems
}

export function canTestOidc(settings: AuthSettings): boolean {
  return settings.oidc_issuer_url !== ''
}

export function canTestLdap(settings: AuthSettings): boolean {
  return (
    settings.ldap_host !== '' &&
    settings.ldap_base_dn !== '' &&
    settings.ldap_user_filter.includes('{{username}}')
  )
}

/** Turned on and saved, yet unusable: the stored secret can no longer be read. */
export function isGoogleSecretUnreadable(settings: AuthSettings): boolean {
  return (
    settings.google_oauth_enabled && settings.has_google_client_secret && !settings.google_configured
  )
}

export function isOidcSecretUnreadable(settings: AuthSettings): boolean {
  return settings.oidc_enabled && settings.has_oidc_client_secret && !settings.oidc_configured
}

export function isLdapPasswordUnreadable(settings: AuthSettings): boolean {
  return settings.ldap_enabled && settings.has_ldap_bind_password && !settings.ldap_configured
}
