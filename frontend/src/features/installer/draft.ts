import { ApiError } from '../../api/client.ts'
import type { StatusTone } from '../../components/ui/index.ts'
import type { TranslationKey, TranslationParams } from '../../core/i18n/index.ts'
import { CURATED_THEME_PRESETS } from '../theme/data/themePresets.ts'
import type { CuratedThemePreset } from '../theme/data/themePresets.ts'
import {
  DEFAULT_CLUSTER_DRAIN_SECONDS,
  DEFAULT_K8S_NAMESPACE,
  isClusterProfile,
  isValidDns1123Label,
  isValidTrustedProxyToken,
  MAX_DRAIN_DELAY_SECONDS,
  MAX_TRUSTED_PROXIES,
  parseTrustedProxiesInput,
} from './deploymentProfile.ts'
import type {
  DeploymentProfile,
  InstallCheckStatus,
  InstallCompletePayload,
  InstallConnectionsRequest,
  InstallDatabaseSettings,
  InstallRedisSettings,
  InstallSslMode,
  InstallStatus,
  InstallStorageDriver,
  InstallStorageSettings,
  InstallThemePreset,
  SiteLocale,
} from './types.ts'

export type TranslateFn = (key: TranslationKey, params?: TranslationParams) => string

export type InstallerStepId = 'welcome' | 'connections' | 'institution' | 'admin' | 'review'

export const INSTALLER_STEPS: readonly InstallerStepId[] = [
  'welcome',
  'connections',
  'institution',
  'admin',
  'review',
] as const

export const STEP_LABEL_KEYS: Readonly<Record<InstallerStepId, TranslationKey>> = {
  welcome: 'install.step.welcome',
  connections: 'install.step.connections',
  institution: 'install.step.institution',
  admin: 'install.step.admin',
  review: 'install.step.review',
}

export const INSTALLER_ADMIN_USERNAME = 'admin'
export const DEFAULT_LOCAL_STORAGE_DIR = './data/uploads'
export const DEFAULT_S3_REGION = 'us-east-1'
export const MAX_LOGO_BYTES = 2 * 1024 * 1024
export const MAX_INSTITUTION_NAME_LENGTH = 80
export const MAX_FULL_NAME_LENGTH = 200
export const MAX_EMAIL_LENGTH = 254
export const MAX_IDENTIFIER_LENGTH = 63
export const MAX_HOST_LENGTH = 253
export const MAX_REDIS_ADDR_LENGTH = 260
export const MAX_SECRET_LENGTH = 1024
export const MAX_LOCAL_DIR_LENGTH = 1024
export const MAX_S3_ENDPOINT_LENGTH = 512
export const MAX_S3_REGION_LENGTH = 64
export const MAX_S3_BUCKET_LENGTH = 63
export const MAX_S3_ACCESS_KEY_LENGTH = 256
export const MAX_S3_PREFIX_LENGTH = 256
export const MIN_ADMIN_PASSWORD_LENGTH = 10
export const MAX_ADMIN_PASSWORD_LENGTH = 128

const ALLOWED_LOGO_MIME_TYPES: ReadonlySet<string> = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
])

const HOST_PATTERN = /^[A-Za-z0-9._:-]+$/
const BUCKET_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._-]*$/
const REGION_PATTERN = /^[A-Za-z0-9-]+$/
const PREFIX_SEGMENT_PATTERN = /^[A-Za-z0-9_-][A-Za-z0-9._-]*$/
const EMAIL_PATTERN = /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/
const INTEGER_PATTERN = /^\d+$/
const UNICODE_LETTER_PATTERN = /\p{L}/u
const UNICODE_DIGIT_OR_SYMBOL_PATTERN = /(?:\p{N}|\p{P}|\p{S})/u

export const SSL_MODE_OPTIONS: readonly { readonly value: InstallSslMode; readonly label: string }[] =
  [
    { value: 'disable', label: 'disable' },
    { value: 'allow', label: 'allow' },
    { value: 'prefer', label: 'prefer' },
    { value: 'require', label: 'require' },
    { value: 'verify-ca', label: 'verify-ca' },
    { value: 'verify-full', label: 'verify-full' },
  ]

const SSL_MODE_SET: ReadonlySet<string> = new Set(SSL_MODE_OPTIONS.map((option) => option.value))

