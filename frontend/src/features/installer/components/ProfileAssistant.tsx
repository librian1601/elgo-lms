import { AlertTriangle, Check, Cpu, RefreshCw, Sparkles } from 'lucide-react'
import { Button, Checkbox, cn, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { CONCURRENT_USER_PRESETS, formatBytesCompact } from '../recommendation.ts'
import type {
  EnvironmentGuidanceHintKey,
  HostingEnvironment,
  ProfileRecommendation,
  RecommendationReasonCode,
  RecommendationTipCode,
  ServerTier,
} from '../recommendation.ts'
import type { ClusterRuntime, DeploymentProfile, InstallHostProfile } from '../types.ts'

export interface ProfileAssistantProps {
  readonly hostProfile: InstallHostProfile | null
  readonly isLoadingHostProfile: boolean
  readonly hostProfileError: boolean
  readonly hostingEnvironment: HostingEnvironment
  readonly serverTier: ServerTier
  readonly concurrentUsersInput: string
  readonly concurrentUsersValue: number
  readonly requireHighAvailability: boolean
  readonly recommendation: ProfileRecommendation
  readonly isRecommendationApplied: boolean
  readonly onHostingEnvironmentChange: (next: HostingEnvironment) => void
  readonly onServerTierChange: (next: ServerTier) => void
  readonly onConcurrentUsersInputChange: (next: string) => void
  readonly onRequireHighAvailabilityChange: (checked: boolean) => void
  readonly onApplyRecommendation: (recommendation: ProfileRecommendation) => void
  readonly onRetryHostProfile: () => void
}

const RUNTIME_LABEL_KEYS: Readonly<Record<ClusterRuntime, TranslationKey>> = {
  kubernetes: 'install.assistant.runtime.kubernetes',
  container: 'install.assistant.runtime.container',
  bare_metal: 'install.assistant.runtime.bare_metal',
}

const PROFILE_TITLE_KEYS: Readonly<Record<DeploymentProfile, TranslationKey>> = {
  standalone: 'install.profile.standalone.title',
  load_balancer: 'install.profile.loadBalancer.title',
  kubernetes: 'install.profile.kubernetes.title',
}

const HOSTING_OPTIONS: readonly {
  readonly value: HostingEnvironment
  readonly labelKey: TranslationKey
}[] = [
  { value: 'local_lan', labelKey: 'install.assistant.hosting.local_lan' },
  { value: 'cloud_hosting', labelKey: 'install.assistant.hosting.cloud_hosting' },
]

const SERVER_TIER_OPTIONS: readonly {
  readonly value: ServerTier
  readonly labelKey: TranslationKey
}[] = [
  { value: 'standard_pc', labelKey: 'install.assistant.tier.standard_pc' },
  { value: 'vps_dedicated', labelKey: 'install.assistant.tier.vps_dedicated' },
  { value: 'k8s_cluster', labelKey: 'install.assistant.tier.k8s_cluster' },
]

const REASON_KEYS: Readonly<Record<RecommendationReasonCode, TranslationKey>> = {
  kubernetes_runtime: 'install.assistant.reason.kubernetes_runtime',
  k8s_cluster_selected: 'install.assistant.reason.k8s_cluster_selected',
  large_scale_kubernetes: 'install.assistant.reason.large_scale_kubernetes',
  standard_pc_ha_load_balancer: 'install.assistant.reason.standard_pc_ha_load_balancer',
  standard_pc_scale_load_balancer: 'install.assistant.reason.standard_pc_scale_load_balancer',
  ha_required: 'install.assistant.reason.ha_required',
  exceeds_single_node: 'install.assistant.reason.exceeds_single_node',
  standalone_sufficient: 'install.assistant.reason.standalone_sufficient',
}

const TIP_KEYS: Readonly<Record<RecommendationTipCode, TranslationKey>> = {
  low_disk_local_storage: 'install.assistant.tip.low_disk_local_storage',
  undersized_host_for_target: 'install.assistant.tip.undersized_host_for_target',
  tight_headroom_host: 'install.assistant.tip.tight_headroom_host',
  standard_pc_no_kubernetes: 'install.assistant.tip.standard_pc_no_kubernetes',
  lb_alternative_for_large_scale: 'install.assistant.tip.lb_alternative_for_large_scale',
  prepare_s3_and_proxy: 'install.assistant.tip.prepare_s3_and_proxy',
  standalone_simple_ops: 'install.assistant.tip.standalone_simple_ops',
}

const GUIDANCE_KEYS: Readonly<Record<EnvironmentGuidanceHintKey, TranslationKey>> = {
  local_lan_standalone: 'install.assistant.guidance.local_lan_standalone',
  local_lan_load_balancer: 'install.assistant.guidance.local_lan_load_balancer',
  local_lan_kubernetes: 'install.assistant.guidance.local_lan_kubernetes',
  cloud_hosting_standalone: 'install.assistant.guidance.cloud_hosting_standalone',
  cloud_hosting_load_balancer: 'install.assistant.guidance.cloud_hosting_load_balancer',
  cloud_hosting_kubernetes: 'install.assistant.guidance.cloud_hosting_kubernetes',
}

const PRESET_LABEL_KEYS: Readonly<Record<(typeof CONCURRENT_USER_PRESETS)[number], TranslationKey>> =
  {
    200: 'install.assistant.preset200',
    500: 'install.assistant.preset500',
    1500: 'install.assistant.preset1500',
    4000: 'install.assistant.preset4000',
  }

function isWarningTip(tip: RecommendationTipCode): boolean {
  return tip === 'low_disk_local_storage' || tip === 'undersized_host_for_target'
}

export function ProfileAssistant({
  hostProfile,
  isLoadingHostProfile,
  hostProfileError,
  hostingEnvironment,
  serverTier,
  concurrentUsersInput,
  concurrentUsersValue,
  requireHighAvailability,
  recommendation,
  isRecommendationApplied,
  onHostingEnvironmentChange,
  onServerTierChange,
  onConcurrentUsersInputChange,
  onRequireHighAvailabilityChange,
  onApplyRecommendation,
  onRetryHostProfile,
}: ProfileAssistantProps) {
  const { locale, t } = useI18n()

  const numberFormat = new Intl.NumberFormat(locale === 'id' ? 'id-ID' : 'en-US')
  const formattedUsers = numberFormat.format(concurrentUsersValue)
  const formattedCapacity = numberFormat.format(recommendation.estimatedSingleNodeCapacity)
  const isWarningFit =
    recommendation.serverFit === 'undersized' || recommendation.serverFit === 'tight'

  const hostSegments: string[] = []
  if (hostProfile !== null) {
    hostSegments.push(t('install.assistant.hostCpu', { cores: hostProfile.cpu_cores }))
    if (hostProfile.memory_bytes > 0) {
      hostSegments.push(
        t('install.assistant.hostRam', { ram: formatBytesCompact(hostProfile.memory_bytes) }),
      )
    }
    if (hostProfile.disk_free_bytes > 0) {
      hostSegments.push(
        t('install.assistant.hostDisk', {
          disk: formatBytesCompact(hostProfile.disk_free_bytes),
        }),
      )
    }
    hostSegments.push(t(RUNTIME_LABEL_KEYS[hostProfile.runtime]))
  }

  return (
    <div className="space-y-4 rounded-sm bg-surface-muted/40 p-4 text-foreground">
      <div className="space-y-1">
        <p className="flex items-center gap-1.5 text-sm font-semibold text-foreground">
          <Sparkles className="h-4 w-4 text-primary" aria-hidden="true" />
          <span>{t('install.assistant.title')}</span>
        </p>
        <p className="text-xs leading-relaxed text-text-muted">{t('install.assistant.subtitle')}</p>
      </div>

      {/* Host hardware summary strip */}
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 border-y border-border/80 py-2 text-xs">
        <Cpu className="h-3.5 w-3.5 shrink-0 text-text-muted" aria-hidden="true" />
        {isLoadingHostProfile ? (
          <span className="text-text-muted">{t('install.assistant.hostChecking')}</span>
        ) : hostProfile !== null ? (
          <span className="text-foreground">
            <span className="font-medium text-text-muted">{t('install.assistant.hostPrefix')}</span>{' '}
            <span className="font-mono tabular-nums">{hostSegments.join(' · ')}</span>
          </span>
        ) : (
          <span className="flex flex-wrap items-center gap-2 text-text-muted">
            <span>{t('install.assistant.hostUnavailable')}</span>
            {hostProfileError && (
              <button
                type="button"
                onClick={onRetryHostProfile}
                className="inline-flex cursor-pointer items-center gap-1 font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                <RefreshCw className="h-3 w-3" aria-hidden="true" />
                <span>{t('install.assistant.hostRetry')}</span>
              </button>
            )}
          </span>
        )}
      </div>

      {/* Question 1: Server location (LAN vs Cloud/VPS) */}
      <div className="space-y-1.5" role="group" aria-labelledby="install-assistant-hosting-label">
        <p id="install-assistant-hosting-label" className="text-xs font-medium text-foreground">
          {t('install.assistant.hostingLabel')}
        </p>
        <div className="flex flex-wrap gap-1.5">
          {HOSTING_OPTIONS.map((option) => {
            const active = hostingEnvironment === option.value
            return (
              <button
                key={option.value}
                type="button"
                aria-pressed={active}
                onClick={() => onHostingEnvironmentChange(option.value)}
                className={cn(
                  'cursor-pointer rounded-sm border px-2.5 py-1.5 text-xs transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  active
                    ? 'border-primary bg-primary font-medium text-primary-foreground'
                    : 'border-border bg-surface text-foreground hover:bg-surface-muted',
                )}
              >
                {t(option.labelKey)}
              </button>
            )
          })}
        </div>
      </div>

      {/* Question 2: Hardware tier (Standard PC vs VPS/Dedicated vs Kubernetes) */}
      <div className="space-y-1.5" role="group" aria-labelledby="install-assistant-tier-label">
        <p id="install-assistant-tier-label" className="text-xs font-medium text-foreground">
          {t('install.assistant.tierLabel')}
        </p>
        <div className="flex flex-wrap gap-1.5">
          {SERVER_TIER_OPTIONS.map((option) => {
            const active = serverTier === option.value
            return (
              <button
                key={option.value}
                type="button"
                aria-pressed={active}
                onClick={() => onServerTierChange(option.value)}
                className={cn(
                  'cursor-pointer rounded-sm border px-2.5 py-1.5 text-xs transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  active
                    ? 'border-primary bg-primary font-medium text-primary-foreground'
                    : 'border-border bg-surface text-foreground hover:bg-surface-muted',
                )}
              >
                {t(option.labelKey)}
              </button>
            )
          })}
        </div>
      </div>

      {/* Question 3 & 4: Exam concurrency calculator + HA checkbox */}
      <div className="space-y-3">
        <div className="flex flex-col gap-2.5 sm:flex-row sm:items-end sm:justify-between">
          <div className="space-y-1.5">
            <label
              htmlFor="install-concurrent-exam-users"
              className="block text-xs font-medium text-foreground"
            >
              {t('install.assistant.usersLabel')}
            </label>
            <div className="flex flex-wrap items-center gap-1.5">
              {CONCURRENT_USER_PRESETS.map((preset) => {
                const active = concurrentUsersValue === preset
                return (
                  <button
                    key={preset}
                    type="button"
                    aria-pressed={active}
                    onClick={() => onConcurrentUsersInputChange(String(preset))}
                    className={cn(
                      'cursor-pointer rounded-sm border px-2.5 py-1 font-mono text-xs tabular-nums transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                      active
                        ? 'border-primary bg-primary text-primary-foreground'
                        : 'border-border bg-surface text-foreground hover:bg-surface-muted',
                    )}
                  >
                    {t(PRESET_LABEL_KEYS[preset])}
                  </button>
                )
              })}
            </div>
          </div>

          <div className="w-full sm:w-32">
            <Input
              id="install-concurrent-exam-users"
              aria-label={t('install.assistant.usersLabel')}
              name="concurrent_exam_users"
              mono
              inputMode="numeric"
              value={concurrentUsersInput}
              onChange={(event) => {
                const digitsOnly = event.target.value.replaceAll(/[^\d]/g, '')
                onConcurrentUsersInputChange(digitsOnly)
              }}
              placeholder={t('install.assistant.usersPlaceholder')}
              autoComplete="off"
            />
          </div>
        </div>
        <p className="text-xs text-text-muted">{t('install.assistant.usersHint')}</p>

        <Checkbox
          label={t('install.assistant.haLabel')}
          hint={t('install.assistant.haHint')}
          checked={requireHighAvailability}
          onChange={(event) => onRequireHighAvailabilityChange(event.target.checked)}
        />
      </div>

      {/* Recommendation callout */}
      <div
        className={cn(
          'space-y-2.5 border-s-2 px-3.5 py-3 text-xs leading-relaxed',
          isWarningFit
            ? 'border-warning bg-warning-soft/60 text-foreground'
            : 'border-primary bg-surface/85 text-foreground',
        )}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs font-medium text-foreground">
            <span className="text-text-muted">{t('install.assistant.recommendedLabel')}</span>{' '}
            <span className="font-semibold text-primary">
              {t(PROFILE_TITLE_KEYS[recommendation.recommendedProfile])}
            </span>
          </p>

          {isRecommendationApplied ? (
            <span className="inline-flex items-center gap-1 text-xs font-medium text-success">
              <Check className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('install.assistant.applied')}</span>
            </span>
          ) : (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => onApplyRecommendation(recommendation)}
            >
              {t('install.assistant.apply')}
            </Button>
          )}
        </div>

        <p className="text-xs text-foreground">
          {t(REASON_KEYS[recommendation.reasonCode], {
            users: formattedUsers,
            capacity: formattedCapacity,
          })}
        </p>

        <p className="text-xs text-text-muted">
          {t(GUIDANCE_KEYS[recommendation.suggestedFormDefaults.guidanceHintKey])}
        </p>

        <p className="font-mono text-[11px] text-text-muted tabular-nums">
          {t('install.assistant.capacityLine', { capacity: formattedCapacity })}
          {recommendation.recommendedNodes > 1 && (
            <>
              {' · '}
              {t('install.assistant.nodesLine', { nodes: recommendation.recommendedNodes })}
            </>
          )}
        </p>

        {recommendation.tips.length > 0 && (
          <ul className="space-y-1 pt-0.5 text-xs">
            {recommendation.tips.map((tip) => {
              const warning = isWarningTip(tip)
              return (
                <li
                  key={tip}
                  className={cn(
                    'flex items-start gap-1.5',
                    warning ? 'text-warning-foreground' : 'text-text-muted',
                  )}
                >
                  {warning ? (
                    <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  ) : (
                    <span
                      className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-text-muted"
                      aria-hidden="true"
                    />
                  )}
                  <span>
                    {t(TIP_KEYS[tip], {
                      users: formattedUsers,
                      capacity: formattedCapacity,
                    })}
                  </span>
                </li>
              )
            })}
          </ul>
        )}

        {isRecommendationApplied && (
          <p
            role="status"
            aria-live="polite"
            className="flex items-start gap-1.5 border-t border-border/70 pt-2 text-xs text-success-foreground"
          >
            <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
            <span>{t('install.assistant.appliedFeedback')}</span>
          </p>
        )}
      </div>

      {/* Unified 3-profile quick comparison table */}
      <div className="space-y-2 border-t border-border/80 pt-3.5">
        <p className="text-xs font-medium text-foreground">
          {t('install.assistant.comparisonTitle')}
        </p>
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-start text-xs text-text-muted">
            <thead>
              <tr className="border-b border-border text-foreground">
                <th className="py-1.5 pe-3 font-medium">{t('install.guide.profileColName')}</th>
                <th className="py-1.5 pe-3 font-medium">{t('install.guide.profileColBestFor')}</th>
                <th className="py-1.5 font-medium">{t('install.guide.profileColPrepare')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/70">
              <tr>
                <td className="py-2 pe-3 font-medium text-foreground">
                  {t('install.profile.standalone.title')}
                </td>
                <td className="py-2 pe-3">{t('install.guide.profileStandaloneBestFor')}</td>
                <td className="py-2">{t('install.guide.profileStandalonePrepare')}</td>
              </tr>
              <tr>
                <td className="py-2 pe-3 font-medium text-foreground">
                  {t('install.profile.loadBalancer.title')}
                </td>
                <td className="py-2 pe-3">{t('install.guide.profileLoadBalancerBestFor')}</td>
                <td className="py-2">{t('install.guide.profileLoadBalancerPrepare')}</td>
              </tr>
              <tr>
                <td className="py-2 pe-3 font-medium text-foreground">
                  {t('install.profile.kubernetes.title')}
                </td>
                <td className="py-2 pe-3">{t('install.guide.profileKubernetesBestFor')}</td>
                <td className="py-2">{t('install.guide.profileKubernetesPrepare')}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
