import { Copy, Trash2, X } from 'lucide-react'
import { useId } from 'react'
import type { ReactNode, Ref } from 'react'
import { Button, Checkbox, RadioGroup, Select, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import type { HomepageLayout, HomepageSection, HomepageWidget, WidgetType } from '../types.ts'
import {
  MAX_WIDGETS,
  SECTION_LAYOUTS,
  SECTION_SURFACES,
  canDuplicateSection,
  changeSectionLayout,
  countWidgets,
  duplicateSection,
  duplicateWidget,
  findSection,
  findWidget,
  removeSection,
  removeWidget,
  updateSection,
  updateWidget,
} from './layoutEdits.ts'
import type { FieldProblems } from './layoutEdits.ts'
import { columnName, sectionName } from './names.ts'
import { WidgetFields } from './WidgetFields.tsx'
import { CUSTOM_WIDGETS, LIVE_WIDGETS, WIDGET_ICONS, widgetName } from './widgetCatalog.ts'

export type PanelTab = 'add' | 'properties'

const NO_PROBLEMS: FieldProblems = {}

// ---- adding widgets

interface PaletteProps {
  readonly layout: HomepageLayout
  readonly activeColumnId: string | null
  readonly onAdd: (type: WidgetType) => void
}

function Palette({ layout, activeColumnId, onAdd }: PaletteProps) {
  const { t } = useI18n()
  const isFull = countWidgets(layout) >= MAX_WIDGETS

  const group = (labelKey: TranslationKey, types: readonly WidgetType[]) => (
    <section aria-label={t(labelKey)} className="space-y-2">
      <h3 className="text-sm font-semibold text-foreground">{t(labelKey)}</h3>
      <ul className="divide-y divide-border border-y border-border">
        {types.map((type) => {
          const Icon = WIDGET_ICONS[type]
          return (
            <li key={type}>
              <button
                type="button"
                disabled={activeColumnId === null || isFull}
                onClick={() => onAdd(type)}
                className="flex w-full cursor-pointer items-start gap-3 px-1 py-2.5 text-start transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50"
              >
                <Icon className="mt-0.5 h-4 w-4 shrink-0 text-accent" aria-hidden="true" />
                <span className="min-w-0">
                  <span className="block text-sm font-medium text-foreground">
                    {t(`homepage.widget.${type}`)}
                  </span>
                  <span className="block text-xs leading-relaxed text-text-muted">
                    {t(`homepage.widget.${type}.desc`)}
                  </span>
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )

  return (
    <div className="space-y-6">
      <p className="text-sm text-text-muted">
        {isFull
          ? t('homepage.builder.widgetLimit', { max: MAX_WIDGETS })
          : activeColumnId === null
            ? t('homepage.builder.paletteNoTarget')
            : t('homepage.builder.paletteTarget', {
                place: columnName(layout, activeColumnId, t),
              })}
      </p>
      {group('homepage.builder.groupLive', LIVE_WIDGETS)}
      {group('homepage.builder.groupCustom', CUSTOM_WIDGETS)}
    </div>
  )
}

// ---- properties

interface SectionFieldsProps {
  readonly section: HomepageSection
  readonly problems: FieldProblems
  readonly onChangeLayout: (kind: HomepageSection['layout']) => void
  readonly onChange: (patch: Partial<Pick<HomepageSection, 'hidden' | 'surface'>>) => void
}

function SectionFields({ section, problems, onChangeLayout, onChange }: SectionFieldsProps) {
  const { t } = useI18n()
  const groupName = useId()
  return (
    <>
      <Select
        label={t('homepage.builder.layoutLabel')}
        hint={t('homepage.builder.layoutHint')}
        value={section.layout}
        error={problems['layout'] ?? problems['columns']}
        options={SECTION_LAYOUTS.map((kind) => ({
          value: kind,
          label: t(`homepage.builder.layout.${kind}`),
        }))}
        onChange={(event) => {
          const kind = SECTION_LAYOUTS.find((name) => name === event.target.value)
          if (kind !== undefined) {
            onChangeLayout(kind)
          }
        }}
      />
      <RadioGroup
        legend={t('homepage.builder.surfaceLabel')}
        name={groupName}
        value={section.surface}
        columns={1}
        options={SECTION_SURFACES.map((surface) => ({
          value: surface,
          label: t(`homepage.builder.surface.${surface}`),
        }))}
        onChange={(surface) => onChange({ surface })}
      />
      <p className="text-xs wrap-anywhere text-text-muted">
        {t('homepage.builder.sectionAnchor', { anchor: `#${section.id}` })}
      </p>
    </>
  )
}

interface InspectorProps {
  readonly title: string
  readonly hidden: boolean
  readonly onToggle: (hidden: boolean) => void
  readonly canDuplicate: boolean
  readonly onDuplicate: () => void
  readonly onRemove: () => void
  readonly children: ReactNode
}

function Inspector({
  title,
  hidden,
  onToggle,
  canDuplicate,
  onDuplicate,
  onRemove,
  children,
}: InspectorProps) {
  const { t } = useI18n()
  return (
    <div className="space-y-5">
      <h3 className="text-base font-semibold wrap-anywhere text-foreground">{title}</h3>
      {children}
      <div className="space-y-4 border-t border-border pt-5">
        <Checkbox
          label={t('homepage.builder.hide')}
          hint={t('homepage.builder.hiddenHint')}
          checked={hidden}
          onChange={(event) => onToggle(event.target.checked)}
        />
        <div className="flex flex-wrap gap-2">
          <Button size="sm" disabled={!canDuplicate} onClick={onDuplicate}>
            <Copy className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('homepage.builder.duplicate')}</span>
          </Button>
          <Button variant="ghost-danger" size="sm" onClick={onRemove}>
            <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('common.delete')}</span>
          </Button>
        </div>
      </div>
    </div>
  )
}

// ---- the panel

export interface BuilderPanelProps {
  readonly ref?: Ref<HTMLElement>
  readonly layout: HomepageLayout
  readonly problems: ReadonlyMap<string, FieldProblems>
  readonly tab: PanelTab
  readonly onTab: (tab: PanelTab) => void
  readonly selectedId: string | null
  readonly activeColumnId: string | null
  readonly onAddWidget: (type: WidgetType) => void
  /** Takes a changed layout. `removed` names what is gone, which can be undone. */
  readonly onChange: (layout: HomepageLayout, removed?: string) => void
  /** Below the wide layout the panel lies over the canvas. */
  readonly open: boolean
  readonly onClose: () => void
}

const TABS = [
  { id: 'add', labelKey: 'homepage.builder.tabAdd' },
  { id: 'properties', labelKey: 'homepage.builder.tabProperties' },
] as const

export function BuilderPanel({
  ref,
  layout,
  problems,
  tab,
  onTab,
  selectedId,
  activeColumnId,
  onAddWidget,
  onChange,
  open,
  onClose,
}: BuilderPanelProps) {
  const { t } = useI18n()
  const section = findSection(layout, selectedId)
  const widget = findWidget(layout, selectedId)
  const problemsOf = (id: string): FieldProblems => problems.get(id) ?? NO_PROBLEMS
  const change = (next: HomepageWidget) => onChange(updateWidget(layout, next))

  return (
    <aside
      ref={ref}
      tabIndex={-1}
      aria-label={t('homepage.builder.panel')}
      className={cn(
        'fixed inset-y-0 end-0 top-16 z-40 w-80 max-w-[90vw] border-s border-border bg-surface shadow-popover focus:outline-none',
        'lg:static lg:z-auto lg:block lg:shrink-0 lg:shadow-none',
        !open && 'hidden',
      )}
    >
      {/* Leaves room for the footer, which would push the tabs out of view. */}
      <div className="flex h-full flex-col lg:sticky lg:top-32 lg:h-[calc(100vh-11rem)]">
        <div className="flex shrink-0 items-center gap-1 border-b border-border px-4 pt-2">
          {TABS.map(({ id, labelKey }) => (
            <button
              key={id}
              type="button"
              aria-pressed={tab === id}
              onClick={() => onTab(id)}
              className={cn(
                '-mb-px cursor-pointer border-b-2 px-3 py-2.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                tab === id
                  ? 'border-primary text-foreground'
                  : 'border-transparent text-text-muted hover:text-foreground',
              )}
            >
              {t(labelKey)}
            </button>
          ))}
          <Button
            variant="ghost"
            size="sm"
            aria-label={t('homepage.builder.closePanel')}
            onClick={onClose}
            className="ms-auto lg:hidden"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-5">
          {tab === 'add' ? (
            <Palette layout={layout} activeColumnId={activeColumnId} onAdd={onAddWidget} />
          ) : section !== undefined ? (
            <Inspector
              key={section.id}
              title={sectionName(layout, section.id, t)}
              hidden={section.hidden}
              onToggle={(hidden) => onChange(updateSection(layout, section.id, { hidden }))}
              canDuplicate={canDuplicateSection(layout, section.id)}
              onDuplicate={() => onChange(duplicateSection(layout, section.id))}
              onRemove={() =>
                onChange(removeSection(layout, section.id), sectionName(layout, section.id, t))
              }
            >
              <SectionFields
                section={section}
                problems={problemsOf(section.id)}
                onChangeLayout={(kind) => onChange(changeSectionLayout(layout, section.id, kind))}
                onChange={(patch) => onChange(updateSection(layout, section.id, patch))}
              />
            </Inspector>
          ) : widget !== undefined ? (
            <Inspector
              key={widget.id}
              title={t(`homepage.widget.${widget.type}`)}
              hidden={widget.hidden}
              onToggle={(hidden) => change({ ...widget, hidden })}
              canDuplicate={countWidgets(layout) < MAX_WIDGETS}
              onDuplicate={() => onChange(duplicateWidget(layout, widget.id))}
              onRemove={() => onChange(removeWidget(layout, widget.id), widgetName(widget, t))}
            >
              <WidgetFields widget={widget} problems={problemsOf(widget.id)} onChange={change} />
            </Inspector>
          ) : (
            <p className="text-sm text-text-muted">{t('homepage.builder.nothingSelected')}</p>
          )}
        </div>
      </div>
    </aside>
  )
}
