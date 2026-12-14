import {
  Check,
  CheckCircle2,
  Copy,
  Download,
  Eye,
  EyeOff,
  FileCode2,
  ShieldAlert,
} from 'lucide-react'
import { useState } from 'react'
import { Button, Dialog, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { InstallArtifact, InstallCompleteResponse } from '../types.ts'

export interface InstallDoneViewProps {
  readonly result: InstallCompleteResponse
}

function triggerArtifactDownload(artifact: InstallArtifact): void {
  const blob = new Blob([artifact.content], { type: artifact.media_type })
  const objectUrl = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = objectUrl
  anchor.download = artifact.filename
  anchor.rel = 'noopener'
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => {
    URL.revokeObjectURL(objectUrl)
  }, 1_000)
}

export function InstallDoneView({ result }: InstallDoneViewProps) {
  const { t } = useI18n()
  const artifacts = result.deployment_artifacts
  const files = artifacts?.files ?? []

  // Kept strictly in React in-memory state — never persisted to storage.
  const [savedFiles, setSavedFiles] = useState<ReadonlySet<string>>(() => new Set())
  const [copiedFile, setCopiedFile] = useState<string | null>(null)
  const [expandedFiles, setExpandedFiles] = useState<ReadonlySet<string>>(() => new Set())
  const [confirmLeaveOpen, setConfirmLeaveOpen] = useState(false)

  const allArtifactsSaved =
    files.length === 0 || files.every((file) => savedFiles.has(file.filename))

  const markSaved = (filename: string): void => {
    setSavedFiles((current) => {
      if (current.has(filename)) {
        return current
      }
      const next = new Set(current)
      next.add(filename)
      return next
    })
  }

  const handleCopy = async (artifact: InstallArtifact): Promise<void> => {
    try {
      await navigator.clipboard.writeText(artifact.content)
      markSaved(artifact.filename)
      setCopiedFile(artifact.filename)
      window.setTimeout(() => {
        setCopiedFile((current) => (current === artifact.filename ? null : current))
      }, 2_000)
    } catch {
      // Fallback: reveal preview so the operator can copy manually.
      setExpandedFiles((current) => {
        const next = new Set(current)
        next.add(artifact.filename)
        return next
      })
    }
  }

  const handleDownload = (artifact: InstallArtifact): void => {
    triggerArtifactDownload(artifact)
    markSaved(artifact.filename)
  }

  const togglePreview = (filename: string): void => {
    setExpandedFiles((current) => {
      const next = new Set(current)
      if (next.has(filename)) {
        next.delete(filename)
      } else {
        next.add(filename)
      }
      return next
    })
  }

  const navigateToLogin = (): void => {
    window.location.assign('/login')
  }

  const handleGoToLogin = (): void => {
    if (!allArtifactsSaved) {
      setConfirmLeaveOpen(true)
      return
    }
    navigateToLogin()
  }

  return (
    <section
      aria-labelledby="install-done-title"
      className="rounded-md border border-border bg-surface shadow-card"
    >
      <div className="space-y-2 border-b border-border px-6 py-6 sm:px-8 sm:py-7">
        <div className="flex items-center gap-2.5 text-success">
          <CheckCircle2 className="h-5 w-5 shrink-0" aria-hidden="true" />
          <h1
            id="install-done-title"
            className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl"
          >
            {t('install.done.title')}
          </h1>
        </div>
        <p className="max-w-2xl text-sm leading-relaxed text-text-muted">
          {t('install.done.body')}
        </p>
      </div>

      <div className="space-y-6 px-6 py-6 sm:px-8 sm:py-7">
        <div className="space-y-3">
          <h2 className="text-sm font-medium text-foreground">{t('install.done.account')}</h2>
          <dl className="divide-y divide-border border-y border-border text-sm">
            <div className="grid grid-cols-1 gap-1 py-2.5 sm:grid-cols-3 sm:gap-4">
              <dt className="text-text-muted">{t('install.review.adminEmail')}</dt>
              <dd className="font-medium text-foreground sm:col-span-2">{result.admin.email}</dd>
            </div>
            <div className="grid grid-cols-1 gap-1 py-2.5 sm:grid-cols-3 sm:gap-4">
              <dt className="text-text-muted">{t('install.review.username')}</dt>
              <dd className="font-mono font-medium text-foreground sm:col-span-2">
                {result.admin.username}
              </dd>
            </div>
          </dl>
        </div>

        {/* One-time cluster artifacts (load_balancer / kubernetes) */}
        {artifacts !== undefined && files.length > 0 ? (
          <div className="space-y-4 border-t border-border pt-6">
            <div className="space-y-1">
              <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
                {t('install.done.artifactsTitle')}
              </h2>
              <div className="flex items-start gap-3 border-s-2 border-warning bg-warning-soft px-4 py-3 text-xs leading-relaxed text-warning-foreground">
                <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <div className="space-y-1">
                  <p>{t('install.done.artifactsWarning')}</p>
                  {artifacts.profile === 'kubernetes' && !artifacts.config_written && (
                    <p>{t('install.done.k8sReadOnlyNote')}</p>
                  )}
                </div>
              </div>
            </div>

            <ul className="divide-y divide-border rounded-md border border-border">
              {files.map((artifact) => {
                const isExpanded = expandedFiles.has(artifact.filename)
                const isSaved = savedFiles.has(artifact.filename)
                const isCopied = copiedFile === artifact.filename
                return (
                  <li key={artifact.filename} className="space-y-3 p-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="flex flex-wrap items-center gap-2.5">
                        <FileCode2 className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
                        <span className="font-mono text-sm font-medium text-foreground">
                          {artifact.filename}
                        </span>
                        <StatusIndicator
                          label={
                            artifact.contains_secrets
                              ? t('install.done.containsSecrets')
                              : t('install.done.nonSensitive')
                          }
                          tone={artifact.contains_secrets ? 'warning' : 'neutral'}
                          variant="quiet"
                        />
                        {isSaved && (
                          <StatusIndicator
                            label={t('install.done.downloaded')}
                            tone="success"
                            variant="quiet"
                          />
                        )}
                      </div>

                      <div className="flex flex-wrap items-center gap-2">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => togglePreview(artifact.filename)}
                        >
                          {isExpanded ? (
                            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {isExpanded
                              ? t('install.done.hidePreview')
                              : t('install.done.showPreview')}
                          </span>
                        </Button>
                        <Button
                          type="button"
                          variant="secondary"
                          size="sm"
                          onClick={() => void handleCopy(artifact)}
                        >
                          {isCopied ? (
                            <Check className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {isCopied ? t('install.done.copied') : t('install.done.copy')}
                          </span>
                        </Button>
                        <Button
                          type="button"
                          variant="primary"
                          size="sm"
                          onClick={() => handleDownload(artifact)}
                        >
                          <Download className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('install.done.download')}</span>
                        </Button>
                      </div>
                    </div>

                    {isExpanded && (
                      <pre className="max-h-72 overflow-auto rounded-sm border border-border bg-surface-muted/50 p-3.5 font-mono text-xs leading-relaxed text-foreground">
                        <code>{artifact.content}</code>
                      </pre>
                    )}
                  </li>
                )
              })}
            </ul>

            <div className="space-y-1 border-s-2 border-primary bg-surface-muted/40 px-4 py-3 text-xs leading-relaxed text-text-muted">
              <p className="font-medium text-foreground">{t('install.done.nextStepsTitle')}</p>
              <p>
                {artifacts.profile === 'kubernetes'
                  ? t('install.done.nextStepsKubernetes')
                  : t('install.done.nextStepsLoadBalancer')}
              </p>
            </div>
          </div>
        ) : (
          <div className="flex items-start gap-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-xs leading-relaxed text-warning-foreground">
            <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <p>{t('install.done.backupNote')}</p>
          </div>
        )}
      </div>

      <div className="flex items-center justify-end border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="primary" onClick={handleGoToLogin}>
          {t('install.done.signIn')}
        </Button>
      </div>

      <Dialog
        open={confirmLeaveOpen}
        size="sm"
        title={t('install.done.leaveDialogTitle')}
        description={t('install.done.leaveDialogDesc')}
        onClose={() => setConfirmLeaveOpen(false)}
        footer={
          <>
            <Button
              type="button"
              variant="primary"
              onClick={() => setConfirmLeaveOpen(false)}
            >
              {t('install.done.leaveDialogStay')}
            </Button>
            <Button type="button" variant="ghost-danger" onClick={navigateToLogin}>
              {t('install.done.leaveDialogProceed')}
            </Button>
          </>
        }
      >
        <p className="text-xs leading-relaxed text-text-muted">
          {t('install.done.artifactsWarning')}
        </p>
      </Dialog>
    </section>
  )
}
