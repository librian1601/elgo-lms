import { Cloud, Info, Network, Server } from 'lucide-react'
import type { FormEvent } from 'react'
import {
  Button,
  Checkbox,
  cn,
  Disclosure,
  Input,
  RadioGroup,
  Select,
  Textarea,
} from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ConnectionReport } from '../components/ConnectionReport.tsx'
import { ProfileAssistant } from '../components/ProfileAssistant.tsx'
import { isClusterProfile } from '../deploymentProfile.ts'
import {
  mergeTrustedProxyPreset,
  recommendDeploymentProfile,
  TRUSTED_PROXY_LOCAL_PRESET,
  TRUSTED_PROXY_PRIVATE_PRESET,
} from '../recommendation.ts'
import type { HostingEnvironment, ProfileRecommendation, ServerTier } from '../recommendation.ts'
import {
  DEFAULT_S3_REGION,
  isInstallSslMode,
  MAX_S3_ACCESS_KEY_LENGTH,
  MAX_S3_BUCKET_LENGTH,
  MAX_S3_ENDPOINT_LENGTH,
  MAX_S3_PREFIX_LENGTH,
  MAX_S3_REGION_LENGTH,
  MAX_SECRET_LENGTH,
  SSL_MODE_OPTIONS,
} from '../draft.ts'
import type {
  ConnectionsApiErrorInfo,
  DatabaseDraft,
  DeploymentDraft,
  RedisDraft,
  S3Draft,
  StorageDraft,
} from '../draft.ts'
import type {
  DeploymentProfile,
  InstallConnectionsReport,
  InstallHostProfile,
  InstallStatus,
  InstallStorageDriver,
} from '../types.ts'

export interface ConnectionsStepProps {
  readonly envHints: InstallStatus['env_hints']
  readonly hostProfile: InstallHostProfile | null
  readonly isLoadingHostProfile: boolean
  readonly hostProfileError: boolean
  readonly hostingEnvironment: HostingEnvironment
  readonly serverTier: ServerTier
  readonly concurrentUsersInput: string
  readonly concurrentUsersValue: number
  readonly requireHighAvailability: boolean
  readonly isRecommendationApplied: boolean
  readonly deployment: DeploymentDraft
  readonly database: DatabaseDraft
  readonly redis: RedisDraft
  readonly storage: StorageDraft
  readonly fieldErrors: Readonly<Record<string, string>>
  readonly apiError: ConnectionsApiErrorInfo | null
  readonly report: InstallConnectionsReport | null
  readonly isTesting: boolean
  readonly onHostingEnvironmentChange: (next: HostingEnvironment) => void
  readonly onServerTierChange: (next: ServerTier) => void
  readonly onConcurrentUsersInputChange: (next: string) => void
  readonly onRequireHighAvailabilityChange: (checked: boolean) => void
  readonly onApplyRecommendation: (recommendation: ProfileRecommendation) => void
  readonly onRetryHostProfile: () => void
  readonly onDeploymentChange: (changes: Partial<DeploymentDraft>) => void
  readonly onDatabaseChange: (changes: Partial<DatabaseDraft>) => void
  readonly onRedisChange: (changes: Partial<RedisDraft>) => void
  readonly onStorageChange: (changes: Partial<StorageDraft>) => void
  readonly onTestConnections: () => void
  readonly onGoToWelcome: () => void
  readonly onBack: () => void
  readonly onNext: () => void
}

const PROFILE_TITLE_KEYS: Readonly<Record<DeploymentProfile, TranslationKey>> = {
  standalone: 'install.profile.standalone.title',
  load_balancer: 'install.profile.loadBalancer.title',
  kubernetes: 'install.profile.kubernetes.title',
}

const PROFILE_OPTIONS: readonly {
  readonly value: DeploymentProfile
  readonly titleKey: TranslationKey
  readonly descKey: TranslationKey
}[] = [
  {
    value: 'standalone',
    titleKey: PROFILE_TITLE_KEYS.standalone,
    descKey: 'install.profile.standalone.desc',
  },
  {
    value: 'load_balancer',
    titleKey: PROFILE_TITLE_KEYS.load_balancer,
    descKey: 'install.profile.loadBalancer.desc',
  },
  {
    value: 'kubernetes',
    titleKey: PROFILE_TITLE_KEYS.kubernetes,
    descKey: 'install.profile.kubernetes.desc',
  },
]

