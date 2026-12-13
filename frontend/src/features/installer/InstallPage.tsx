import { Moon, Sun } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Navigate } from 'react-router'
import { BrandLogo } from '../../components/layout/BrandLogo.tsx'
import { Button } from '../../components/ui/index.ts'
import {
  clearCachedSiteSettings,
  LocaleScope,
  preloadLocaleDictionary,
  useI18n,
} from '../../core/i18n/index.ts'
import type { TranslationKey } from '../../core/i18n/index.ts'
import { clearCachedThemeConfig, useTheme } from '../../core/theme/index.ts'
import {
  completeInstall,
  fetchInstallHostProfile,
  testInstallConnections,
  useInstallStatusQuery,
  verifySetupToken,
} from './api.ts'
import { InstallDoneView } from './components/InstallDoneView.tsx'
import { StepIndicator } from './components/StepIndicator.tsx'
import {
  buildCompletePayload,
  buildConnectionsRequest,
  createInitialDraft,
  describeCompleteError,
  describeConnectionsApiError,
  describeTokenVerifyError,
  INSTALLER_STEPS,
  redactDraftSecrets,
  validateAdminDraft,
  validateConnectionsDraft,
  validateInstitutionDraft,
} from './draft.ts'
import {
  DEFAULT_CLUSTER_DRAIN_SECONDS,
  isClusterProfile,
} from './deploymentProfile.ts'
import {
  DEFAULT_CONCURRENT_EXAM_USERS,
  inferDefaultHostingEnvironment,
  inferDefaultServerTier,
} from './recommendation.ts'
import type { HostingEnvironment, ProfileRecommendation, ServerTier } from './recommendation.ts'
import type {
  AdminDraft,
  CompleteInstallError,
  ConnectionsApiErrorInfo,
  DatabaseDraft,
  DeploymentDraft,
  InstallerDraft,
  InstallerStepId,
  InstitutionDraft,
  RedisDraft,
  StorageDraft,
} from './draft.ts'
import { AdminStep } from './steps/AdminStep.tsx'
import { ConnectionsStep } from './steps/ConnectionsStep.tsx'
import { InstitutionStep } from './steps/InstitutionStep.tsx'
import { ReviewStep } from './steps/ReviewStep.tsx'
import { WelcomeStep } from './steps/WelcomeStep.tsx'
import type {
  InstallCompleteResponse,
  InstallConnectionsReport,
  InstallHostProfile,
  InstallStatus,
  SiteLocale,
} from './types.ts'

const STEP_HEADER_KEYS: Readonly<
  Record<InstallerStepId, { readonly title: TranslationKey; readonly subtitle: TranslationKey }>
> = {
  welcome: {
    title: 'install.welcome.title',
    subtitle: 'install.welcome.subtitle',
  },
  connections: {
    title: 'install.connections.title',
    subtitle: 'install.connections.subtitle',
  },
  institution: {
    title: 'install.institution.title',
    subtitle: 'install.institution.subtitle',
  },
  admin: {
    title: 'install.admin.title',
    subtitle: 'install.admin.subtitle',
  },
  review: {
    title: 'install.review.title',
    subtitle: 'install.review.subtitle',
  },
}

function InstallerHeader() {
  const { t } = useI18n()
  const { mode, toggleMode } = useTheme()

  return (
    <header className="border-b border-border bg-surface/95 shadow-sm">
      <div className="mx-auto flex max-w-3xl items-center justify-between gap-4 px-4 py-3.5 sm:px-6">
        <BrandLogo
          compact
          institutionName="elgo-lms"
          logoUrl={null}
          subtitle={t('install.brandTagline')}
        />

        <Button
          variant="ghost"
          size="sm"
          onClick={toggleMode}
          aria-label={mode === 'dark' ? t('nav.switchToLight') : t('nav.switchToDark')}
        >
          {mode === 'dark' ? (
            <Sun className="h-4 w-4" aria-hidden="true" />
          ) : (
            <Moon className="h-4 w-4" aria-hidden="true" />
          )}
          <span className="hidden sm:inline">
            {mode === 'dark' ? t('nav.lightMode') : t('nav.darkMode')}
          </span>
        </Button>
      </div>
    </header>
  )
}