export function isInstallSslMode(value: string): value is InstallSslMode {
  return SSL_MODE_SET.has(value)
}

/** Maps UI preset IDs from CURATED_THEME_PRESETS to the backend OpenAPI enum. */
const UI_TO_INSTALL_PRESET: Readonly<Record<string, InstallThemePreset>> = {
  'paper-and-ink': 'paper-ink',
  'oxford-navy': 'oxford-navy',
  'botanical-sage': 'botanical-sage',
  'terracotta-library': 'terracotta-library',
}

export interface InstallerThemePresetOption {
  readonly presetId: InstallThemePreset
  readonly preset: CuratedThemePreset
}

export const INSTALLER_THEME_PRESETS: readonly InstallerThemePresetOption[] =
  CURATED_THEME_PRESETS.flatMap((preset) => {
    const presetId = UI_TO_INSTALL_PRESET[preset.id]
    return presetId !== undefined ? [{ presetId, preset }] : []
  })

export function findInstallerThemePreset(
  presetId: InstallThemePreset,
): CuratedThemePreset | undefined {
  return INSTALLER_THEME_PRESETS.find((item) => item.presetId === presetId)?.preset
}

export interface DatabaseDraft {
  readonly useEnv: boolean
  readonly host: string
  readonly port: string
  readonly database: string
  readonly user: string
  readonly password: string
  readonly sslMode: InstallSslMode
}

export interface RedisDraft {
  readonly useEnv: boolean
  readonly addr: string
  readonly password: string
  readonly db: string
}

export interface S3Draft {
  readonly endpoint: string
  readonly region: string
  readonly bucket: string
  readonly accessKeyId: string
  readonly secretAccessKey: string
  readonly prefix: string
  readonly forcePathStyle: boolean
}

export interface StorageDraft {
  readonly driver: InstallStorageDriver
  readonly localDir: string
  readonly s3: S3Draft
}

export interface InstitutionDraft {
  readonly name: string
  readonly appUrl: string
  readonly presetId: InstallThemePreset
  readonly logo: File | null
}

export interface AdminDraft {
  readonly fullName: string
  readonly email: string
  readonly password: string
  readonly confirmPassword: string
}

export interface DeploymentDraft {
  readonly profile: DeploymentProfile
  readonly trustedProxies: string
  readonly drainDelaySeconds: string
  readonly kubernetesNamespace: string
}

export interface InstallerDraft {
  readonly locale: SiteLocale
  readonly token: string
  readonly deployment: DeploymentDraft
  readonly database: DatabaseDraft
  readonly redis: RedisDraft
  readonly storage: StorageDraft
  readonly institution: InstitutionDraft
  readonly admin: AdminDraft
}

function resolveDefaultAppUrl(): string {
  if (typeof window === 'undefined') {
    return ''
  }
  const origin = window.location.origin
  return origin.startsWith('http://') || origin.startsWith('https://') ? origin : ''
}

export function createInitialDraft(status: InstallStatus, preferredLocale: SiteLocale): InstallerDraft {
  const locale = status.supported_locales.includes(preferredLocale)
    ? preferredLocale
    : (status.supported_locales[0] ?? 'id')

  return {
    locale,
    token: '',
    deployment: {
      profile: 'standalone',
      trustedProxies: '',
      drainDelaySeconds: '0',
      kubernetesNamespace: DEFAULT_K8S_NAMESPACE,
    },
    database: {
      useEnv: status.env_hints.has_database_url,
      host: '127.0.0.1',
      port: '5432',
      database: 'elgo_lms',
      user: 'postgres',
      password: '',
      sslMode: 'prefer',
    },
    redis: {
      useEnv: status.env_hints.has_redis_url,
      addr: '127.0.0.1:6379',
      password: '',
      db: '0',
    },
    storage: {
      driver: 'local',
      localDir: DEFAULT_LOCAL_STORAGE_DIR,
      s3: {
        endpoint: '',
        region: DEFAULT_S3_REGION,
        bucket: '',
        accessKeyId: '',
        secretAccessKey: '',
        prefix: '',
        forcePathStyle: false,
      },
    },
    institution: {
      name: '',
      appUrl: resolveDefaultAppUrl(),
      presetId: 'paper-ink',
      logo: null,
    },
    admin: {
      fullName: '',
      email: '',
      password: '',
      confirmPassword: '',
    },
  }
}