function ProfileIcon({ profile }: { readonly profile: DeploymentProfile }) {
  if (profile === 'kubernetes') {
    return <Cloud className="h-4 w-4 shrink-0" aria-hidden="true" />
  }
  if (profile === 'load_balancer') {
    return <Network className="h-4 w-4 shrink-0" aria-hidden="true" />
  }
  return <Server className="h-4 w-4 shrink-0" aria-hidden="true" />
}

function TrustedProxyQuickPresets({
  currentValue,
  onApply,
}: {
  readonly currentValue: string
  readonly onApply: (nextValue: string) => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex flex-wrap items-center gap-1.5 pt-1">
      <span className="text-xs text-text-muted">{t('install.cluster.quickPresetsLabel')}</span>
      <button
        type="button"
        onClick={() => onApply(mergeTrustedProxyPreset(currentValue, TRUSTED_PROXY_LOCAL_PRESET))}
        className="cursor-pointer rounded-sm border border-border bg-surface px-2 py-0.5 text-xs text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {t('install.cluster.presetLocalProxy')}
      </button>
      <button
        type="button"
        onClick={() => onApply(mergeTrustedProxyPreset(currentValue, TRUSTED_PROXY_PRIVATE_PRESET))}
        className="cursor-pointer rounded-sm border border-border bg-surface px-2 py-0.5 text-xs text-foreground transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {t('install.cluster.presetPrivateNetwork')}
      </button>
    </div>
  )
}

