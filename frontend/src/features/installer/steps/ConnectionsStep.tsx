import type { FormEvent } from 'react'
import { Button, Checkbox, Input, RadioGroup, Select } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConnectionReport } from '../components/ConnectionReport.tsx'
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
  RedisDraft,
  S3Draft,
  StorageDraft,
} from '../draft.ts'
import type {
  InstallConnectionsReport,
  InstallStatus,
  InstallStorageDriver,
} from '../types.ts'

export interface ConnectionsStepProps {
  readonly envHints: InstallStatus['env_hints']
  readonly database: DatabaseDraft
  readonly redis: RedisDraft
  readonly storage: StorageDraft
  readonly fieldErrors: Readonly<Record<string, string>>
  readonly apiError: ConnectionsApiErrorInfo | null
  readonly report: InstallConnectionsReport | null
  readonly isTesting: boolean
  readonly onDatabaseChange: (changes: Partial<DatabaseDraft>) => void
  readonly onRedisChange: (changes: Partial<RedisDraft>) => void
  readonly onStorageChange: (changes: Partial<StorageDraft>) => void
  readonly onTestConnections: () => void
  readonly onGoToWelcome: () => void
  readonly onBack: () => void
  readonly onNext: () => void
}

export function ConnectionsStep({
  envHints,
  database,
  redis,
  storage,
  fieldErrors,
  apiError,
  report,
  isTesting,
  onDatabaseChange,
  onRedisChange,
  onStorageChange,
  onTestConnections,
  onGoToWelcome,
  onBack,
  onNext,
}: ConnectionsStepProps) {
  const { t } = useI18n()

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
        {/* PostgreSQL */}
        <section aria-labelledby="install-db-heading" className="space-y-4">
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
                    placeholder="127.0.0.1:6379"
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

          <RadioGroup
            legend={t('install.storage.driver')}
            name="storage.driver"
            value={storage.driver}
            options={storageOptions}
            onChange={(driver) => onStorageChange({ driver })}
          />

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
            </div>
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
