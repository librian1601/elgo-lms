import { ArrowLeft, Info, Plus, Search, Star, X } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { useNavigate } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, Dialog, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import {
  useActivityModulesQuery,
  useToggleActivityModuleStarMutation,
} from '../hooks/useActivityQueries.ts'
import {
  filterChooserModules,
  resolveChooserModules,
} from './chooserLogic.ts'
import type { ActivityModuleKey, ChooserTab, ResolvedChooserModule } from './chooserLogic.ts'
import { MODULE_ICONS, MODULE_TONE_CLASSES } from './registry.ts'

export interface ActivityChooserModalProps {
  readonly open: boolean
  readonly onClose: () => void
  readonly courseId: string
  readonly sectionId: string
  readonly sectionTitle: string
  readonly canManageActivities: boolean
  readonly canManageQuizzes: boolean
}

const CHOOSER_TABS: readonly {
  readonly id: ChooserTab
  readonly labelKey: TranslationKey
}[] = [
  { id: 'all', labelKey: 'activity.chooser.tabAll' },
  { id: 'activity', labelKey: 'activity.chooser.tabActivities' },
  { id: 'resource', labelKey: 'activity.chooser.tabResources' },
  { id: 'starred', labelKey: 'activity.chooser.tabStarred' },
]

/**
 * Activity & Resource Chooser modal driven by GET /api/v1/activity-modules and
 * the frontend Activity Registry. Supports tabs, instant search, per-user star
 * favorites (optimistic update + rollback), and an inline Info (ⓘ) detail view.
 */
