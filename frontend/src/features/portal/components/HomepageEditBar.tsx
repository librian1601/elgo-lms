import { Globe, LayoutTemplate, Megaphone, Palette, Pencil } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { GENERAL_LANGUAGE_ROUTE, THEME_ROUTE } from '../../admin/utils/routes.ts'
import { ADMIN_PORTAL_ROUTE, HOMEPAGE_BUILDER_ROUTE } from '../utils/routes.ts'
import type { LandingContext } from './landingContext.ts'

/**
 * What an editor finds above the home page in Edit Mode. The builder is only
 * linked: none of it is part of this page.
 */
export function HomepageEditBar({ context }: { readonly context: LandingContext }) {
  const { t } = useI18n()
  const canManage = useHasCapability('system:manage')

  return (
    <div
      role="region"
      aria-label={t('home.editModeTitle')}
      className="border-b border-border bg-accent-soft"
    >
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3 sm:px-8">
        <div className="flex min-w-0 items-center gap-2.5 text-accent-foreground">
          <Pencil className="h-4 w-4 shrink-0" aria-hidden="true" />
          <div className="min-w-0">
            <p className="text-sm font-semibold">{t('home.editModeTitle')}</p>
            <p className="text-xs">{t('home.editModeSubtitle')}</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canManage && (
            <Link to={HOMEPAGE_BUILDER_ROUTE} className={buttonClassName('primary', 'sm')}>
              <LayoutTemplate className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('home.editModeBuilderShortcut')}</span>
            </Link>
          )}
          <Link to={ADMIN_PORTAL_ROUTE} className={buttonClassName('secondary', 'sm')}>
            <Megaphone className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('home.editModePortalShortcut')}</span>
          </Link>
          <Link to={THEME_ROUTE} className={buttonClassName('secondary', 'sm')}>
            <Palette className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('home.editModeThemeShortcut')}</span>
          </Link>
          <Link to={GENERAL_LANGUAGE_ROUTE} className={buttonClassName('secondary', 'sm')}>
            <Globe className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('home.editModeSiteShortcut')}</span>
          </Link>
          <ExtensionSlot name="portal.landing.editActions" context={context} />
        </div>
      </div>
    </div>
  )
}
