import { useMemo } from 'react'
import { useAuthStore } from '../../core/auth/index.ts'
import { useEditMode } from '../../core/editmode/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import { HomepageRenderer } from '../homepage/components/HomepageRenderer.tsx'
import { usePortalHomepageQuery } from '../homepage/hooks/usePortalHomepageQuery.ts'
import { DefaultHomepage } from './components/DefaultHomepage.tsx'
import { HomepageEditBar } from './components/HomepageEditBar.tsx'
import { PortalFooter } from './components/PortalFooter.tsx'
import type { LandingContext } from './components/landingContext.ts'

/** Holds the place of the first section, so that neither page flashes up for the other. */
function LandingSkeleton() {
  const { t } = useI18n()
  return (
    <div role="status" className="mx-auto w-full max-w-6xl space-y-5 px-5 py-14 sm:px-8 sm:py-20">
      <div className="h-10 w-full max-w-xl animate-pulse rounded-sm bg-surface-muted" />
      <div className="h-10 w-3/4 max-w-md animate-pulse rounded-sm bg-surface-muted" />
      <div className="h-5 w-full max-w-lg animate-pulse rounded-sm bg-surface-muted" />
      <span className="sr-only">{t('homepage.loading')}</span>
    </div>
  )
}

/**
 * The public home page: the published layout, or the built-in page while there
 * is none or it cannot be loaded. Nothing of the builder is part of it.
 */
export function LandingPage() {
  const isAuthenticated = useAuthStore((state) => state.status === 'authenticated')
  const { mode } = useTheme()
  const { effectiveEditMode } = useEditMode()
  const homepageQuery = usePortalHomepageQuery()

  const context = useMemo<LandingContext>(
    () => ({
      page: 'portal-landing',
      isAuthenticated,
      themeMode: mode,
      editMode: effectiveEditMode,
    }),
    [effectiveEditMode, isAuthenticated, mode],
  )

  const homepage = homepageQuery.data
  const layout = homepage?.is_custom === true ? homepage.layout : null

  return (
    <div className="flex flex-1 flex-col bg-bg text-foreground">
      {effectiveEditMode && <HomepageEditBar context={context} />}

      {homepageQuery.isPending ? (
        <LandingSkeleton />
      ) : layout === null ? (
        <DefaultHomepage context={context} />
      ) : (
        <HomepageRenderer layout={layout} stats={homepage?.stats} />
      )}

      <ExtensionSlot
        name="portal.landing.sections"
        context={context}
        className="mx-auto w-full max-w-6xl border-t border-border px-5 py-14 sm:px-8 sm:py-16"
      />

      <PortalFooter />
    </div>
  )
}