/** Clears secret fields from in-memory React state once installation succeeds. */
export function redactDraftSecrets(draft: InstallerDraft): InstallerDraft {
  return {
    ...draft,
    token: '',
    database: { ...draft.database, password: '' },
    redis: { ...draft.redis, password: '' },
    storage: {
      ...draft.storage,
      s3: { ...draft.storage.s3, accessKeyId: '', secretAccessKey: '' },
    },
    admin: { ...draft.admin, password: '', confirmPassword: '' },
  }
}

function hasControlCharacter(value: string): boolean {
  for (let index = 0; index < value.length; index += 1) {
    const code = value.charCodeAt(index)
    if (code < 32 || code === 127) {
      return true
    }
  }
  return false
}

function countRunes(value: string): number {
  return [...value].length
}

function parseNonNegativeInteger(raw: string): number | null {
  const trimmed = raw.trim()
  if (!INTEGER_PATTERN.test(trimmed)) {
    return null
  }
  const parsed = Number(trimmed)
  return Number.isSafeInteger(parsed) ? parsed : null
}

function stripHostBrackets(host: string): string {
  const trimmed = host.trim()
  if (trimmed.startsWith('[') && trimmed.endsWith(']')) {
    return trimmed.slice(1, -1)
  }
  return trimmed
}

function isValidRedisAddr(raw: string): boolean {
  const addr = raw.trim()
  if (addr.length === 0 || addr.length > MAX_REDIS_ADDR_LENGTH) {
    return false
  }
  let host = ''
  let portText = ''
  if (addr.startsWith('[')) {
    const closeIdx = addr.indexOf(']:')
    if (closeIdx <= 1) {
      return false
    }
    host = addr.slice(1, closeIdx)
    portText = addr.slice(closeIdx + 2)
  } else {
    const colonIdx = addr.lastIndexOf(':')
    if (colonIdx <= 0 || addr.indexOf(':') !== colonIdx) {
      return false
    }
    host = addr.slice(0, colonIdx)
    portText = addr.slice(colonIdx + 1)
  }
  if (host.length === 0 || !HOST_PATTERN.test(host)) {
    return false
  }
  const port = parseNonNegativeInteger(portText)
  return port !== null && port >= 1 && port <= 65535
}

export function isValidHttpUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw)
    return (
      (parsed.protocol === 'http:' || parsed.protocol === 'https:') &&
      parsed.hostname.length > 0
    )
  } catch {
    return false
  }
}

export function isValidS3Endpoint(raw: string): boolean {
  if (raw.length > MAX_S3_ENDPOINT_LENGTH) {
    return false
  }
  try {
    const parsed = new URL(raw)
    return (
      (parsed.protocol === 'http:' || parsed.protocol === 'https:') &&
      parsed.hostname.length > 0 &&
      parsed.username === '' &&
      parsed.password === '' &&
      parsed.search === '' &&
      parsed.hash === ''
    )
  } catch {
    return false
  }
}

export function isValidS3Prefix(raw: string): boolean {
  const cleaned = raw.trim().replace(/^\/+|\/+$/g, '')
  if (cleaned.length === 0) {
    return true
  }
  if (cleaned.length > MAX_S3_PREFIX_LENGTH) {
    return false
  }
  return cleaned.split('/').every((segment) => PREFIX_SEGMENT_PATTERN.test(segment))
}

export function isStrongAdminPassword(password: string): boolean {
  const length = countRunes(password)
  if (length < MIN_ADMIN_PASSWORD_LENGTH || length > MAX_ADMIN_PASSWORD_LENGTH) {
    return false
  }
  return (
    UNICODE_LETTER_PATTERN.test(password) && UNICODE_DIGIT_OR_SYMBOL_PATTERN.test(password)
  )
}