export function ActivityChooserModal({
  open,
  onClose,
  courseId,
  sectionId,
  sectionTitle,
  canManageActivities,
  canManageQuizzes,
}: ActivityChooserModalProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const returnTo = useReturnToState()
  const modulesQuery = useActivityModulesQuery(open)
  const starMutation = useToggleActivityModuleStarMutation()

  const [tab, setTab] = useState<ChooserTab>('all')
  const [query, setQuery] = useState('')
  const [inspectingType, setInspectingType] = useState<ActivityModuleKey | null>(null)
  const [starError, setStarError] = useState<string | null>(null)
  const tabRefs = useRef<Partial<Record<ChooserTab, HTMLButtonElement | null>>>({})
  const baseId = useId()
  const tabId = (id: ChooserTab) => `${baseId}-tab-${id}`

  const modules = useMemo(
    () =>
      resolveChooserModules(modulesQuery.data?.items ?? [], {
        courseId,
        sectionId,
        canManageActivities,
        canManageQuizzes,
      }),
    [modulesQuery.data?.items, courseId, sectionId, canManageActivities, canManageQuizzes],
  )

  const starredCount = useMemo(
    () => modules.filter((mod) => mod.starred).length,
    [modules],
  )

  const filtered = useMemo(
    () =>
      filterChooserModules(modules, {
        tab,
        query,
        getSearchText: (mod) =>
          `${t(mod.nameKey)} ${t(mod.summaryKey)} ${t(mod.infoKey)} ${t(mod.tipsKey)} ${mod.type}`,
      }),
    [modules, tab, query, t],
  )

  const inspecting = useMemo(
    () =>
      inspectingType === null
        ? null
        : (modules.find((mod) => mod.type === inspectingType) ?? null),
    [inspectingType, modules],
  )

  const handleSelect = (mod: ResolvedChooserModule) => {
    onClose()
    void navigate(mod.createRoute, { state: returnTo })
  }

  const handleToggleStar = (mod: ResolvedChooserModule) => {
    setStarError(null)
    starMutation.mutate(
      { moduleType: mod.type, starred: !mod.starred },
      {
        onError: () => {
          setStarError(t('activity.chooser.starError'))
        },
      },
    )
  }

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    let nextIndex: number | null = null
    if (event.key === 'ArrowRight') {
      nextIndex = (index + 1) % CHOOSER_TABS.length
    } else if (event.key === 'ArrowLeft') {
      nextIndex = (index - 1 + CHOOSER_TABS.length) % CHOOSER_TABS.length
    } else if (event.key === 'Home') {
      nextIndex = 0
    } else if (event.key === 'End') {
      nextIndex = CHOOSER_TABS.length - 1
    }
    if (nextIndex === null) {
      return
    }
    const target = CHOOSER_TABS[nextIndex]
    if (target === undefined) {
      return
    }
    event.preventDefault()
    setTab(target.id)
    tabRefs.current[target.id]?.focus()
  }

  const footer =
    inspecting !== null ? (
      <>
        <Button variant="ghost" onClick={() => setInspectingType(null)}>
          <ArrowLeft className="h-4 w-4 rtl:rotate-180" aria-hidden="true" />
          <span>{t('activity.chooser.infoBack')}</span>
        </Button>
        <Button variant="primary" onClick={() => handleSelect(inspecting)}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('activity.chooser.infoAdd', { name: t(inspecting.nameKey) })}</span>
        </Button>
      </>
    ) : undefined

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={t('activity.chooser.title')}
      description={t('activity.chooser.desc', { section: sectionTitle })}
      size="lg"
      footer={footer}
    >
      {inspecting !== null ? (
        <ModuleInfoPanel
          module={inspecting}
          starError={starError}
          onToggleStar={handleToggleStar}
        />
      ) : (
        <div className="space-y-4">
          {/* Quick search */}
          <div className="relative">
            <label htmlFor="activity-chooser-search" className="sr-only">
              {t('activity.chooser.searchLabel')}
            </label>
            <Search
              className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
              aria-hidden="true"
            />
            <input
              id="activity-chooser-search"
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder={t('activity.chooser.searchPlaceholder')}
              autoComplete="off"
              className="block w-full rounded-sm border border-border bg-surface py-2 ps-9 pe-9 text-sm text-foreground placeholder:text-text-muted focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25"
            />
            {query !== '' && (
              <button
                type="button"
                aria-label={t('activity.chooser.clearSearch')}
                onClick={() => setQuery('')}
                className="absolute end-2 top-1/2 inline-flex h-6 w-6 -translate-y-1/2 cursor-pointer items-center justify-center rounded-sm text-text-muted hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
              >
                <X className="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            )}
          </div>

          {/* Filter tabs */}
          <div
            role="tablist"
            aria-label={t('activity.chooser.tabsAria')}
            className="flex flex-wrap items-center gap-1 border-b border-border pb-2"
          >
            {CHOOSER_TABS.map((item, index) => {
              const selected = tab === item.id
              return (
                <button
                  key={item.id}
                  id={tabId(item.id)}
                  ref={(node) => {
                    tabRefs.current[item.id] = node
                  }}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  aria-controls={`${baseId}-panel`}
                  tabIndex={selected ? 0 : -1}
                  onClick={() => setTab(item.id)}
                  onKeyDown={(event) => handleTabKeyDown(event, index)}
                  className={cn(
                    'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    selected
                      ? 'bg-primary text-primary-foreground'
                      : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
                  )}
                >
                  {item.id === 'starred' && (
                    <Star
                      className={cn('h-3.5 w-3.5', selected && 'fill-current')}
                      aria-hidden="true"
                    />
                  )}
                  <span>{t(item.labelKey)}</span>
                  {item.id === 'starred' && starredCount > 0 && (
                    <span className="font-mono text-xs tabular-nums opacity-85">
                      ({starredCount})
                    </span>
                  )}
                </button>
              )
            })}
          </div>

          {starError !== null && (
            <p
              role="alert"
              className="rounded-sm border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger-foreground"
            >
              {starError}
            </p>
          )}

          {/* Content states */}
          <div id={`${baseId}-panel`} role="tabpanel" aria-labelledby={tabId(tab)}>
          {modulesQuery.isPending ? (
            <div
              role="status"
              aria-live="polite"
              className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3"
            >
              {Array.from({ length: 8 }, (_, idx) => (
                <div
                  key={idx}
                  className="h-28 animate-pulse rounded-md border border-border bg-surface-muted"
                />
              ))}
              <span className="sr-only">{t('activity.chooser.loading')}</span>
            </div>
          ) : modulesQuery.isError ? (
            <ErrorNotice
              message={toFormError(modulesQuery.error, {}, {}, locale).message}
              onRetry={() => void modulesQuery.refetch()}
            />
          ) : filtered.length === 0 ? (
            <div className="space-y-2 py-8 text-center">
              {query.trim() !== '' ? (
                <>
                  <p className="text-sm text-text-muted">{t('activity.chooser.emptySearch')}</p>
                  <Button variant="ghost" size="sm" onClick={() => setQuery('')}>
                    {t('activity.chooser.clearSearch')}
                  </Button>
                </>
              ) : tab === 'starred' ? (
                <>
                  <p className="text-sm font-medium text-foreground">
                    {t('activity.chooser.emptyStarredTitle')}
                  </p>
                  <p className="mx-auto max-w-sm text-xs text-text-muted">
                    {t('activity.chooser.emptyStarredBody')}
                  </p>
                </>
              ) : (
                <p className="text-sm text-text-muted">{t('activity.chooser.emptyCategory')}</p>
              )}
            </div>
          ) : (
            <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3">
              {filtered.map((mod) => {
                const Icon = MODULE_ICONS[mod.type]
                const name = t(mod.nameKey)
                return (
                  <li
                    key={mod.type}
                    data-module-type={mod.type}
                    className="group relative flex flex-col rounded-md border border-border bg-bg/50 p-3.5 transition-[border-color,background-color] duration-150 hover:border-primary/50 hover:bg-surface-muted/60 motion-reduce:transition-none"
                  >
                    <button
                      type="button"
                      onClick={() => handleSelect(mod)}
                      className="flex flex-1 cursor-pointer flex-col items-start gap-2.5 rounded-sm text-start focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary after:absolute after:inset-0 after:rounded-md"
                    >
                      <span
                        aria-hidden="true"
                        className={cn(
                          'inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-sm',
                          MODULE_TONE_CLASSES[mod.tone],
                        )}
                      >
                        <Icon className="h-5 w-5" />
                      </span>
                      <div className="space-y-1">
                        <span className="block text-sm font-semibold text-foreground group-hover:text-primary">
                          {name}
                        </span>
                        <span className="line-clamp-2 block text-xs leading-relaxed text-text-muted">
                          {t(mod.summaryKey)}
                        </span>
                      </div>
                    </button>

                    <div className="absolute end-2.5 top-2.5 z-10 flex items-center gap-0.5">
                      <button
                        type="button"
                        aria-pressed={mod.starred}
                        aria-label={
                          mod.starred
                            ? t('activity.chooser.unstarAria', { name })
                            : t('activity.chooser.starAria', { name })
                        }
                        onClick={(event) => {
                          event.stopPropagation()
                          handleToggleStar(mod)
                        }}
                        className={cn(
                          'inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary',
                          mod.starred ? 'text-accent' : 'text-text-muted hover:text-foreground',
                        )}
                      >
                        <Star
                          className={cn('h-4 w-4', mod.starred && 'fill-current')}
                          aria-hidden="true"
                        />
                      </button>
                      <button
                        type="button"
                        aria-label={t('activity.chooser.infoAria', { name })}
                        onClick={(event) => {
                          event.stopPropagation()
                          setInspectingType(mod.type)
                        }}
                        className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary"
                      >
                        <Info className="h-4 w-4" aria-hidden="true" />
                      </button>
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
          </div>
        </div>
      )}
    </Dialog>
  )
}

interface ModuleInfoPanelProps {
  readonly module: ResolvedChooserModule
  readonly starError: string | null
  readonly onToggleStar: (mod: ResolvedChooserModule) => void
}

function ModuleInfoPanel({ module: mod, starError, onToggleStar }: ModuleInfoPanelProps) {
  const { t } = useI18n()
  const Icon = MODULE_ICONS[mod.type]
  const name = t(mod.nameKey)
  const categoryLabel =
    mod.category === 'activity'
      ? t('activity.chooser.categoryActivity')
      : t('activity.chooser.categoryResource')

  return (
    <div className="space-y-5">
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-start gap-3.5">
          <span
            aria-hidden="true"
            className={cn(
              'inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-sm',
              MODULE_TONE_CLASSES[mod.tone],
            )}
          >
            <Icon className="h-5 w-5" />
          </span>
          <div className="space-y-0.5">
            <h3 className="font-display text-xl font-medium text-foreground">{name}</h3>
            <p className="text-xs font-medium text-text-muted">{categoryLabel}</p>
          </div>
        </div>

        <button
          type="button"
          aria-pressed={mod.starred}
          aria-label={
            mod.starred
              ? t('activity.chooser.unstarAria', { name })
              : t('activity.chooser.starAria', { name })
          }
          onClick={() => onToggleStar(mod)}
          className={cn(
            'inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-sm border border-border bg-surface transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
            mod.starred ? 'text-accent' : 'text-text-muted hover:text-foreground',
          )}
        >
          <Star className={cn('h-4 w-4', mod.starred && 'fill-current')} aria-hidden="true" />
        </button>
      </div>

      {starError !== null && (
        <p
          role="alert"
          className="rounded-sm border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger-foreground"
        >
          {starError}
        </p>
      )}

      <div className="space-y-1.5 border-t border-border pt-4">
        <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('activity.chooser.infoOverviewHeading')}
        </h4>
        <p className="text-sm leading-relaxed text-foreground">{t(mod.infoKey)}</p>
      </div>

      <div className="space-y-1.5 border-t border-border pt-4">
        <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('activity.chooser.infoTipsHeading')}
        </h4>
        <p className="text-sm leading-relaxed text-text-muted">{t(mod.tipsKey)}</p>
      </div>
    </div>
  )
}
