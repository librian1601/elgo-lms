import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Monitor, PanelRightOpen, RotateCcw, Smartphone } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Breadcrumbs } from '../../../components/layout/Breadcrumbs.tsx'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import {
  Button,
  Dialog,
  StatusIndicator,
  buttonClassName,
  cn,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { resolveAdminTrail } from '../../admin/navigation/adminNav.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { HOMEPAGE_BUILDER_ROUTE } from '../../portal/utils/routes.ts'
import { homepageKeys } from '../hooks/usePortalHomepageQuery.ts'
import type { HomepageLayout, SectionLayout, WidgetType } from '../types.ts'
import { getAdminHomepage, publishHomepage, resetHomepage, saveHomepageDraft } from './api.ts'
import { BuilderCanvas } from './BuilderCanvas.tsx'
import { BuilderPanel } from './BuilderPanel.tsx'
import type { PanelTab } from './BuilderPanel.tsx'
import {
  addSection,
  addWidget,
  columnIdOf,
  createSection,
  findSection,
  findWidget,
  layoutFingerprint,
  placeOfColumn,
  problemsByElement,
  remainingProblems,
} from './layoutEdits.ts'
import type { FieldProblems } from './layoutEdits.ts'
import { firstColumnOf } from './names.ts'
import type { AdminHomepage } from './types.ts'
import { createWidget } from './widgetCatalog.ts'

const NO_PROBLEMS: ReadonlyMap<string, FieldProblems> = new Map()

/** What the builder starts from, and what it compares with. */
function storedLayout(homepage: AdminHomepage): HomepageLayout {
  return homepage.draft_layout ?? homepage.published_layout ?? homepage.default_layout
}

function builderStatus(
  homepage: AdminHomepage,
  isDirty: boolean,
): { readonly labelKey: TranslationKey; readonly tone: StatusTone } {
  if (isDirty) {
    return { labelKey: 'homepage.builder.statusUnsaved', tone: 'warning' }
  }
  if (homepage.draft_layout !== null) {
    return { labelKey: 'homepage.builder.statusDraft', tone: 'neutral' }
  }
  return homepage.published_layout !== null
    ? { labelKey: 'homepage.builder.statusPublished', tone: 'success' }
    : { labelKey: 'homepage.builder.statusDefault', tone: 'neutral' }
}

type PreviewWidth = 'desktop' | 'mobile'

const PREVIEWS = [
  { id: 'desktop', labelKey: 'homepage.builder.previewDesktop', icon: Monitor },
  { id: 'mobile', labelKey: 'homepage.builder.previewMobile', icon: Smartphone },
] as const

/** What the last request came to. */
type Outcome =
  | { readonly kind: 'done'; readonly messageKey: TranslationKey }
  | { readonly kind: 'conflict' }
  | { readonly kind: 'failed'; readonly message: string }

interface BuilderProps {
  readonly initial: AdminHomepage
  readonly onReload: () => void
}

function Builder({ initial, onReload }: BuilderProps) {
  const { t, locale } = useI18n()
  const queryClient = useQueryClient()
  const [homepage, setHomepage] = useState(initial)
  const [layout, setLayout] = useState(() => storedLayout(initial))
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [chosenColumnId, setChosenColumnId] = useState<string | null>(null)
  const [tab, setTab] = useState<PanelTab>('add')
  const [isPanelOpen, setPanelOpen] = useState(false)
  const [preview, setPreview] = useState<PreviewWidth>('desktop')
  const [isResetting, setResetting] = useState(false)
  const [problems, setProblems] = useState(NO_PROBLEMS)
  const [outcome, setOutcome] = useState<Outcome | null>(null)
  /** What was deleted last, until the next change. */
  const [removed, setRemoved] = useState<{
    readonly name: string
    readonly before: HomepageLayout
  } | null>(null)
  const panel = useRef<HTMLElement>(null)
  const undo = useRef<HTMLDivElement>(null)

  const stored = useMemo(() => layoutFingerprint(storedLayout(homepage)), [homepage])
  const isDirty = useMemo(() => layoutFingerprint(layout) !== stored, [layout, stored])
  const guard = useUnsavedChangesGuard(isDirty)

  const activeColumnId =
    chosenColumnId !== null && placeOfColumn(layout, chosenColumnId) !== null
      ? chosenColumnId
      : firstColumnOf(layout, selectedId)

  // ---- changes

  const change = useCallback(
    (next: HomepageLayout, removedName?: string) => {
      if (next === layout) {
        return
      }
      setLayout(next)
      setOutcome(null)
      setRemoved(removedName === undefined ? null : { name: removedName, before: layout })
    },
    [layout],
  )

  /** A changed field may be right by now; the server tells with the next request. */
  const changeSelected = (next: HomepageLayout, removedName?: string) => {
    const refused = selectedId === null ? undefined : problems.get(selectedId)
    if (selectedId !== null && refused !== undefined) {
      const left = new Map(problems)
      const fields = (of: HomepageLayout) =>
        findWidget(of, selectedId)?.props ?? findSection(of, selectedId)
      const remaining = remainingProblems(refused, fields(layout), fields(next))
      if (Object.keys(remaining).length > 0) {
        left.set(selectedId, remaining)
      } else {
        left.delete(selectedId)
      }
      setProblems(left)
    }
    change(next, removedName)
  }

  const openPanel = (next: PanelTab) => {
    setTab(next)
    setPanelOpen(true)
    // What had the focus may be gone or far away.
    window.requestAnimationFrame(() => panel.current?.focus({ preventScroll: true }))
  }

  const select = (id: string) => {
    setSelectedId(id)
    const place = layout.sections.findIndex(
      (section) =>
        section.id === id ||
        section.columns.some(({ widgets }) => widgets.some((widget) => widget.id === id)),
    )
    const section = layout.sections[place]
    if (section !== undefined) {
      const column = section.columns.findIndex(({ widgets }) =>
        widgets.some((widget) => widget.id === id),
      )
      setChosenColumnId(columnIdOf(section.id, Math.max(column, 0)))
    }
    setTab('properties')
    setPanelOpen(true)
  }

  const addSectionOf = (kind: SectionLayout) => {
    const section = createSection(kind)
    change(addSection(layout, section))
    setSelectedId(section.id)
    setChosenColumnId(columnIdOf(section.id, 0))
    openPanel('add')
  }

  const addWidgetOf = (type: WidgetType) => {
    if (activeColumnId === null) {
      return
    }
    const widget = createWidget(type, t)
    change(addWidget(layout, activeColumnId, widget))
    setSelectedId(widget.id)
    setChosenColumnId(activeColumnId)
    openPanel('properties')
  }

  // The button that deleted something is gone with it.
  useEffect(() => {
    if (removed !== null) {
      undo.current?.querySelector('button')?.focus({ preventScroll: true })
    }
  }, [removed])

  // Shows what was added or refused, which may be out of view.
  const revealed = useRef<string | null>(null)
  useEffect(() => {
    if (selectedId === null || revealed.current === selectedId) {
      return
    }
    revealed.current = selectedId
    document
      .getElementById(`builder-${selectedId}`)
      ?.scrollIntoView({ block: 'nearest', behavior: 'auto' })
  }, [selectedId])

  // ---- requests

  const accept = (saved: AdminHomepage, sent: HomepageLayout | null, messageKey: TranslationKey) => {
    setHomepage(saved)
    // The server trims and cleans texts. Changes made meanwhile are kept.
    setLayout((now) => (sent === null || now === sent ? storedLayout(saved) : now))
    setProblems(NO_PROBLEMS)
    setRemoved(null)
    setOutcome({ kind: 'done', messageKey })
  }

  const refuse = (error: unknown, sent: HomepageLayout) => {
    if (error instanceof ApiError && error.code === 'homepage_changed') {
      setOutcome({ kind: 'conflict' })
      return
    }
    const { message, fields } = toFormError(error, {}, {}, locale)
    const found = problemsByElement(sent, fields)
    setProblems(found)
    const [first] = found.keys()
    if (first !== undefined) {
      setSelectedId(first)
      setTab('properties')
      setPanelOpen(true)
    }
    setOutcome({
      kind: 'failed',
      message:
        first !== undefined
          ? t('homepage.builder.invalid')
          : fields['sections'] !== undefined
            ? t('homepage.builder.emptyLayout')
            : message,
    })
  }

  const save = useMutation({
    mutationFn: (sent: HomepageLayout) =>
      saveHomepageDraft({ layout: sent, version: homepage.version }),
    onSuccess: (saved, sent) => accept(saved, sent, 'homepage.builder.draftSaved'),
    onError: refuse,
  })

  const publish = useMutation({
    mutationFn: (sent: HomepageLayout) =>
      publishHomepage({ version: homepage.version, ...(isDirty ? { layout: sent } : {}) }),
    onSuccess: (saved, sent) => {
      accept(saved, sent, 'homepage.builder.published')
      void queryClient.invalidateQueries({ queryKey: homepageKeys.public })
    },
    onError: refuse,
  })

  const reset = useMutation({
    mutationFn: resetHomepage,
    onSuccess: (saved) => {
      accept(saved, null, 'homepage.builder.restored')
      setSelectedId(null)
      setChosenColumnId(null)
      setResetting(false)
      void queryClient.invalidateQueries({ queryKey: homepageKeys.public })
    },
    onError: (error) => {
      setResetting(false)
      refuse(error, layout)
    },
  })

  const isPending = save.isPending || publish.isPending || reset.isPending
  const hasOwn = homepage.draft_layout !== null || homepage.published_layout !== null
  const status = builderStatus(homepage, isDirty)
  const trail = resolveAdminTrail(HOMEPAGE_BUILDER_ROUTE)
  const crumbs = trail?.crumbs ?? []

  return (
    <div className="flex w-full flex-1 flex-col">
      <div className="space-y-3 border-b border-border bg-surface px-5 pt-5 pb-4 sm:px-8">
        <Breadcrumbs
          items={crumbs.map((crumb, index) =>
            index === crumbs.length - 1
              ? { label: t(crumb.labelKey) }
              : { label: t(crumb.labelKey), to: crumb.path },
          )}
        />
        <div className="flex flex-wrap items-baseline justify-between gap-3">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground">
            {t('admin.navHomepageBuilder')}
          </h1>
          <Link to="/" className={buttonClassName('ghost', 'sm')}>
            {t('homepage.builder.viewHomepage')}
          </Link>
        </div>
      </div>

      <div
        role="group"
        aria-label={t('homepage.builder.toolbar')}
        className="z-30 flex min-h-16 flex-wrap items-center gap-x-4 gap-y-2 border-b border-border bg-surface px-5 py-3 sm:px-8 lg:sticky lg:top-16"
      >
        <div
          role="group"
          aria-label={t('homepage.builder.previewGroup')}
          className="flex rounded-sm border border-border"
        >
          {PREVIEWS.map(({ id, labelKey, icon: Icon }) => (
            <button
              key={id}
              type="button"
              aria-pressed={preview === id}
              onClick={() => setPreview(id)}
              className={cn(
                'inline-flex h-8 cursor-pointer items-center gap-1.5 px-2.5 text-xs font-medium transition-colors first:rounded-s-sm last:rounded-e-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                preview === id
                  ? 'bg-accent-soft text-accent-foreground'
                  : 'text-text-muted hover:text-foreground',
              )}
            >
              <Icon className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t(labelKey)}</span>
            </button>
          ))}
        </div>
        <div role="status">
          <StatusIndicator label={t(status.labelKey)} tone={status.tone} />
        </div>
        <div className="ms-auto flex flex-wrap items-center gap-2">
          <Button
            variant="ghost"
            size="sm"
            disabled={isPending || (!hasOwn && !isDirty)}
            onClick={() => setResetting(true)}
          >
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('homepage.builder.reset')}</span>
          </Button>
          <Button size="sm" disabled={isPending || !isDirty} onClick={() => save.mutate(layout)}>
            {save.isPending ? t('common.saving') : t('homepage.builder.saveDraft')}
          </Button>
          <Button
            variant="primary"
            size="sm"
            disabled={isPending || (!isDirty && homepage.draft_layout === null)}
            onClick={() => publish.mutate(layout)}
          >
            {publish.isPending
              ? t('homepage.builder.publishing')
              : t('homepage.builder.publish')}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={isPanelOpen}
            onClick={() => (isPanelOpen ? setPanelOpen(false) : openPanel(tab))}
            className="lg:hidden"
          >
            <PanelRightOpen className="h-4 w-4" aria-hidden="true" />
            <span>{t('homepage.builder.openPanel')}</span>
          </Button>
        </div>
      </div>

      <div className="flex min-h-0 flex-1 items-stretch">
        <div className="min-w-0 flex-1 bg-surface-muted px-3 py-5 sm:px-6">
          {/* Kept in view: the page may be scrolled far down. */}
          <div className="sticky top-20 z-30 lg:top-36">
            {outcome?.kind === 'failed' && (
              <div className="mb-4">
                <ErrorNotice message={outcome.message} onDismiss={() => setOutcome(null)} />
              </div>
            )}
            {outcome?.kind === 'conflict' && (
              <div
                role="alert"
                className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
              >
                <span className="min-w-0">{t('homepage.builder.conflict')}</span>
                <Button size="sm" onClick={onReload}>
                  {t('homepage.builder.reload')}
                </Button>
              </div>
            )}
            {/* Always there, so that what appears in it is read out. */}
            <div role="status">
              {outcome?.kind === 'done' && (
                <p className="mb-4 rounded-sm border border-success bg-success-soft px-4 py-3 text-sm text-success-foreground">
                  {t(outcome.messageKey)}
                </p>
              )}
              {removed !== null && (
                <div
                  ref={undo}
                  className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-sm border border-border bg-surface px-4 py-2.5 text-sm text-foreground"
                >
                  <span className="min-w-0 wrap-anywhere">
                    {t('homepage.builder.removed', { name: removed.name })}
                  </span>
                  <Button size="sm" onClick={() => change(removed.before)}>
                    {t('homepage.builder.undo')}
                  </Button>
                </div>
              )}
            </div>
          </div>

          <div
            data-preview={preview}
            className={cn(
              '@container/page mx-auto w-full border border-border bg-bg',
              preview === 'mobile' && 'max-w-[24.375rem]',
            )}
          >
            <BuilderCanvas
              layout={layout}
              stats={homepage.stats}
              problems={problems}
              selectedId={selectedId}
              activeColumnId={activeColumnId}
              onChange={change}
              onSelect={select}
              onAddSection={addSectionOf}
              onAddTo={(columnId) => {
                setChosenColumnId(columnId)
                openPanel('add')
              }}
            />
          </div>
        </div>

        <BuilderPanel
          ref={panel}
          layout={layout}
          problems={problems}
          tab={tab}
          onTab={setTab}
          selectedId={selectedId}
          activeColumnId={activeColumnId}
          onAddWidget={addWidgetOf}
          onChange={changeSelected}
          open={isPanelOpen}
          onClose={() => setPanelOpen(false)}
        />
      </div>

      <Dialog
        open={isResetting}
        onClose={() => setResetting(false)}
        title={t('homepage.builder.resetTitle')}
        size="sm"
        preventClose={reset.isPending}
        footer={
          <>
            <Button disabled={reset.isPending} onClick={() => setResetting(false)}>
              {t('common.cancel')}
            </Button>
            <Button variant="danger" disabled={reset.isPending} onClick={() => reset.mutate()}>
              {reset.isPending ? t('homepage.builder.resetting') : t('homepage.builder.reset')}
            </Button>
          </>
        }
      >
        <p className="text-sm text-foreground">{t('homepage.builder.resetBody')}</p>
      </Dialog>
      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </div>
  )
}

/** Arranges the home page. Loaded on demand: it brings @dnd-kit along. */
export function HomepageBuilderPage() {
  const { t, locale } = useI18n()
  // Counts the reloads: each starts the builder anew with what is stored.
  const [generation, setGeneration] = useState(0)
  const query = useQuery({
    queryKey: homepageKeys.admin,
    queryFn: ({ signal }) => getAdminHomepage(signal),
    // The builder holds its own copy, so it must not start from an old one, and
    // needs no new one while it is open.
    gcTime: 0,
    staleTime: Infinity,
  })

  const reload = async (): Promise<void> => {
    const { isSuccess } = await query.refetch()
    if (isSuccess) {
      setGeneration((count) => count + 1)
    }
  }

  if (query.isPending) {
    return (
      <p role="status" className="px-5 py-10 text-sm text-text-muted sm:px-8">
        {t('homepage.builder.loading')}
      </p>
    )
  }
  if (query.data === undefined) {
    return (
      <div className="px-5 py-10 sm:px-8">
        <ErrorNotice
          message={`${t('homepage.builder.loadError')} ${toFormError(query.error, {}, {}, locale).message}`}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }
  return <Builder key={generation} initial={query.data} onReload={() => void reload()} />
}