export function validateConnectionsDraft(
  draft: Pick<InstallerDraft, 'deployment' | 'database' | 'redis' | 'storage'>,
  t: TranslateFn,
): Record<string, string> {
  const errors: Record<string, string> = {}
  const clusterMode = isClusterProfile(draft.deployment.profile)

  // Deployment networking & graceful drain validation
  const proxyTokens = parseTrustedProxiesInput(draft.deployment.trustedProxies)
  if (clusterMode && proxyTokens.length === 0) {
    errors['trusted_proxies'] = t('install.validation.trustedProxiesRequired')
  } else if (proxyTokens.length > MAX_TRUSTED_PROXIES) {
    errors['trusted_proxies'] = t('install.validation.trustedProxiesTooMany')
  } else {
    const firstBad = proxyTokens.find((token) => !isValidTrustedProxyToken(token))
    if (firstBad !== undefined) {
      errors['trusted_proxies'] = t('install.validation.trustedProxiesInvalid', { value: firstBad })
    }
  }

  const drainRaw = draft.deployment.drainDelaySeconds.trim()
  if (drainRaw.length > 0) {
    const drainSeconds = parseNonNegativeInteger(drainRaw)
    if (drainSeconds === null || drainSeconds < 0 || drainSeconds > MAX_DRAIN_DELAY_SECONDS) {
      errors['drain_delay_seconds'] = t('install.validation.drainDelay')
    }
  }

  if (draft.deployment.profile === 'kubernetes') {
    const ns = draft.deployment.kubernetesNamespace.trim()
    if (ns.length > 0 && !isValidDns1123Label(ns)) {
      errors['kubernetes_namespace'] = t('install.validation.k8sNamespace')
    }
  }

  if (clusterMode && draft.storage.driver !== 's3') {
    errors['storage.driver'] = t('install.check.s3RequiredForCluster')
  }

  if (!draft.database.useEnv) {
    const host = stripHostBrackets(draft.database.host)
    if (host.length === 0) {
      errors['database.host'] = t('install.validation.required')
    } else if (host.length > MAX_HOST_LENGTH || !HOST_PATTERN.test(host)) {
      errors['database.host'] = t('install.validation.host')
    }

    const port = parseNonNegativeInteger(draft.database.port)
    if (draft.database.port.trim().length === 0) {
      errors['database.port'] = t('install.validation.required')
    } else if (port === null || port < 1 || port > 65535) {
      errors['database.port'] = t('install.validation.port')
    }

    const dbName = draft.database.database.trim()
    if (dbName.length === 0) {
      errors['database.database'] = t('install.validation.required')
    } else if (dbName.length > MAX_IDENTIFIER_LENGTH || hasControlCharacter(dbName)) {
      errors['database.database'] = t('install.validation.identifier')
    }

    const dbUser = draft.database.user.trim()
    if (dbUser.length === 0) {
      errors['database.user'] = t('install.validation.required')
    } else if (dbUser.length > MAX_IDENTIFIER_LENGTH || hasControlCharacter(dbUser)) {
      errors['database.user'] = t('install.validation.identifier')
    }

    if (draft.database.password.length > MAX_SECRET_LENGTH || draft.database.password.includes('\0')) {
      errors['database.password'] = t('install.validation.tooLong', { max: MAX_SECRET_LENGTH })
    }
  }

  if (!draft.redis.useEnv) {
    const addr = draft.redis.addr.trim()
    if (addr.length === 0) {
      errors['redis.addr'] = t('install.validation.required')
    } else if (!isValidRedisAddr(addr)) {
      errors['redis.addr'] = t('install.validation.redisAddr')
    }

    const dbRaw = draft.redis.db.trim()
    const redisDb = parseNonNegativeInteger(dbRaw)
    if (dbRaw.length === 0) {
      errors['redis.db'] = t('install.validation.required')
    } else if (redisDb === null || redisDb < 0 || redisDb > 255) {
      errors['redis.db'] = t('install.validation.redisDb')
    }

    if (draft.redis.password.length > MAX_SECRET_LENGTH || draft.redis.password.includes('\0')) {
      errors['redis.password'] = t('install.validation.tooLong', { max: MAX_SECRET_LENGTH })
    }
  }

  if (draft.storage.driver === 's3') {
    const endpoint = draft.storage.s3.endpoint.trim()
    if (endpoint.length > 0 && !isValidS3Endpoint(endpoint)) {
      errors['storage.s3.endpoint'] = t('install.validation.url')
    }

    const region = draft.storage.s3.region.trim()
    if (region.length > 0 && (region.length > MAX_S3_REGION_LENGTH || !REGION_PATTERN.test(region))) {
      errors['storage.s3.region'] = t('install.validation.region')
    }

    const bucket = draft.storage.s3.bucket.trim()
    if (bucket.length === 0) {
      errors['storage.s3.bucket'] = t('install.validation.required')
    } else if (
      bucket.length > MAX_S3_BUCKET_LENGTH ||
      !BUCKET_PATTERN.test(bucket) ||
      bucket.includes('..')
    ) {
      errors['storage.s3.bucket'] = t('install.validation.bucket')
    }

    const accessKeyId = draft.storage.s3.accessKeyId.trim()
    if (accessKeyId.length === 0) {
      errors['storage.s3.access_key_id'] = t('install.validation.required')
    } else if (accessKeyId.length > MAX_S3_ACCESS_KEY_LENGTH || hasControlCharacter(accessKeyId)) {
      errors['storage.s3.access_key_id'] = t('install.validation.tooLong', {
        max: MAX_S3_ACCESS_KEY_LENGTH,
      })
    }

    const secretAccessKey = draft.storage.s3.secretAccessKey
    if (secretAccessKey.length === 0) {
      errors['storage.s3.secret_access_key'] = t('install.validation.required')
    } else if (secretAccessKey.length > MAX_SECRET_LENGTH || secretAccessKey.includes('\0')) {
      errors['storage.s3.secret_access_key'] = t('install.validation.tooLong', {
        max: MAX_SECRET_LENGTH,
      })
    }

    const prefix = draft.storage.s3.prefix.trim()
    if (prefix.length > 0 && !isValidS3Prefix(prefix)) {
      errors['storage.s3.prefix'] = t('install.validation.prefix')
    }
  } else {
    const localDir = draft.storage.localDir.trim()
    if (localDir.length === 0) {
      errors['storage.local_dir'] = t('install.validation.required')
    } else if (localDir.length > MAX_LOCAL_DIR_LENGTH || hasControlCharacter(localDir)) {
      errors['storage.local_dir'] = t('install.validation.tooLong', { max: MAX_LOCAL_DIR_LENGTH })
    }
  }

  return errors
}