interface InstallerWorkspaceProps {
  readonly status: InstallStatus
  readonly draft: InstallerDraft
  readonly onUpdateDraft: (updater: (current: InstallerDraft) => InstallerDraft) => void
  readonly onLocaleSwitch: (nextLocale: SiteLocale) => void
}

function InstallerWorkspace({
  status,
  draft,
  onUpdateDraft,
  onLocaleSwitch,
}: InstallerWorkspaceProps) {
  const { t } = useI18n()

  const [currentStep, setCurrentStep] = useState<InstallerStepId>('welcome')
  const [isVerifyingToken, setIsVerifyingToken] = useState(false)
  const [tokenError, setTokenError] = useState<string | null>(null)
  const [connectionsReport, setConnectionsReport] = useState<InstallConnectionsReport | null>(null)
  const [connectionsApiError, setConnectionsApiError] = useState<ConnectionsApiErrorInfo | null>(
    null,
  )
  const [isTestingConnections, setIsTestingConnections] = useState(false)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})
  const [isInstalling, setIsInstalling] = useState(false)
  const [completeError, setCompleteError] = useState<CompleteInstallError | null>(null)
  const [completedResult, setCompletedResult] = useState<InstallCompleteResponse | null>(null)
  const [hostProfile, setHostProfile] = useState<InstallHostProfile | null>(null)
  const [isLoadingHostProfile, setIsLoadingHostProfile] = useState(false)
  const [hostProfileError, setHostProfileError] = useState(false)
  const [hostingEnvironment, setHostingEnvironment] = useState<HostingEnvironment>(() =>
    inferDefaultHostingEnvironment(null, draft.database.host),
  )
  const [serverTier, setServerTier] = useState<ServerTier>(() => inferDefaultServerTier(null))
  const [concurrentUsersInput, setConcurrentUsersInput] = useState(
    String(DEFAULT_CONCURRENT_EXAM_USERS),
  )
  const [requireHighAvailability, setRequireHighAvailability] = useState(false)
  const [appliedSignature, setAppliedSignature] = useState<string | null>(null)

  const connectionTestRunIdRef = useRef(0)
  const hostProfileRunIdRef = useRef(0)
  const hostProfileAbortRef = useRef<AbortController | null>(null)
  const hostingTouchedRef = useRef(false)
  const tierTouchedRef = useRef(false)

  useEffect(() => {
    const previousTitle = document.title
    document.title = t('install.documentTitle')
    return () => {
      document.title = previousTitle
    }
  }, [t])

  useEffect(() => {
    return () => {
      hostProfileAbortRef.current?.abort()
      // Clear any one-time secrets from in-memory React state on unmount.
      setCompletedResult(null)
    }
  }, [])

  const loadHostProfile = (token: string, currentDatabaseHost: string): void => {
    const trimmed = token.trim()
    if (trimmed.length === 0) {
      return
    }
    hostProfileAbortRef.current?.abort()
    const controller = new AbortController()
    hostProfileAbortRef.current = controller
    const runId = hostProfileRunIdRef.current + 1
    hostProfileRunIdRef.current = runId
    setIsLoadingHostProfile(true)
    setHostProfileError(false)

    void fetchInstallHostProfile(trimmed, controller.signal)
      .then((profile) => {
        if (hostProfileRunIdRef.current !== runId) {
          return
        }
        setHostProfile(profile)
        if (!hostingTouchedRef.current) {
          setHostingEnvironment(inferDefaultHostingEnvironment(profile, currentDatabaseHost))
        }
        if (!tierTouchedRef.current) {
          setServerTier(inferDefaultServerTier(profile))
        }
      })
      .catch(() => {
        if (hostProfileRunIdRef.current !== runId) {
          return
        }
        setHostProfileError(true)
      })
      .finally(() => {
        if (hostProfileRunIdRef.current === runId) {
          setIsLoadingHostProfile(false)
        }
      })
  }

  const goToStep = (step: InstallerStepId): void => {
    setCurrentStep(step)
    setCompleteError(null)
    window.scrollTo({ top: 0 })
  }

  const clearFieldErrorKeys = (keys: readonly string[]): void => {
    setFieldErrors((current) => {
      let changed = false
      const next: Record<string, string> = {}
      for (const [key, value] of Object.entries(current)) {
        if (keys.includes(key)) {
          changed = true
        } else {
          next[key] = value
        }
      }
      return changed ? next : current
    })
  }

  const invalidateConnectionProbe = (): void => {
    connectionTestRunIdRef.current += 1
    setConnectionsReport(null)
    setConnectionsApiError(null)
    setIsTestingConnections(false)
  }

  const handleLocaleChange = (nextLocale: SiteLocale): void => {
    setTokenError(null)
    setFieldErrors({})
    onLocaleSwitch(nextLocale)
  }

  const handleTokenChange = (nextToken: string): void => {
    onUpdateDraft((current) => ({ ...current, token: nextToken }))
    setTokenError(null)
    clearFieldErrorKeys(['token'])
    hostProfileRunIdRef.current += 1
    hostProfileAbortRef.current?.abort()
    setHostProfile(null)
    setHostProfileError(false)
    setIsLoadingHostProfile(false)
    setAppliedSignature(null)
  }

  const handleVerifyToken = async (): Promise<void> => {
    const trimmed = draft.token.trim()
    if (trimmed.length === 0) {
      setTokenError(null)
      setFieldErrors((current) => ({ ...current, token: t('install.welcome.tokenRequired') }))
      return
    }

    setTokenError(null)
    clearFieldErrorKeys(['token'])
    setIsVerifyingToken(true)

    try {
      const result = await verifySetupToken(trimmed)
      if (!result.valid) {
        setTokenError(t('install.error.invalidToken'))
        return
      }
      loadHostProfile(trimmed, draft.database.host)
      goToStep('connections')
    } catch (error: unknown) {
      setTokenError(describeTokenVerifyError(error, t))
    } finally {
      setIsVerifyingToken(false)
    }
  }

  const handleDeploymentChange = (changes: Partial<DeploymentDraft>): void => {
    if (changes.profile !== undefined) {
      invalidateConnectionProbe()
      setAppliedSignature(null)
    }
    onUpdateDraft((current) => {
      const nextProfile = changes.profile ?? current.deployment.profile
      const switchingToCluster =
        changes.profile !== undefined &&
        isClusterProfile(nextProfile) &&
        !isClusterProfile(current.deployment.profile)
      const switchingToStandalone =
        changes.profile !== undefined &&
        !isClusterProfile(nextProfile) &&
        isClusterProfile(current.deployment.profile)

      const nextDrain =
        changes.drainDelaySeconds !== undefined
          ? changes.drainDelaySeconds
          : switchingToCluster && current.deployment.drainDelaySeconds.trim() === '0'
            ? String(DEFAULT_CLUSTER_DRAIN_SECONDS)
            : switchingToStandalone &&
                current.deployment.drainDelaySeconds.trim() === String(DEFAULT_CLUSTER_DRAIN_SECONDS)
              ? '0'
              : current.deployment.drainDelaySeconds

      return {
        ...current,
        deployment: {
          ...current.deployment,
          ...changes,
          drainDelaySeconds: nextDrain,
        },
        storage:
          isClusterProfile(nextProfile) && current.storage.driver !== 's3'
            ? { ...current.storage, driver: 's3' }
            : current.storage,
      }
    })
    clearFieldErrorKeys([
      'deployment_profile',
      'trusted_proxies',
      'drain_delay_seconds',
      'kubernetes_namespace',
      'storage.driver',
    ])
  }

  const handleHostingEnvironmentChange = (next: HostingEnvironment): void => {
    hostingTouchedRef.current = true
    setHostingEnvironment(next)
    setAppliedSignature(null)
  }

  const handleServerTierChange = (next: ServerTier): void => {
    tierTouchedRef.current = true
    setServerTier(next)
    setAppliedSignature(null)
  }

  const handleConcurrentUsersInputChange = (next: string): void => {
    setConcurrentUsersInput(next)
    setAppliedSignature(null)
  }

  const handleRequireHighAvailabilityChange = (checked: boolean): void => {
    setRequireHighAvailability(checked)
    setAppliedSignature(null)
  }

  const handleApplyRecommendation = (recommendation: ProfileRecommendation): void => {
    invalidateConnectionProbe()
    const nextProfile = recommendation.recommendedProfile
    const defaults = recommendation.suggestedFormDefaults

    onUpdateDraft((current) => {
      const switchingToCluster =
        isClusterProfile(nextProfile) && !isClusterProfile(current.deployment.profile)
      const switchingToStandalone =
        !isClusterProfile(nextProfile) && isClusterProfile(current.deployment.profile)

      const nextDrain =
        switchingToCluster && current.deployment.drainDelaySeconds.trim() === '0'
          ? String(DEFAULT_CLUSTER_DRAIN_SECONDS)
          : switchingToStandalone &&
              current.deployment.drainDelaySeconds.trim() === String(DEFAULT_CLUSTER_DRAIN_SECONDS)
            ? '0'
            : current.deployment.drainDelaySeconds

      const nextTrustedProxies =
        isClusterProfile(nextProfile) && current.deployment.trustedProxies.trim().length === 0
          ? defaults.trustedProxiesPreset
          : current.deployment.trustedProxies

      const nextStorage: StorageDraft = isClusterProfile(nextProfile)
        ? {
            ...current.storage,
            driver: 's3',
            s3: {
              ...current.storage.s3,
              forcePathStyle: defaults.s3ForcePathStyle,
            },
          }
        : current.storage

      return {
        ...current,
        deployment: {
          ...current.deployment,
          profile: nextProfile,
          drainDelaySeconds: nextDrain,
          trustedProxies: nextTrustedProxies,
        },
        database: {
          ...current.database,
          sslMode: defaults.sslMode,
        },
        storage: nextStorage,
      }
    })

    clearFieldErrorKeys([
      'deployment_profile',
      'trusted_proxies',
      'drain_delay_seconds',
      'kubernetes_namespace',
      'storage.driver',
      'database.ssl_mode',
    ])
    setAppliedSignature(
      `${nextProfile}|${hostingEnvironment}|${serverTier}|${concurrentUsersInput}|${String(requireHighAvailability)}`,
    )
  }

  const handleDatabaseChange = (changes: Partial<DatabaseDraft>): void => {
    invalidateConnectionProbe()
    onUpdateDraft((current) => ({
      ...current,
      database: { ...current.database, ...changes },
    }))
    clearFieldErrorKeys([
      'database',
      'database.use_env',
      'database.host',
      'database.port',
      'database.database',
      'database.user',
      'database.password',
      'database.ssl_mode',
    ])
  }

  const handleRedisChange = (changes: Partial<RedisDraft>): void => {
    invalidateConnectionProbe()
    onUpdateDraft((current) => ({
      ...current,
      redis: { ...current.redis, ...changes },
    }))
    clearFieldErrorKeys(['redis', 'redis.use_env', 'redis.addr', 'redis.db', 'redis.password'])
  }

  const handleStorageChange = (changes: Partial<StorageDraft>): void => {
    invalidateConnectionProbe()
    onUpdateDraft((current) => ({
      ...current,
      storage: { ...current.storage, ...changes },
    }))
    clearFieldErrorKeys([
      'storage',
      'storage.driver',
      'storage.local_dir',
      'storage.s3',
      'storage.s3.endpoint',
      'storage.s3.region',
      'storage.s3.bucket',
      'storage.s3.access_key_id',
      'storage.s3.secret_access_key',
      'storage.s3.prefix',
      'storage.s3.force_path_style',
    ])
  }

  const handleTestConnections = async (): Promise<void> => {
    const validationErrors = validateConnectionsDraft(draft, t)
    if (Object.keys(validationErrors).length > 0) {
      setFieldErrors(validationErrors)
      setConnectionsReport(null)
      setConnectionsApiError(null)
      return
    }

    setFieldErrors({})
    setConnectionsApiError(null)
    setConnectionsReport(null)

    const runId = connectionTestRunIdRef.current + 1
    connectionTestRunIdRef.current = runId
    setIsTestingConnections(true)

    try {
      const report = await testInstallConnections(
        draft.token.trim(),
        buildConnectionsRequest(draft),
      )
      if (connectionTestRunIdRef.current !== runId) {
        return
      }
      setConnectionsReport(report)
    } catch (error: unknown) {
      if (connectionTestRunIdRef.current !== runId) {
        return
      }
      setConnectionsApiError(describeConnectionsApiError(error, t))
    } finally {
      if (connectionTestRunIdRef.current === runId) {
        setIsTestingConnections(false)
      }
    }
  }

  const handleConnectionsNext = (): void => {
    if (connectionsReport?.ready !== true || isTestingConnections) {
      return
    }
    goToStep('institution')
  }

  const handleInstitutionChange = (changes: Partial<Omit<InstitutionDraft, 'logo'>>): void => {
    onUpdateDraft((current) => ({
      ...current,
      institution: { ...current.institution, ...changes },
    }))
    const keysToClear: string[] = []
    if (changes.name !== undefined) {
      keysToClear.push('institution.name')
    }
    if (changes.appUrl !== undefined) {
      keysToClear.push('institution.app_url')
    }
    if (changes.presetId !== undefined) {
      keysToClear.push('institution.preset_id')
    }
    if (keysToClear.length > 0) {
      clearFieldErrorKeys(keysToClear)
    }
  }

  const handleLogoChange = (logo: File | null, error: string | null): void => {
    onUpdateDraft((current) => ({
      ...current,
      institution: { ...current.institution, logo },
    }))
    setFieldErrors((current) => {
      if (error === null) {
        if (!('logo' in current)) {
          return current
        }
        const next = { ...current }
        delete next['logo']
        return next
      }
      return { ...current, logo: error }
    })
  }

  const handleInstitutionNext = (): void => {
    const errors = validateInstitutionDraft(draft.institution, t)
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors)
      return
    }
    setFieldErrors({})
    goToStep('admin')
  }

  const handleAdminChange = (changes: Partial<AdminDraft>): void => {
    onUpdateDraft((current) => ({
      ...current,
      admin: { ...current.admin, ...changes },
    }))
    const keysToClear: string[] = []
    if (changes.fullName !== undefined) {
      keysToClear.push('admin.full_name')
    }
    if (changes.email !== undefined) {
      keysToClear.push('admin.email')
    }
    if (changes.password !== undefined) {
      keysToClear.push('admin.password', 'admin.confirm_password')
    }
    if (changes.confirmPassword !== undefined) {
      keysToClear.push('admin.confirm_password')
    }
    if (keysToClear.length > 0) {
      clearFieldErrorKeys(keysToClear)
    }
  }

  const handleAdminNext = (): void => {
    const errors = validateAdminDraft(draft.admin, t)
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors)
      return
    }
    setFieldErrors({})
    goToStep('review')
  }

  const handleCompleteInstall = async (): Promise<void> => {
    setCompleteError(null)
    setIsInstalling(true)

    try {
      const result = await completeInstall(
        draft.token.trim(),
        buildCompletePayload(draft),
        draft.institution.logo,
      )
      clearCachedSiteSettings()
      clearCachedThemeConfig()
      onUpdateDraft(redactDraftSecrets)
      setCompletedResult(result)
      window.scrollTo({ top: 0 })
    } catch (error: unknown) {
      const parsed = describeCompleteError(error, t)
      setCompleteError(parsed)
      if (Object.keys(parsed.details).length > 0) {
        setFieldErrors(parsed.details)
      }
      if (parsed.connectionFailed || parsed.alreadyInstalled) {
        invalidateConnectionProbe()
      }
    } finally {
      setIsInstalling(false)
    }
  }

  const currentIndex = INSTALLER_STEPS.indexOf(currentStep)
  const headerKeys = STEP_HEADER_KEYS[currentStep]

  return (
    <div className="flex min-h-svh flex-col bg-bg text-foreground">
      <InstallerHeader />

      <main className="mx-auto w-full max-w-3xl flex-1 px-4 py-8 sm:px-6 sm:py-10">
        {completedResult !== null ? (
          <InstallDoneView result={completedResult} />
        ) : (
          <>
            <StepIndicator
              currentStep={currentStep}
              disabled={isVerifyingToken || isTestingConnections || isInstalling}
              onSelectStep={goToStep}
            />

            <section
              aria-labelledby="install-step-title"
              className="rounded-md border border-border bg-surface shadow-card"
            >
              <div className="border-b border-border px-6 py-5 sm:px-8 sm:py-6">
                <p className="text-xs font-medium text-text-muted tabular-nums">
                  {t('install.stepCounter', {
                    current: currentIndex + 1,
                    total: INSTALLER_STEPS.length,
                  })}
                </p>
                <h1
                  id="install-step-title"
                  className="mt-1 font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl"
                >
                  {t(headerKeys.title)}
                </h1>
                <p className="mt-1.5 max-w-2xl text-sm leading-relaxed text-text-muted">
                  {t(headerKeys.subtitle)}
                </p>
              </div>

              {currentStep === 'welcome' && (
                <WelcomeStep
                  supportedLocales={status.supported_locales}
                  locale={draft.locale}
                  token={draft.token}
                  isVerifying={isVerifyingToken}
                  errorMessage={tokenError}
                  fieldError={fieldErrors['token']}
                  onLocaleChange={handleLocaleChange}
                  onTokenChange={handleTokenChange}
                  onSubmit={() => {
                    void handleVerifyToken()
                  }}
                />
              )}

              {currentStep === 'connections' && (
                <ConnectionsStep
                  envHints={status.env_hints}
                  hostProfile={hostProfile}
                  isLoadingHostProfile={isLoadingHostProfile}
                  hostProfileError={hostProfileError}
                  hostingEnvironment={hostingEnvironment}
                  serverTier={serverTier}
                  concurrentUsersInput={concurrentUsersInput}
                  concurrentUsersValue={
                    concurrentUsersInput.trim().length > 0 && Number(concurrentUsersInput) > 0
                      ? Number(concurrentUsersInput)
                      : DEFAULT_CONCURRENT_EXAM_USERS
                  }
                  requireHighAvailability={requireHighAvailability}
                  isRecommendationApplied={
                    appliedSignature ===
                    `${draft.deployment.profile}|${hostingEnvironment}|${serverTier}|${concurrentUsersInput}|${String(requireHighAvailability)}`
                  }
                  deployment={draft.deployment}
                  database={draft.database}
                  redis={draft.redis}
                  storage={draft.storage}
                  fieldErrors={fieldErrors}
                  apiError={connectionsApiError}
                  report={connectionsReport}
                  isTesting={isTestingConnections}
                  onHostingEnvironmentChange={handleHostingEnvironmentChange}
                  onServerTierChange={handleServerTierChange}
                  onConcurrentUsersInputChange={handleConcurrentUsersInputChange}
                  onRequireHighAvailabilityChange={handleRequireHighAvailabilityChange}
                  onApplyRecommendation={handleApplyRecommendation}
                  onRetryHostProfile={() => loadHostProfile(draft.token, draft.database.host)}
                  onDeploymentChange={handleDeploymentChange}
                  onDatabaseChange={handleDatabaseChange}
                  onRedisChange={handleRedisChange}
                  onStorageChange={handleStorageChange}
                  onTestConnections={() => {
                    void handleTestConnections()
                  }}
                  onGoToWelcome={() => goToStep('welcome')}
                  onBack={() => goToStep('welcome')}
                  onNext={handleConnectionsNext}
                />
              )}

              {currentStep === 'institution' && (
                <InstitutionStep
                  institution={draft.institution}
                  fieldErrors={fieldErrors}
                  onChange={handleInstitutionChange}
                  onLogoChange={handleLogoChange}
                  onBack={() => goToStep('connections')}
                  onNext={handleInstitutionNext}
                />
              )}

              {currentStep === 'admin' && (
                <AdminStep
                  admin={draft.admin}
                  fieldErrors={fieldErrors}
                  onChange={handleAdminChange}
                  onBack={() => goToStep('institution')}
                  onNext={handleAdminNext}
                />
              )}

              {currentStep === 'review' && (
                <ReviewStep
                  draft={draft}
                  isInstalling={isInstalling}
                  error={completeError}
                  onEditStep={goToStep}
                  onBack={() => goToStep('admin')}
                  onInstall={() => {
                    void handleCompleteInstall()
                  }}
                />
              )}
            </section>
          </>
        )}
      </main>
    </div>
  )
}

