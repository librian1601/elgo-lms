import { lazy, Suspense } from 'react'
import { Link, useSearchParams } from 'react-router'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useMyCourseCertificateQuery } from '../hooks/useCertificateQueries.ts'
import { IssuedCertificatesPanel } from './IssuedCertificatesPanel.tsx'
import { LearnerCertificatePanel } from './LearnerCertificatePanel.tsx'

// A chunk of its own: only whoever designs the certificate loads the canvas.
const CertificateTemplateEditor = lazy(async () => {
  const module = await import('./CertificateTemplateEditor.tsx')
  return { default: module.CertificateTemplateEditor }
})

const ISSUED_LINK = '?tab=certificates'
const TEMPLATE_LINK = '?tab=certificates&view=template'

export interface CertificatesPanelProps {
  readonly courseId: string
  readonly courseTitle: string
  /** Whether the viewer issues and revokes certificates; learners see their own. */
  readonly canManage: boolean
  readonly canEditTemplate: boolean
  readonly canViewCompletion: boolean
  readonly completionEnabled: boolean
}

function StaffCertificates({
  courseId,
  courseTitle,
  canEditTemplate,
  canViewCompletion,
  completionEnabled,
}: Omit<CertificatesPanelProps, 'canManage'>) {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const status = useMyCourseCertificateQuery(courseId, true)
  const showTemplate = canEditTemplate && params.get('view') === 'template'
  const itemClass =
    'shrink-0 rounded-sm px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
  const views = [
    { to: ISSUED_LINK, label: t('certificates.views.issued'), active: !showTemplate },
    { to: TEMPLATE_LINK, label: t('certificates.views.template'), active: showTemplate },
  ]

  return (
    <div className="space-y-5">
      {canEditTemplate && (
        <nav
          aria-label={t('certificates.views.aria')}
          className="flex flex-wrap items-center gap-1 rounded-md border border-border bg-surface-muted p-1"
        >
          {views.map((view) => (
            <Link
              key={view.to}
              to={view.to}
              replace
              aria-current={view.active ? 'page' : undefined}
              className={cn(
                itemClass,
                view.active
                  ? 'bg-surface text-foreground shadow-card'
                  : 'text-text-muted hover:text-foreground',
              )}
            >
              {view.label}
            </Link>
          ))}
        </nav>
      )}
      {showTemplate ? (
        <Suspense
          fallback={
            <p className="text-sm text-text-muted">{t('certificates.editor.loading')}</p>
          }
        >
          <CertificateTemplateEditor
            courseId={courseId}
            courseTitle={courseTitle}
            completionEnabled={completionEnabled}
          />
        </Suspense>
      ) : (
        <IssuedCertificatesPanel
          courseId={courseId}
          enabled={status.data?.enabled}
          canEditTemplate={canEditTemplate}
          canViewCompletion={canViewCompletion}
          templateLink={TEMPLATE_LINK}
        />
      )}
    </div>
  )
}

/** The Certificates tab of a course. */
export function CertificatesPanel({ canManage, ...staff }: CertificatesPanelProps) {
  return canManage ? (
    <StaffCertificates {...staff} />
  ) : (
    <LearnerCertificatePanel courseId={staff.courseId} />
  )
}