export function validateLogoFile(file: File, t: TranslateFn): string | null {
  if (!ALLOWED_LOGO_MIME_TYPES.has(file.type)) {
    return t('install.validation.logoType')
  }
  if (file.size > MAX_LOGO_BYTES) {
    return t('install.validation.logoSize')
  }
  return null
}

export function validateInstitutionDraft(
  draft: InstitutionDraft,
  t: TranslateFn,
): Record<string, string> {
  const errors: Record<string, string> = {}

  const name = draft.name.trim()
  if (name.length === 0) {
    errors['institution.name'] = t('install.validation.required')
  } else if (countRunes(name) > MAX_INSTITUTION_NAME_LENGTH) {
    errors['institution.name'] = t('install.validation.tooLong', {
      max: MAX_INSTITUTION_NAME_LENGTH,
    })
  }

  const appUrl = draft.appUrl.trim()
  if (appUrl.length > 0 && !isValidHttpUrl(appUrl)) {
    errors['institution.app_url'] = t('install.validation.url')
  }

  if (draft.logo !== null) {
    const logoError = validateLogoFile(draft.logo, t)
    if (logoError !== null) {
      errors['logo'] = logoError
    }
  }

  return errors
}

export function validateAdminDraft(draft: AdminDraft, t: TranslateFn): Record<string, string> {
  const errors: Record<string, string> = {}

  const fullName = draft.fullName.trim()
  if (fullName.length === 0) {
    errors['admin.full_name'] = t('install.validation.required')
  } else if (countRunes(fullName) > MAX_FULL_NAME_LENGTH || hasControlCharacter(fullName)) {
    errors['admin.full_name'] = t('install.validation.tooLong', { max: MAX_FULL_NAME_LENGTH })
  }

  const email = draft.email.trim()
  if (email.length === 0) {
    errors['admin.email'] = t('install.validation.required')
  } else if (
    email.length > MAX_EMAIL_LENGTH ||
    hasControlCharacter(email) ||
    !EMAIL_PATTERN.test(email)
  ) {
    errors['admin.email'] = t('install.validation.email')
  }

  if (draft.password.length === 0) {
    errors['admin.password'] = t('install.validation.required')
  } else if (!isStrongAdminPassword(draft.password)) {
    errors['admin.password'] = t('install.validation.password')
  }

  if (draft.confirmPassword.length === 0) {
    errors['admin.confirm_password'] = t('install.validation.required')
  } else if (draft.confirmPassword !== draft.password) {
    errors['admin.confirm_password'] = t('install.validation.passwordMismatch')
  }

  return errors
}

