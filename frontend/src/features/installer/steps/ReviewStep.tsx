import { AlertCircle, Lock } from 'lucide-react'
import { Button } from '../../../components/ui/index.ts'
import { getLocaleDescriptor, useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import {
  DEFAULT_K8S_NAMESPACE,
  isClusterProfile,
  parseTrustedProxiesInput,
} from '../deploymentProfile.ts'
import {
  DEFAULT_LOCAL_STORAGE_DIR,
  DEFAULT_S3_REGION,
  findInstallerThemePreset,
  formatFileSize,
  INSTALLER_ADMIN_USERNAME,
  labelForErrorField,
  STEP_LABEL_KEYS,
} from '../draft.ts'
import type { CompleteInstallError, InstallerDraft, InstallerStepId } from '../draft.ts'
import type { DeploymentProfile } from '../types.ts'

const PROFILE_TITLE_KEYS: Readonly<Record<DeploymentProfile, TranslationKey>> = {
  standalone: 'install.profile.standalone.title',
  load_balancer: 'install.profile.loadBalancer.title',
  kubernetes: 'install.profile.kubernetes.title',
}

export interface ReviewStepProps {
  readonly draft: InstallerDraft
  readonly isInstalling: boolean
  readonly error: CompleteInstallError | null
  readonly onEditStep: (step: InstallerStepId) => void
  readonly onBack: () => void
  readonly onInstall: () => void
}

interface SummaryRow {
  readonly label: string
  readonly value: string
  readonly mono?: boolean
}

export function ReviewStep({
  draft,
  isInstalling,
  error,
  onEditStep,
  onBack,
  onInstall,
}: ReviewStepProps) {
  const { t } = useI18n()
  const { mode } = useTheme()

  const localeDescriptor = getLocaleDescriptor(draft.locale)
  const selectedPreset = findInstallerThemePreset(draft.institution.presetId)
  const presetColors =
    selectedPreset !== undefined
      ? mode === 'dark'
        ? selectedPreset.dark
        : selectedPreset.light
      : null

  const databaseSummary = draft.database.useEnv
    ? t('install.review.fromEnv')
    : `${draft.database.user.trim()}@${draft.database.host.trim()}:${draft.database.port.trim()}/${draft.database.database.trim()} · ssl: ${draft.database.sslMode} · ${
        draft.database.password.length > 0
          ? t('install.review.passwordSet')
          : t('install.review.noPassword')
      }`

  const redisSummary = draft.redis.useEnv
    ? t('install.review.fromEnv')
    : `${draft.redis.addr.trim()} · ${t('install.review.redisDb', {
        db: draft.redis.db.trim() || '0',
      })} · ${
        draft.redis.password.length > 0
          ? t('install.review.passwordSet')
          : t('install.review.noPassword')
      }`

  const storageRows: readonly SummaryRow[] =
    draft.storage.driver === 's3'
      ? [
          {
            label: t('install.review.storage'),
            value: t('install.storage.s3'),
          },
          {
            label: t('install.review.s3Endpoint'),
            value: draft.storage.s3.endpoint.trim() || t('install.review.s3EndpointAws'),
            mono: draft.storage.s3.endpoint.trim().length > 0,
          },
          {
            label: t('install.review.s3Region'),
            value: draft.storage.s3.region.trim() || DEFAULT_S3_REGION,
            mono: true,
          },
          {
            label: t('install.review.s3Bucket'),
            value: draft.storage.s3.bucket.trim(),
            mono: true,
          },
          ...(draft.storage.s3.prefix.trim().length > 0
            ? [
                {
                  label: t('install.review.s3Prefix'),
                  value: draft.storage.s3.prefix.trim().replace(/^\/+|\/+$/g, ''),
                  mono: true,
                },
              ]
            : []),
        ]
      : [
          {
            label: t('install.review.storage'),
            value: t('install.review.localDisk', {
              dir: draft.storage.localDir.trim() || DEFAULT_LOCAL_STORAGE_DIR,
            }),
          },
        ]

  const logoSummary =
    draft.institution.logo !== null
      ? `${draft.institution.logo.name} (${formatFileSize(draft.institution.logo.size)})`
      : t('install.review.noLogo')

  const parsedProxies = parseTrustedProxiesInput(draft.deployment.trustedProxies)
  const clusterRows: readonly SummaryRow[] = [
    {
      label: t('install.review.deploymentProfile'),
      value: t(PROFILE_TITLE_KEYS[draft.deployment.profile]),
    },
    ...(parsedProxies.length > 0
      ? [
          {
            label: t('install.review.trustedProxies'),
            value: parsedProxies.join(', '),
            mono: true,
          },
        ]
      : []),
    ...(isClusterProfile(draft.deployment.profile) ||
    draft.deployment.drainDelaySeconds.trim() !== '0'
      ? [
          {
            label: t('install.review.drainDelay'),
            value: t('install.review.drainDelayValue', {
              seconds: draft.deployment.drainDelaySeconds.trim() || '0',
            }),
            mono: true,
          },
        ]
      : []),
    ...(draft.deployment.profile === 'kubernetes'
      ? [
          {
            label: t('install.review.k8sNamespace'),
            value: draft.deployment.kubernetesNamespace.trim() || DEFAULT_K8S_NAMESPACE,
            mono: true,
          },
        ]
      : []),
  ]

  const connectionRows: readonly SummaryRow[] = [
    ...clusterRows,
    { label: t('install.review.database'), value: databaseSummary, mono: !draft.database.useEnv },
    { label: t('install.review.redis'), value: redisSummary, mono: !draft.redis.useEnv },
    ...storageRows,
  ]

  const secretsNoteKey: TranslationKey =
    draft.deployment.profile === 'kubernetes'
      ? 'install.review.secretsNoteKubernetes'
      : draft.deployment.profile === 'load_balancer'
        ? 'install.review.secretsNoteLoadBalancer'
        : 'install.review.secretsNote'

  const adminRows: readonly SummaryRow[] = [
    { label: t('install.review.adminName'), value: draft.admin.fullName.trim() },
    { label: t('install.review.adminEmail'), value: draft.admin.email.trim() },
    { label: t('install.review.username'), value: INSTALLER_ADMIN_USERNAME, mono: true },
  ]

  const errorEntries = error !== null ? Object.entries(error.details) : []

  return (
    <div>
      <div className="space-y-6 px-6 py-6 sm:px-8 sm:py-7">
        {error !== null && (
          <div
            role="alert"
            className="space-y-3 rounded-sm border border-danger bg-danger-soft px-4 py-3.5 text-sm text-danger-foreground"
          >
            <div className="flex items-start gap-2.5">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <p className="font-medium">{error.message}</p>
            </div>

            {errorEntries.length > 0 && (
              <ul className="list-disc space-y-1 ps-6 text-xs">
                {errorEntries.map(([field, detail]) => (
                  <li key={field}>
                    <span className="font-medium">{labelForErrorField(field, t)}:</span> {detail}
                  </li>
                ))}
              </ul>
            )}

            {error.affectedSteps.length > 0 && (
              <div className="flex flex-wrap gap-2 pt-1">
                {error.affectedSteps.map((step) => (
                  <Button
                    key={step}
                    type="button"
                    variant="secondary"
                    size="sm"
                    disabled={isInstalling}
                    onClick={() => onEditStep(step)}
                  >
                    {t(STEP_LABEL_KEYS[step])}
                  </Button>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="divide-y divide-border">
          {/* Language */}
          <section className="space-y-3 pb-5">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-display text-base font-medium text-foreground">
                {t('install.step.welcome')}
              </h2>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={isInstalling}
                aria-label={t('install.review.editAria', { section: t('install.step.welcome') })}
                onClick={() => onEditStep('welcome')}
              >
                {t('install.review.edit')}
              </Button>
            </div>
            <dl className="text-sm">
              <div className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4">
                <dt className="text-text-muted">{t('install.review.language')}</dt>
                <dd className="font-medium text-foreground sm:col-span-2">
                  {localeDescriptor.nativeName}
                </dd>
              </div>
            </dl>
          </section>

          {/* Database, Redis & Storage */}
          <section className="space-y-3 py-5">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-display text-base font-medium text-foreground">
                {t('install.step.connections')}
              </h2>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={isInstalling}
                aria-label={t('install.review.editAria', {
                  section: t('install.step.connections'),
                })}
                onClick={() => onEditStep('connections')}
              >
                {t('install.review.edit')}
              </Button>
            </div>
            <dl className="space-y-1.5 text-sm">
              {connectionRows.map((row) => (
                <div
                  key={row.label}
                  className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4"
                >
                  <dt className="text-text-muted">{row.label}</dt>
                  <dd
                    className={
                      row.mono
                        ? 'break-all font-mono text-xs text-foreground sm:col-span-2 sm:pt-0.5'
                        : 'break-all font-medium text-foreground sm:col-span-2'
                    }
                  >
                    {row.value}
                  </dd>
                </div>
              ))}
            </dl>
          </section>

          {/* Institution & Theme */}
          <section className="space-y-3 py-5">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-display text-base font-medium text-foreground">
                {t('install.step.institution')}
              </h2>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={isInstalling}
                aria-label={t('install.review.editAria', {
                  section: t('install.step.institution'),
                })}
                onClick={() => onEditStep('institution')}
              >
                {t('install.review.edit')}
              </Button>
            </div>
            <dl className="space-y-1.5 text-sm">
              <div className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4">
                <dt className="text-text-muted">{t('install.review.institutionName')}</dt>
                <dd className="font-medium text-foreground sm:col-span-2">
                  {draft.institution.name.trim()}
                </dd>
              </div>
              <div className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4">
                <dt className="text-text-muted">{t('install.review.appUrl')}</dt>
                <dd className="break-all font-mono text-xs text-foreground sm:col-span-2 sm:pt-0.5">
                  {draft.institution.appUrl.trim() || t('install.review.notSet')}
                </dd>
              </div>
              <div className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4">
                <dt className="text-text-muted">{t('install.review.preset')}</dt>
                <dd className="flex flex-wrap items-center gap-2.5 font-medium text-foreground sm:col-span-2">
                  <span>{selectedPreset?.name ?? draft.institution.presetId}</span>
                  {presetColors !== null && (
                    <span
                      aria-hidden="true"
                      className="inline-grid h-3.5 w-16 grid-cols-4 overflow-hidden rounded-sm border border-border"
                    >
                      <span style={{ backgroundColor: presetColors.bg }} />
                      <span style={{ backgroundColor: presetColors.surface }} />
                      <span style={{ backgroundColor: presetColors.primary }} />
                      <span style={{ backgroundColor: presetColors.accent }} />
                    </span>
                  )}
                </dd>
              </div>
              <div className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4">
                <dt className="text-text-muted">{t('install.review.logo')}</dt>
                <dd className="text-foreground sm:col-span-2">{logoSummary}</dd>
              </div>
            </dl>
          </section>

          {/* Administrator */}
          <section className="space-y-3 pt-5">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-display text-base font-medium text-foreground">
                {t('install.step.admin')}
              </h2>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={isInstalling}
                aria-label={t('install.review.editAria', { section: t('install.step.admin') })}
                onClick={() => onEditStep('admin')}
              >
                {t('install.review.edit')}
              </Button>
            </div>
            <dl className="space-y-1.5 text-sm">
              {adminRows.map((row) => (
                <div
                  key={row.label}
                  className="grid grid-cols-1 gap-1 py-1 sm:grid-cols-3 sm:gap-4"
                >
                  <dt className="text-text-muted">{row.label}</dt>
                  <dd
                    className={
                      row.mono
                        ? 'font-mono font-medium text-foreground sm:col-span-2'
                        : 'font-medium text-foreground sm:col-span-2'
                    }
                  >
                    {row.value}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        </div>

        <div className="flex items-start gap-2.5 border-t border-border pt-5 text-xs leading-relaxed text-text-muted">
          <Lock className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <p>{t(secretsNoteKey)}</p>
        </div>

        {isInstalling && (
          <div
            role="status"
            aria-live="polite"
            className="rounded-sm border border-border bg-surface-muted px-4 py-3 text-xs leading-relaxed text-foreground"
          >
            {t('install.review.installingNote')}
          </div>
        )}
      </div>

      <div className="flex items-center justify-between gap-3 border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="ghost" disabled={isInstalling} onClick={onBack}>
          {t('install.back')}
        </Button>
        <Button type="button" variant="primary" loading={isInstalling} onClick={onInstall}>
          {isInstalling ? t('install.review.installing') : t('install.review.install')}
        </Button>
      </div>
    </div>
  )
}