export function ConnectionsStep({
  envHints,
  hostProfile,
  isLoadingHostProfile,
  hostProfileError,
  hostingEnvironment,
  serverTier,
  concurrentUsersInput,
  concurrentUsersValue,
  requireHighAvailability,
  isRecommendationApplied,
  deployment,
  database,
  redis,
  storage,
  fieldErrors,
  apiError,
  report,
  isTesting,
  onHostingEnvironmentChange,
  onServerTierChange,
  onConcurrentUsersInputChange,
  onRequireHighAvailabilityChange,
  onApplyRecommendation,
  onRetryHostProfile,
  onDeploymentChange,
  onDatabaseChange,
  onRedisChange,
  onStorageChange,
  onTestConnections,
  onGoToWelcome,
  onBack,
  onNext,
}: ConnectionsStepProps) {
  const { t } = useI18n()
  const clusterMode = isClusterProfile(deployment.profile)
  const selectedProfileTitleKey = PROFILE_TITLE_KEYS[deployment.profile]
  const recommendation = recommendDeploymentProfile({
    hostProfile,
    concurrentExamUsers: concurrentUsersValue,
    requireHighAvailability,
    hostingEnvironment,
    serverTier,
  })

  const storageOptions: readonly RadioOption<InstallStorageDriver>[] = [
    {
      value: 'local',
      label: t('install.storage.local'),
      hint: t('install.storage.localHint'),
    },
    {
      value: 's3',
      label: t('install.storage.s3'),
      hint: t('install.storage.s3Hint'),
    },
  ]

  const updateS3 = (changes: Partial<S3Draft>): void => {
    onStorageChange({ s3: { ...storage.s3, ...changes } })
  }

  const canProceed = report?.ready === true && !isTesting

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault()
    if (canProceed) {
      onNext()
    } else {
      onTestConnections()
    }
  }

  return (
    <form onSubmit={handleSubmit} noValidate>
      <div className="space-y-7 px-6 py-6 sm:px-8 sm:py-7">
        {/* Deployment Profile */}
        <fieldset className="space-y-3.5">
          <div className="space-y-0.5">
            <legend className="font-display text-lg font-medium tracking-tight text-foreground">
              {t('install.profile.title')}
            </legend>
            <p className="text-xs text-text-muted">{t('install.profile.description')}</p>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            {PROFILE_OPTIONS.map((option) => {
              const selected = deployment.profile === option.value
              const isRecommended = recommendation.recommendedProfile === option.value
              return (
                <label
                  key={option.value}
                  className={cn(
                    'flex cursor-pointer flex-col gap-2 rounded-md border p-4 transition-colors',
                    selected
                      ? 'border-primary bg-surface shadow-sm ring-1 ring-primary'
                      : 'border-border bg-surface hover:bg-surface-muted/40',
                  )}
                >
                  <input
                    type="radio"
                    name="deployment_profile"
                    value={option.value}
                    checked={selected}
                    onChange={() => onDeploymentChange({ profile: option.value })}
                    className="sr-only"
                  />
                  <span
                    className={cn(
                      'flex items-center gap-2 text-sm font-semibold',
                      selected ? 'text-primary' : 'text-foreground',
                    )}
                  >
                    <ProfileIcon profile={option.value} />
                    <span>{t(option.titleKey)}</span>
                  </span>
                  {isRecommended && (
                    <span className="inline-flex items-center gap-1.5 text-[11px] font-medium text-primary">
                      <span className="h-1.5 w-1.5 rounded-full bg-primary" aria-hidden="true" />
                      <span>{t('install.assistant.recommendedTag')}</span>
                    </span>
                  )}
                  <span className="text-xs leading-relaxed text-text-muted">
                    {t(option.descKey)}
                  </span>
                </label>
              )
            })}
          </div>
          {fieldErrors['deployment_profile'] !== undefined && (
            <p role="alert" className="text-xs text-danger">
              {fieldErrors['deployment_profile']}
            </p>
          )}

          <Disclosure compact title={t('install.guide.profileTrigger')}>
            <ProfileAssistant
              hostProfile={hostProfile}
              isLoadingHostProfile={isLoadingHostProfile}
              hostProfileError={hostProfileError}
              hostingEnvironment={hostingEnvironment}
              serverTier={serverTier}
              concurrentUsersInput={concurrentUsersInput}
              concurrentUsersValue={concurrentUsersValue}
              requireHighAvailability={requireHighAvailability}
              recommendation={recommendation}
              isRecommendationApplied={isRecommendationApplied}
              onHostingEnvironmentChange={onHostingEnvironmentChange}
              onServerTierChange={onServerTierChange}
              onConcurrentUsersInputChange={onConcurrentUsersInputChange}
              onRequireHighAvailabilityChange={onRequireHighAvailabilityChange}
              onApplyRecommendation={onApplyRecommendation}
              onRetryHostProfile={onRetryHostProfile}
            />
          </Disclosure>
        </fieldset>

        {/* PostgreSQL */}
        <section
          aria-labelledby="install-db-heading"
          className="space-y-4 border-t border-border pt-6"
        >
          <div className="space-y-0.5">
            <h2
              id="install-db-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('install.db.title')}
            </h2>
            <p className="text-xs text-text-muted">{t('install.db.description')}</p>
          </div>

          {envHints.has_database_url && (
            <Checkbox
              label={t('install.db.useEnv')}
              hint={t('install.db.useEnvHint')}
              checked={database.useEnv}
              onChange={(event) => onDatabaseChange({ useEnv: event.target.checked })}
            />
          )}

          {!database.useEnv && (
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('install.db.host')}
                name="database.host"
                mono
                value={database.host}
                onChange={(event) => onDatabaseChange({ host: event.target.value })}
                error={fieldErrors['database.host']}
                autoComplete="off"
                spellCheck={false}
                required
              />
              <Input
                label={t('install.db.port')}
                name="database.port"
                mono
                inputMode="numeric"
                value={database.port}
                onChange={(event) => onDatabaseChange({ port: event.target.value })}
                error={fieldErrors['database.port']}
                autoComplete="off"
                required
              />
              <Input
                label={t('install.db.database')}
                name="database.database"
                mono
                value={database.database}
                onChange={(event) => onDatabaseChange({ database: event.target.value })}
                error={fieldErrors['database.database']}
                autoComplete="off"
                spellCheck={false}
                required
              />
              <Input
                label={t('install.db.user')}
                name="database.user"
                mono
                value={database.user}
                onChange={(event) => onDatabaseChange({ user: event.target.value })}
                error={fieldErrors['database.user']}
                autoComplete="off"
                spellCheck={false}
                required
              />
              <Input
                label={t('install.db.password')}
                name="database.password"
                type="password"
                value={database.password}
                onChange={(event) => onDatabaseChange({ password: event.target.value })}
                hint={t('install.db.passwordHint')}
                error={fieldErrors['database.password']}
                autoComplete="new-password"
              />
              <Select
                label={t('install.db.sslMode')}
                name="database.ssl_mode"
                value={database.sslMode}
                options={SSL_MODE_OPTIONS}
                hint={t('install.db.sslHint')}
                error={fieldErrors['database.ssl_mode']}
                onChange={(event) => {
                  const next = event.target.value
                  if (isInstallSslMode(next)) {
                    onDatabaseChange({ sslMode: next })
                  }
                }}
              />
            </div>
          )}
        </section>

        {/* Redis */}
        <section
          aria-labelledby="install-redis-heading"
          className="space-y-4 border-t border-border pt-6"
        >
          <div className="space-y-0.5">
            <h2
              id="install-redis-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('install.redis.title')}
            </h2>
            <p className="text-xs text-text-muted">{t('install.redis.description')}</p>
          </div>

          {envHints.has_redis_url && (
            <Checkbox
              label={t('install.redis.useEnv')}
              hint={t('install.redis.useEnvHint')}
              checked={redis.useEnv}
              onChange={(event) => onRedisChange({ useEnv: event.target.checked })}
            />
          )}

          {!redis.useEnv && (
            <div className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-3">
                <div className="sm:col-span-2">
                  <Input
                    label={t('install.redis.addr')}
                    name="redis.addr"
                    mono
                    value={redis.addr}
                    onChange={(event) => onRedisChange({ addr: event.target.value })}
                    placeholder={t('install.redis.addrPlaceholder')}
                    error={fieldErrors['redis.addr']}
                    autoComplete="off"
                    spellCheck={false}
                    required
                  />
                </div>
                <Input
                  label={t('install.redis.db')}
                  name="redis.db"
                  mono
                  inputMode="numeric"
                  value={redis.db}
                  onChange={(event) => onRedisChange({ db: event.target.value })}
                  error={fieldErrors['redis.db']}
                  autoComplete="off"
                  required
                />
              </div>
              <div className="sm:w-1/2">
                <Input
                  label={t('install.redis.password')}
                  name="redis.password"
                  type="password"
                  value={redis.password}
                  onChange={(event) => onRedisChange({ password: event.target.value })}
                  hint={t('install.redis.passwordHint')}
                  error={fieldErrors['redis.password']}
                  autoComplete="new-password"
                />
              </div>
            </div>
          )}
        </section>

        {/* Storage */}
        <section
          aria-labelledby="install-storage-heading"
          className="space-y-4 border-t border-border pt-6"
        >
          <div className="space-y-0.5">
            <h2
              id="install-storage-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('install.storage.title')}
            </h2>
            <p className="text-xs text-text-muted">{t('install.storage.description')}</p>
          </div>

          {clusterMode ? (
            <div className="flex items-start gap-2.5 border-s-2 border-accent bg-accent-soft px-3.5 py-2.5 text-xs leading-relaxed text-accent-foreground">
              <Info className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <p>
                {t('install.storage.clusterS3Required', {
                  profile: t(selectedProfileTitleKey),
                })}
              </p>
            </div>
          ) : (
            <RadioGroup
              legend={t('install.storage.driver')}
              name="storage.driver"
              value={storage.driver}
              options={storageOptions}
              onChange={(driver) => onStorageChange({ driver })}
            />
          )}

          {fieldErrors['storage.driver'] !== undefined && (
            <p role="alert" className="text-xs text-danger">
              {fieldErrors['storage.driver']}
            </p>
          )}

          {storage.driver === 'local' ? (
            <Input
              label={t('install.storage.localDir')}
              name="storage.local_dir"
              mono
              value={storage.localDir}
              onChange={(event) => onStorageChange({ localDir: event.target.value })}
              hint={t('install.storage.localDirHint')}
              error={fieldErrors['storage.local_dir']}
              autoComplete="off"
              spellCheck={false}
              required
            />
          ) : (
            <div className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  label={t('install.storage.s3Endpoint')}
                  name="storage.s3.endpoint"
                  type="url"
                  mono
                  value={storage.s3.endpoint}
                  onChange={(event) => updateS3({ endpoint: event.target.value })}
                  placeholder={t('install.storage.s3EndpointPlaceholder')}
                  hint={t('install.storage.s3EndpointHint')}
                  maxLength={MAX_S3_ENDPOINT_LENGTH}
                  error={fieldErrors['storage.s3.endpoint']}
                  autoComplete="off"
                  spellCheck={false}
                />
                <Input
                  label={t('install.storage.s3Region')}
                  name="storage.s3.region"
                  mono
                  value={storage.s3.region}
                  onChange={(event) => updateS3({ region: event.target.value })}
                  placeholder={DEFAULT_S3_REGION}
                  hint={t('install.storage.s3RegionHint')}
                  maxLength={MAX_S3_REGION_LENGTH}
                  error={fieldErrors['storage.s3.region']}
                  autoComplete="off"
                  spellCheck={false}
                />
                <Input
                  label={t('install.storage.s3Bucket')}
                  name="storage.s3.bucket"
                  mono
                  value={storage.s3.bucket}
                  onChange={(event) => updateS3({ bucket: event.target.value })}
                  placeholder={t('install.storage.s3BucketPlaceholder')}
                  maxLength={MAX_S3_BUCKET_LENGTH}
                  error={fieldErrors['storage.s3.bucket']}
                  autoComplete="off"
                  spellCheck={false}
                  required
                />
                <Input
                  label={t('install.storage.s3Prefix')}
                  name="storage.s3.prefix"
                  mono
                  value={storage.s3.prefix}
                  onChange={(event) => updateS3({ prefix: event.target.value })}
                  hint={t('install.storage.s3PrefixHint')}
                  maxLength={MAX_S3_PREFIX_LENGTH}
                  error={fieldErrors['storage.s3.prefix']}
                  autoComplete="off"
                  spellCheck={false}
                />
                <Input
                  label={t('install.storage.s3AccessKeyId')}
                  name="storage.s3.access_key_id"
                  type="password"
                  mono
                  value={storage.s3.accessKeyId}
                  onChange={(event) => updateS3({ accessKeyId: event.target.value })}
                  maxLength={MAX_S3_ACCESS_KEY_LENGTH}
                  error={fieldErrors['storage.s3.access_key_id']}
                  autoComplete="off"
                  spellCheck={false}
                  required
                />
                <Input
                  label={t('install.storage.s3SecretAccessKey')}
                  name="storage.s3.secret_access_key"
                  type="password"
                  mono
                  value={storage.s3.secretAccessKey}
                  onChange={(event) => updateS3({ secretAccessKey: event.target.value })}
                  maxLength={MAX_SECRET_LENGTH}
                  error={fieldErrors['storage.s3.secret_access_key']}
                  autoComplete="new-password"
                  required
                />
              </div>

              <p className="text-xs text-text-muted">{t('install.storage.s3CredentialsHint')}</p>

              <Checkbox
                label={t('install.storage.s3ForcePathStyle')}
                hint={t('install.storage.s3ForcePathStyleHint')}
                checked={storage.s3.forcePathStyle}
                onChange={(event) => updateS3({ forcePathStyle: event.target.checked })}
              />

              <Disclosure compact title={t('install.guide.s3Trigger')}>
                <p>{t('install.guide.s3Intro')}</p>
                <ul className="list-disc space-y-1 ps-4">
                  <li>{t('install.guide.s3Aws')}</li>
                  <li>{t('install.guide.s3R2')}</li>
                  <li>{t('install.guide.s3Minio')}</li>
                </ul>
              </Disclosure>
            </div>
          )}
        </section>

        {/* Cluster networking & reverse proxy settings */}
        <section
          aria-labelledby="install-cluster-heading"
          className="space-y-4 border-t border-border pt-6"
        >
          {clusterMode ? (
            <>
              <div className="space-y-0.5">
                <h2
                  id="install-cluster-heading"
                  className="font-display text-lg font-medium tracking-tight text-foreground"
                >
                  {t('install.cluster.title')}
                </h2>
                <p className="text-xs text-text-muted">{t('install.cluster.description')}</p>
              </div>

              <div className="space-y-1.5">
                <Textarea
                  label={t('install.cluster.trustedProxiesLabel')}
                  name="trusted_proxies"
                  rows={2}
                  value={deployment.trustedProxies}
                  onChange={(event) =>
                    onDeploymentChange({ trustedProxies: event.target.value })
                  }
                  placeholder={t('install.cluster.trustedProxiesPlaceholder')}
                  hint={t('install.cluster.trustedProxiesHint')}
                  error={fieldErrors['trusted_proxies']}
                  required
                />
                <TrustedProxyQuickPresets
                  currentValue={deployment.trustedProxies}
                  onApply={(trustedProxies) => onDeploymentChange({ trustedProxies })}
                />
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  label={t('install.cluster.drainDelayLabel')}
                  name="drain_delay_seconds"
                  mono
                  inputMode="numeric"
                  value={deployment.drainDelaySeconds}
                  onChange={(event) =>
                    onDeploymentChange({ drainDelaySeconds: event.target.value })
                  }
                  hint={t('install.cluster.drainDelayHint')}
                  error={fieldErrors['drain_delay_seconds']}
                />

                {deployment.profile === 'kubernetes' && (
                  <Input
                    label={t('install.cluster.k8sNamespaceLabel')}
                    name="kubernetes_namespace"
                    mono
                    value={deployment.kubernetesNamespace}
                    onChange={(event) =>
                      onDeploymentChange({ kubernetesNamespace: event.target.value })
                    }
                    placeholder={t('install.cluster.k8sNamespacePlaceholder')}
                    hint={t('install.cluster.k8sNamespaceHint')}
                    error={fieldErrors['kubernetes_namespace']}
                    autoComplete="off"
                    spellCheck={false}
                  />
                )}
              </div>

              <Disclosure compact title={t('install.guide.clusterTrigger')}>
                <p>{t('install.guide.clusterTrustedProxies')}</p>
                <p>{t('install.guide.clusterDrainDelay')}</p>
              </Disclosure>
            </>
          ) : (
            <Disclosure
              title={t('install.cluster.optionalTitle')}
              defaultOpen={
                deployment.trustedProxies.trim().length > 0 ||
                fieldErrors['trusted_proxies'] !== undefined ||
                fieldErrors['drain_delay_seconds'] !== undefined
              }
            >
              <div className="space-y-4">
                <div className="space-y-1.5">
                  <Textarea
                    label={t('install.cluster.trustedProxiesLabel')}
                    name="trusted_proxies"
                    rows={2}
                    value={deployment.trustedProxies}
                    onChange={(event) =>
                      onDeploymentChange({ trustedProxies: event.target.value })
                    }
                    placeholder={t('install.cluster.trustedProxiesPlaceholder')}
                    hint={t('install.cluster.trustedProxiesHint')}
                    error={fieldErrors['trusted_proxies']}
                  />
                  <TrustedProxyQuickPresets
                    currentValue={deployment.trustedProxies}
                    onApply={(trustedProxies) => onDeploymentChange({ trustedProxies })}
                  />
                </div>
                <div className="sm:w-1/2">
                  <Input
                    label={t('install.cluster.drainDelayLabel')}
                    name="drain_delay_seconds"
                    mono
                    inputMode="numeric"
                    value={deployment.drainDelaySeconds}
                    onChange={(event) =>
                      onDeploymentChange({ drainDelaySeconds: event.target.value })
                    }
                    hint={t('install.cluster.drainDelayHint')}
                    error={fieldErrors['drain_delay_seconds']}
                  />
                </div>
                <Disclosure compact title={t('install.guide.clusterTrigger')}>
                  <p>{t('install.guide.clusterTrustedProxies')}</p>
                  <p>{t('install.guide.clusterDrainDelay')}</p>
                </Disclosure>
              </div>
            </Disclosure>
          )}
        </section>

        {/* Connection probe trigger & results */}
        <section
          aria-label={t('install.connections.resultsTitle')}
          className="space-y-4 border-t border-border pt-6"
        >
          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              variant="secondary"
              loading={isTesting}
              onClick={onTestConnections}
            >
              {isTesting ? t('install.connections.testing') : t('install.connections.test')}
            </Button>

            <p className="text-xs text-text-muted">
              {report === null
                ? t('install.connections.needTest')
                : report.ready
                  ? t('install.connections.allOk')
                  : t('install.connections.someFailed')}
            </p>
          </div>

          {apiError !== null && (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
            >
              <p>{apiError.message}</p>
              {apiError.tokenRejected && (
                <Button type="button" variant="secondary" size="sm" onClick={onGoToWelcome}>
                  {t('install.step.welcome')}
                </Button>
              )}
            </div>
          )}

          {report !== null && <ConnectionReport report={report} storageDriver={storage.driver} />}
        </section>
      </div>

      <div className="flex items-center justify-between gap-3 border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="ghost" onClick={onBack} disabled={isTesting}>
          {t('install.back')}
        </Button>
        <Button type="button" variant="primary" disabled={!canProceed} onClick={onNext}>
          {t('install.next')}
        </Button>
      </div>
    </form>
  )
}