export function buildDatabaseSettings(draft: DatabaseDraft): InstallDatabaseSettings {
  if (draft.useEnv) {
    return { use_env: true, port: 5432 }
  }
  const port = parseNonNegativeInteger(draft.port) ?? 5432
  return {
    use_env: false,
    host: stripHostBrackets(draft.host),
    port,
    database: draft.database.trim(),
    user: draft.user.trim(),
    ...(draft.password.length > 0 ? { password: draft.password } : {}),
    ssl_mode: draft.sslMode,
  }
}

export function buildRedisSettings(draft: RedisDraft): InstallRedisSettings {
  if (draft.useEnv) {
    return { use_env: true, db: 0 }
  }
  const db = parseNonNegativeInteger(draft.db) ?? 0
  return {
    use_env: false,
    addr: draft.addr.trim(),
    ...(draft.password.length > 0 ? { password: draft.password } : {}),
    db,
  }
}

export function buildStorageSettings(draft: StorageDraft): InstallStorageSettings {
  if (draft.driver === 's3') {
    const endpoint = draft.s3.endpoint.trim()
    const region = draft.s3.region.trim() || DEFAULT_S3_REGION
    const prefix = draft.s3.prefix.trim().replace(/^\/+|\/+$/g, '')
    return {
      driver: 's3',
      s3: {
        ...(endpoint.length > 0 ? { endpoint } : {}),
        region,
        bucket: draft.s3.bucket.trim(),
        access_key_id: draft.s3.accessKeyId.trim(),
        secret_access_key: draft.s3.secretAccessKey,
        ...(prefix.length > 0 ? { prefix } : {}),
        force_path_style: draft.s3.forcePathStyle,
      },
    }
  }
  const localDir = draft.localDir.trim() || DEFAULT_LOCAL_STORAGE_DIR
  return {
    driver: 'local',
    local_dir: localDir,
  }
}

export function buildConnectionsRequest(
  draft: Pick<InstallerDraft, 'deployment' | 'database' | 'redis' | 'storage'>,
): InstallConnectionsRequest {
  return {
    deployment_profile: draft.deployment.profile,
    database: buildDatabaseSettings(draft.database),
    redis: buildRedisSettings(draft.redis),
    storage: buildStorageSettings(draft.storage),
  }
}

export function buildCompletePayload(draft: InstallerDraft): InstallCompletePayload {
  const appUrl = draft.institution.appUrl.trim()
  const proxies = parseTrustedProxiesInput(draft.deployment.trustedProxies)
  const parsedDrain = parseNonNegativeInteger(draft.deployment.drainDelaySeconds)
  const drainDelaySeconds =
    parsedDrain ?? (isClusterProfile(draft.deployment.profile) ? DEFAULT_CLUSTER_DRAIN_SECONDS : 0)
  const k8sNamespace = draft.deployment.kubernetesNamespace.trim() || DEFAULT_K8S_NAMESPACE

  return {
    locale: draft.locale,
    deployment_profile: draft.deployment.profile,
    ...(proxies.length > 0 ? { trusted_proxies: proxies } : {}),
    drain_delay_seconds: drainDelaySeconds,
    ...(draft.deployment.profile === 'kubernetes' ? { kubernetes_namespace: k8sNamespace } : {}),
    database: buildDatabaseSettings(draft.database),
    redis: buildRedisSettings(draft.redis),
    storage: buildStorageSettings(draft.storage),
    institution: {
      name: draft.institution.name.trim(),
      preset_id: draft.institution.presetId,
      ...(appUrl.length > 0 ? { app_url: appUrl } : {}),
    },
    admin: {
      full_name: draft.admin.fullName.trim(),
      email: draft.admin.email.trim(),
      password: draft.admin.password,
    },
  }
}