function InstallerWizard({ status }: { readonly status: InstallStatus }) {
  const { locale: initialLocale } = useI18n()
  const [draft, setDraft] = useState<InstallerDraft>(() =>
    createInitialDraft(status, initialLocale),
  )
  const localeSwitchIdRef = useRef(0)

  const handleLocaleSwitch = (nextLocale: SiteLocale): void => {
    const switchId = localeSwitchIdRef.current + 1
    localeSwitchIdRef.current = switchId
    void preloadLocaleDictionary(nextLocale)
      .catch(() => undefined)
      .then(() => {
        if (localeSwitchIdRef.current === switchId) {
          setDraft((current) => ({ ...current, locale: nextLocale }))
        }
      })
  }

  return (
    <LocaleScope locale={draft.locale}>
      <InstallerWorkspace
        status={status}
        draft={draft}
        onUpdateDraft={setDraft}
        onLocaleSwitch={handleLocaleSwitch}
      />
    </LocaleScope>
  )
}

export function InstallPage() {
  const { t } = useI18n()
  const statusQuery = useInstallStatusQuery()

  if (statusQuery.isPending) {
    return (
      <div className="flex min-h-svh flex-col bg-bg text-foreground">
        <InstallerHeader />
        <main className="flex flex-1 items-center justify-center px-6">
          <p role="status" aria-live="polite" className="text-sm text-text-muted">
            {t('install.checkingServer')}
          </p>
        </main>
      </div>
    )
  }

  if (statusQuery.isError) {
    return (
      <div className="flex min-h-svh flex-col bg-bg text-foreground">
        <InstallerHeader />
        <main className="flex flex-1 items-center justify-center px-6 py-12">
          <section
            role="alert"
            className="w-full max-w-md space-y-4 rounded-md border border-border bg-surface p-7 shadow-card"
          >
            <div className="space-y-1.5">
              <h1 className="font-display text-xl font-medium tracking-tight text-foreground">
                {t('install.unreachableTitle')}
              </h1>
              <p className="text-sm leading-relaxed text-text-muted">
                {t('install.unreachableBody')}
              </p>
            </div>
            <div>
              <Button
                type="button"
                variant="primary"
                onClick={() => {
                  void statusQuery.refetch()
                }}
              >
                {t('common.retry')}
              </Button>
            </div>
          </section>
        </main>
      </div>
    )
  }

  if (statusQuery.data === null || statusQuery.data.installed) {
    return <Navigate to="/" replace />
  }

  return <InstallerWizard status={statusQuery.data} />
}