export type ConnectionComponent = 'database' | 'redis' | 'storage'

const CHECK_ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  unreachable: 'install.check.unreachable',
  timeout: 'install.check.timeout',
  auth_failed: 'install.check.authFailed',
  database_missing: 'install.check.databaseMissing',
  bucket_missing: 'install.check.bucketMissing',
  unsupported_version: 'install.check.unsupportedVersion',
  already_installed: 'install.check.alreadyInstalled',
  not_writable: 'install.check.notWritable',
  env_missing: 'install.check.envMissing',
  invalid_settings: 'install.check.invalidSettings',
  s3_required_for_cluster: 'install.check.s3RequiredForCluster',
  unsupported_driver: 'install.check.unsupportedDriver',
  failed: 'install.check.failed',
}

const CHECK_OK_KEYS: Readonly<Record<ConnectionComponent, TranslationKey>> = {
  database: 'install.check.ok.database',
  redis: 'install.check.ok.redis',
  storage: 'install.check.ok.storage',
}

export function translateCheckCode(
  component: ConnectionComponent,
  code: string,
  t: TranslateFn,
  storageDriver?: InstallStorageDriver,
): string {
  if (code === 'ok') {
    if (component === 'storage' && storageDriver === 's3') {
      return t('install.check.ok.storageS3')
    }
    return t(CHECK_OK_KEYS[component])
  }
  const key = CHECK_ERROR_KEYS[code]
  return t(key ?? 'install.check.failed')
}

export function checkStatusLabel(status: InstallCheckStatus, t: TranslateFn): string {
  switch (status) {
    case 'ok':
      return t('install.status.ok')
    case 'warning':
      return t('install.status.warning')
    case 'error':
      return t('install.status.error')
  }
}

export function checkStatusTone(status: InstallCheckStatus): StatusTone {
  switch (status) {
    case 'ok':
      return 'success'
    case 'warning':
      return 'warning'
    case 'error':
      return 'danger'
  }
}

export function describeTokenVerifyError(error: unknown, t: TranslateFn): string {
  if (error instanceof ApiError) {
    if (error.status === 401 || error.code === 'invalid_setup_token') {
      return t('install.error.invalidToken')
    }
    if (error.status === 429 || error.code === 'rate_limited') {
      return t('install.error.rateLimited')
    }
    return t('install.error.unexpected')
  }
  if (error instanceof TypeError) {
    return t('install.error.network')
  }
  return t('install.error.unexpected')
}

export interface ConnectionsApiErrorInfo {
  readonly message: string
  readonly tokenRejected: boolean
}

export function describeConnectionsApiError(
  error: unknown,
  t: TranslateFn,
): ConnectionsApiErrorInfo {
  if (error instanceof ApiError) {
    if (error.status === 401 || error.code === 'invalid_setup_token') {
      return { message: t('install.error.tokenRejected'), tokenRejected: true }
    }
    if (error.status === 429 || error.code === 'rate_limited') {
      return { message: t('install.error.rateLimited'), tokenRejected: false }
    }
    if (error.status === 400 || error.status === 422) {
      return { message: t('install.error.validation'), tokenRejected: false }
    }
    return { message: t('install.error.unexpected'), tokenRejected: false }
  }
  if (error instanceof TypeError) {
    return { message: t('install.error.network'), tokenRejected: false }
  }
  return { message: t('install.error.unexpected'), tokenRejected: false }
}

export function stepForErrorField(field: string): InstallerStepId | null {
  if (field === 'locale') {
    return 'welcome'
  }
  if (
    field === 'deployment_profile' ||
    field === 'trusted_proxies' ||
    field === 'drain_delay_seconds' ||
    field === 'kubernetes_namespace' ||
    field === 'database' ||
    field === 'redis' ||
    field === 'storage' ||
    field.startsWith('database.') ||
    field.startsWith('redis.') ||
    field.startsWith('storage.')
  ) {
    return 'connections'
  }
  if (field === 'logo' || field.startsWith('institution.')) {
    return 'institution'
  }
  if (field.startsWith('admin.')) {
    return 'admin'
  }
  return null
}

const ERROR_FIELD_LABEL_KEYS: Readonly<Record<string, TranslationKey>> = {
  locale: 'install.review.language',
  deployment_profile: 'install.review.deploymentProfile',
  trusted_proxies: 'install.review.trustedProxies',
  drain_delay_seconds: 'install.review.drainDelay',
  kubernetes_namespace: 'install.review.k8sNamespace',
  database: 'install.db.title',
  'database.use_env': 'install.db.title',
  'database.host': 'install.db.host',
  'database.port': 'install.db.port',
  'database.database': 'install.db.database',
  'database.user': 'install.db.user',
  'database.password': 'install.db.password',
  'database.ssl_mode': 'install.db.sslMode',
  redis: 'install.redis.title',
  'redis.use_env': 'install.redis.title',
  'redis.addr': 'install.redis.addr',
  'redis.db': 'install.redis.db',
  'redis.password': 'install.redis.password',
  storage: 'install.storage.title',
  'storage.driver': 'install.storage.driver',
  'storage.local_dir': 'install.storage.localDir',
  'storage.s3': 'install.storage.s3',
  'storage.s3.endpoint': 'install.storage.s3Endpoint',
  'storage.s3.region': 'install.storage.s3Region',
  'storage.s3.bucket': 'install.storage.s3Bucket',
  'storage.s3.access_key_id': 'install.storage.s3AccessKeyId',
  'storage.s3.secret_access_key': 'install.storage.s3SecretAccessKey',
  'storage.s3.prefix': 'install.storage.s3Prefix',
  'storage.s3.force_path_style': 'install.storage.s3ForcePathStyle',
  'institution.name': 'install.institution.name',
  'institution.app_url': 'install.institution.appUrl',
  'institution.preset_id': 'install.institution.presetLegend',
  logo: 'install.institution.logo',
  'admin.full_name': 'install.admin.fullName',
  'admin.email': 'install.admin.email',
  'admin.password': 'install.admin.password',
}

export function labelForErrorField(field: string, t: TranslateFn): string {
  const key = ERROR_FIELD_LABEL_KEYS[field]
  return key !== undefined ? t(key) : field
}

export interface CompleteInstallError {
  readonly message: string
  readonly tokenRejected: boolean
  readonly alreadyInstalled: boolean
  readonly connectionFailed: boolean
  readonly details: Readonly<Record<string, string>>
  readonly affectedSteps: readonly InstallerStepId[]
}

export function describeCompleteError(error: unknown, t: TranslateFn): CompleteInstallError {
  const empty: CompleteInstallError = {
    message: t('install.error.unexpected'),
    tokenRejected: false,
    alreadyInstalled: false,
    connectionFailed: false,
    details: {},
    affectedSteps: [],
  }

  if (error instanceof ApiError) {
    if (error.status === 401 || error.code === 'invalid_setup_token') {
      return {
        ...empty,
        message: t('install.error.tokenRejected'),
        tokenRejected: true,
        affectedSteps: ['welcome'],
      }
    }
    if (error.status === 429 || error.code === 'rate_limited') {
      return { ...empty, message: t('install.error.rateLimited') }
    }
    if (error.status === 409 && error.code === 'already_installed') {
      return {
        ...empty,
        message: t('install.error.alreadyInstalled'),
        alreadyInstalled: true,
        affectedSteps: ['connections'],
      }
    }
    if (error.status === 409 && error.code === 'install_in_progress') {
      return { ...empty, message: t('install.error.inProgress') }
    }
    if (error.code === 'connection_failed') {
      return {
        ...empty,
        message: t('install.error.connectionFailed'),
        connectionFailed: true,
        details: error.details ?? {},
        affectedSteps: ['connections'],
      }
    }
    if (error.status === 400 || error.status === 422) {
      const details = error.details ?? {}
      const stepSet = new Set<InstallerStepId>()
      for (const field of Object.keys(details)) {
        const step = stepForErrorField(field)
        if (step !== null) {
          stepSet.add(step)
        }
      }
      const affectedSteps = INSTALLER_STEPS.filter((step) => stepSet.has(step))
      return {
        ...empty,
        message: t('install.error.validation'),
        details,
        affectedSteps,
      }
    }
    return empty
  }

  if (error instanceof TypeError) {
    return { ...empty, message: t('install.error.network') }
  }

  return empty
}

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KiB`
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`
}
