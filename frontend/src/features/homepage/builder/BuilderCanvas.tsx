import { DndContext, DragOverlay, useDroppable } from '@dnd-kit/core'
import type {
  DragEndEvent,
  DragOverEvent,
  DragStartEvent,
  UniqueIdentifier,
} from '@dnd-kit/core'
import { SortableContext, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import {
  ArrowDown,
  ArrowUp,
  Copy,
  CornerDownRight,
  EllipsisVertical,
  Eye,
  EyeOff,
  Plus,
  Trash2,
} from 'lucide-react'
import { useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Button, DropdownMenu, StatusIndicator, cn } from '../../../components/ui/index.ts'
import type { DropdownMenuItem } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useMediaQuery } from '../../../core/ui/useMediaQuery.ts'
import {
  DND_MEASURING,
  DROP_ANIMATION,
  DragHandle,
  DragPreview,
  DropIndicator,
  DropZone,
  describeDrop,
  pointerOrNearestInColumn,
  useDndAccessibility,
  useDndSensors,
} from '../../../shared/dnd/index.ts'
import type { SpokenItem } from '../../../shared/dnd/index.ts'
import { dropZoneId, findPlacement, indexOfItem } from '../../../shared/dnd/reorderUtils.ts'
import { SectionFrame } from '../components/SectionFrame.tsx'
import { WidgetView } from '../components/WidgetView.tsx'
import type {
  HomepageLayout,
  HomepageSection,
  HomepageStats,
  HomepageWidget,
  SectionLayout,
} from '../types.ts'
import {
  MAX_SECTIONS,
  MAX_WIDGETS,
  SECTION_LAYOUTS,
  canDuplicateSection,
  columnIdOf,
  columnsOf,
  countWidgets,
  dropSection,
  dropWidget,
  duplicateSection,
  duplicateWidget,
  findSection,
  findWidget,
  moveSection,
  moveWidget,
  removeSection,
  removeWidget,
  updateSection,
  updateWidget,
} from './layoutEdits.ts'
import type { FieldProblems } from './layoutEdits.ts'
import { columnName, sectionName } from './names.ts'
import { WIDGET_ICONS, isWidgetBlank, widgetName } from './widgetCatalog.ts'

/** What is being dragged. Sections move among sections, widgets among columns. */
type Dragged = { readonly kind: 'section' | 'widget'; readonly id: string }

const HANDLE_LAYER = 'relative z-10 has-[[aria-expanded=true]]:z-20'

function ItemState({ hidden, invalid }: { readonly hidden: boolean; readonly invalid: boolean }) {
  const { t } = useI18n()
  return (
    <>
      {invalid && <StatusIndicator label={t('homepage.builder.needsAttention')} tone="danger" />}
      {hidden && <StatusIndicator label={t('homepage.builder.hidden')} />}
    </>
  )
}

// ---- widgets

interface SortableWidgetProps {
  readonly widget: HomepageWidget
  readonly stats: HomepageStats
  readonly dragged: Dragged | null
  readonly selected: boolean
  readonly invalid: boolean
  readonly onSelect: () => void
  readonly menu: ReactNode
}

function SortableWidget({
  widget,
  stats,
  dragged,
  selected,
  invalid,
  onSelect,
  menu,
}: SortableWidgetProps) {
  const { t } = useI18n()
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: widget.id,
    disabled: { draggable: false, droppable: dragged?.kind === 'section' },
    attributes: { roleDescription: t('dnd.handleRole') },
  })
  const name = widgetName(widget, t)

  return (
    <li
      ref={setNodeRef}
      id={`builder-${widget.id}`}
      data-widget-type={widget.type}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cn(
        'relative rounded-sm border bg-bg',
        selected ? 'border-primary' : invalid ? 'border-danger' : 'border-border',
      )}
    >
      <div className="flex flex-wrap items-center gap-x-2 rounded-t-sm border-b border-border bg-surface px-1 py-0.5">
        <span className={HANDLE_LAYER}>
          <DragHandle
            ref={setActivatorNodeRef}
            label={t('dnd.handle', { title: name })}
            attributes={attributes}
            listeners={listeners}
          />
        </span>
        {/* Reaches over the whole widget, whose own content is inert. */}
        <button
          type="button"
          aria-pressed={selected}
          onClick={onSelect}
          className="min-w-0 flex-1 cursor-pointer truncate rounded-sm py-1.5 text-start text-xs font-medium text-foreground after:absolute after:inset-0 after:rounded-sm hover:text-primary focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-primary"
        >
          {name}
        </button>
        <ItemState hidden={widget.hidden} invalid={invalid} />
        <span className={HANDLE_LAYER}>{menu}</span>
      </div>
      <div inert className={cn('@container p-3', widget.hidden && 'opacity-50')}>
        {isWidgetBlank(widget, stats) ? (
          <p className="py-3 text-center text-sm text-text-muted">
            {t('homepage.builder.blankWidget')}
          </p>
        ) : (
          <WidgetView widget={widget} stats={stats} isPreview />
        )}
      </div>
      {isDragging && <DropIndicator />}
    </li>
  )
}

// ---- columns

interface CanvasColumnProps {
  readonly id: string
  readonly name: string
  readonly widgets: readonly HomepageWidget[]
  readonly dragged: Dragged | null
  /** New widgets go here. */
  readonly active: boolean
  readonly canAdd: boolean
  readonly onAdd: () => void
  readonly children: ReactNode
}

function CanvasColumn({
  id,
  name,
  widgets,
  dragged,
  active,
  canAdd,
  onAdd,
  children,
}: CanvasColumnProps) {
  const { t } = useI18n()
  const isTarget = dragged?.kind === 'widget'
  const zone = useDroppable({ id: dropZoneId(id), disabled: !isTarget })

  return (
    <div
      ref={zone.setNodeRef}
      data-column={id}
      className={cn(
        'flex h-full flex-col gap-3 rounded-sm outline-1 outline-offset-8 outline-dashed',
        isTarget && zone.isOver
          ? 'outline-primary'
          : active
            ? 'outline-accent'
            : 'outline-transparent',
      )}
    >
      <SortableContext
        id={id}
        items={widgets.map((widget) => widget.id)}
        strategy={verticalListSortingStrategy}
      >
        {widgets.length === 0 ? (
          <DropZone ready={isTarget} isOver={zone.isOver}>
            {t('homepage.builder.emptyColumn')}
          </DropZone>
        ) : (
          <ul aria-label={name} className="space-y-3">
            {children}
          </ul>
        )}
      </SortableContext>
      <Button
        variant="ghost"
        size="sm"
        aria-label={t('homepage.builder.addWidgetTo', { place: name })}
        aria-pressed={active}
        disabled={!canAdd}
        onClick={onAdd}
        className="self-start"
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{t('homepage.builder.addWidget')}</span>
      </Button>
    </div>
  )
}

// ---- sections

interface SortableSectionProps {
  readonly section: HomepageSection
  readonly name: string
  readonly dragged: Dragged | null
  readonly selected: boolean
  readonly invalid: boolean
  readonly divided: boolean
  readonly onSelect: () => void
  readonly actions: ReactNode
  readonly renderColumn: (index: number) => ReactNode
}

function SortableSection({
  section,
  name,
  dragged,
  selected,
  invalid,
  divided,
  onSelect,
  actions,
  renderColumn,
}: SortableSectionProps) {
  const { t } = useI18n()
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: section.id,
    disabled: { draggable: false, droppable: dragged?.kind === 'widget' },
    attributes: { roleDescription: t('dnd.handleRole') },
  })

  return (
    <li
      ref={setNodeRef}
      id={`builder-${section.id}`}
      data-section=""
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cn(
        'relative',
        selected && 'outline-2 -outline-offset-2 outline-primary',
        invalid && !selected && 'outline-2 -outline-offset-2 outline-danger',
      )}
    >
      <div
        className={cn(
          'flex flex-wrap items-center gap-x-2 border-b border-border bg-surface px-2 py-1',
          divided && 'border-t',
        )}
      >
        <DragHandle
          ref={setActivatorNodeRef}
          label={t('dnd.handle', { title: name })}
          attributes={attributes}
          listeners={listeners}
        />
        <button
          type="button"
          aria-pressed={selected}
          onClick={onSelect}
          className="flex min-w-0 flex-1 cursor-pointer items-baseline gap-2 rounded-sm py-1.5 text-start text-sm font-semibold text-foreground hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <span className="shrink-0">{name}</span>
          <span className="min-w-0 truncate text-xs font-normal text-text-muted">
            {t(`homepage.builder.layout.${section.layout}`)}
          </span>
        </button>
        <ItemState hidden={section.hidden} invalid={invalid} />
        {actions}
      </div>
      <div className={cn(section.hidden && 'opacity-60')}>
        <SectionFrame section={section} divided={false} renderColumn={renderColumn} />
      </div>
      {isDragging && <DropIndicator className="rounded-none" />}
    </li>
  )
}

function AddSectionMenu({
  disabled,
  onAdd,
}: {
  readonly disabled: boolean
  readonly onAdd: (layout: SectionLayout) => void
}) {
  const { t } = useI18n()
  return (
    <DropdownMenu
      label={
        <>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('homepage.builder.addSection')}</span>
        </>
      }
      align="start"
      disabled={disabled}
      items={SECTION_LAYOUTS.map((layout) => ({
        id: layout,
        label: t(`homepage.builder.layout.${layout}`),
        onSelect: () => onAdd(layout),
      }))}
    />
  )
}

export interface BuilderCanvasProps {
  readonly layout: HomepageLayout
  readonly stats: HomepageStats
  readonly problems: ReadonlyMap<string, FieldProblems>
  readonly selectedId: string | null
  readonly activeColumnId: string | null
  /** Takes a changed layout. `removed` names what is gone, which can be undone. */
  readonly onChange: (layout: HomepageLayout, removed?: string) => void
  readonly onSelect: (id: string) => void
  readonly onAddSection: (layout: SectionLayout) => void
  /** Asks for a widget to put into the column. */
  readonly onAddTo: (columnId: string) => void
}

/** The page as visitors will see it, with the controls to arrange it. */
export function BuilderCanvas({
  layout,
  stats,
  problems,
  selectedId,
  activeColumnId,
  onChange,
  onSelect,
  onAddSection,
  onAddTo,
}: BuilderCanvasProps) {
  const { t } = useI18n()
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const sensors = useDndSensors(reducedMotion)
  const [spoken, setSpoken] = useState('')
  const [dragged, setDragged] = useState<Dragged | null>(null)
  // For the handlers of a drag, which may run again before the next render.
  const origin = useRef(layout)
  const current = useRef(layout)

  const isSection = (id: string): boolean => findSection(current.current, id) !== undefined

  const dropped = (id: string, overId: string): HomepageLayout =>
    isSection(id)
      ? dropSection(current.current, id, overId)
      : dropWidget(current.current, id, overId)

  const describe = (of: HomepageLayout, id: string): SpokenItem | null => {
    const widget = findWidget(of, id)
    if (widget === undefined) {
      const index = indexOfItem(of.sections, id)
      return index < 0
        ? null
        : { title: sectionName(layout, id, t), position: index + 1, total: of.sections.length }
    }
    const columns = columnsOf(of)
    const place = findPlacement(columns, id)
    return place === null
      ? null
      : {
          title: widgetName(widget, t),
          position: place.index + 1,
          total: columns.find((column) => column.id === place.containerId)?.items.length ?? 0,
          container: columnName(of, place.containerId, t),
        }
  }

  // ---- dragging

  const onDragStart = ({ active }: DragStartEvent) => {
    origin.current = layout
    current.current = layout
    const id = String(active.id)
    setDragged({ kind: isSection(id) ? 'section' : 'widget', id })
    setSpoken('')
  }

  // Inside its own column the widget is only previewed; into another it moves
  // now, so that both columns make and close the gap.
  const onDragOver = ({ active, over }: DragOverEvent) => {
    const id = String(active.id)
    if (over === null || isSection(id)) {
      return
    }
    const top = active.rect.current.translated?.top ?? 0
    const next = dropWidget(current.current, id, String(over.id), top > over.rect.bottom)
    const columnOf = (of: HomepageLayout) => findPlacement(columnsOf(of), id)?.containerId
    if (columnOf(next) === columnOf(current.current)) {
      return
    }
    current.current = next
    onChange(next)
  }

  const onDragEnd = ({ active, over }: DragEndEvent) => {
    current.current = over === null ? origin.current : dropped(String(active.id), String(over.id))
    setDragged(null)
    onChange(current.current)
  }

  const onDragCancel = () => {
    current.current = origin.current
    setDragged(null)
    onChange(origin.current)
  }

  const accessibility = useDndAccessibility(
    (activeId: UniqueIdentifier, overId: UniqueIdentifier | null) => {
      const id = String(activeId)
      return describe(overId === null ? current.current : dropped(id, String(overId)), id)
    },
  )

  // ---- the menus

  const moveTo = (id: string, next: HomepageLayout) => {
    onChange(next)
    const item = describe(next, id)
    setSpoken(item === null ? '' : describeDrop(t, item))
    // A widget moved to another column is drawn anew there, and the button that
    // had the focus is gone with the old one.
    window.requestAnimationFrame(() => {
      if (document.activeElement === document.body) {
        document
          .getElementById(`builder-${id}`)
          ?.querySelector<HTMLElement>('[data-drag-handle]')
          ?.focus()
      }
    })
  }

  const itemMenu = (name: string, items: readonly DropdownMenuItem[]) => (
    <DropdownMenu
      iconLabel={t('homepage.builder.options', { name })}
      label={<EllipsisVertical className="h-4 w-4" aria-hidden="true" />}
      variant="ghost"
      size="sm"
      items={items}
    />
  )

  const commonItems = (
    hidden: boolean,
    canDuplicate: boolean,
    actions: {
      readonly duplicate: () => void
      readonly toggle: () => void
      readonly remove: () => void
    },
  ): readonly DropdownMenuItem[] => [
    {
      id: 'duplicate',
      label: t('homepage.builder.duplicate'),
      icon: <Copy className="h-4 w-4" />,
      disabled: !canDuplicate,
      onSelect: actions.duplicate,
    },
    {
      id: 'toggle',
      label: hidden ? t('homepage.builder.show') : t('homepage.builder.hide'),
      icon: hidden ? <Eye className="h-4 w-4" /> : <EyeOff className="h-4 w-4" />,
      onSelect: actions.toggle,
    },
    {
      id: 'delete',
      label: t('common.delete'),
      icon: <Trash2 className="h-4 w-4" />,
      onSelect: actions.remove,
    },
  ]

  const canAddWidget = countWidgets(layout) < MAX_WIDGETS

  const sectionActions = (section: HomepageSection, index: number, name: string) => (
    <div className="flex items-center">
      <Button
        variant="ghost"
        size="sm"
        aria-label={t('homepage.builder.moveUpAria', { name })}
        disabled={index === 0}
        onClick={() => moveTo(section.id, moveSection(layout, section.id, index - 1))}
      >
        <ArrowUp className="h-4 w-4" aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="sm"
        aria-label={t('homepage.builder.moveDownAria', { name })}
        disabled={index === layout.sections.length - 1}
        onClick={() => moveTo(section.id, moveSection(layout, section.id, index + 1))}
      >
        <ArrowDown className="h-4 w-4" aria-hidden="true" />
      </Button>
      {itemMenu(
        name,
        commonItems(section.hidden, canDuplicateSection(layout, section.id), {
          duplicate: () => onChange(duplicateSection(layout, section.id)),
          toggle: () => onChange(updateSection(layout, section.id, { hidden: !section.hidden })),
          remove: () => onChange(removeSection(layout, section.id), name),
        }),
      )}
    </div>
  )

  const widgetMenu = (widget: HomepageWidget, columnId: string, index: number, count: number) => {
    const name = widgetName(widget, t)
    const others = columnsOf(layout).filter((column) => column.id !== columnId)
    return itemMenu(name, [
      {
        id: 'up',
        label: t('homepage.builder.moveUp'),
        icon: <ArrowUp className="h-4 w-4" />,
        disabled: index === 0,
        onSelect: () =>
          moveTo(widget.id, moveWidget(layout, widget.id, { containerId: columnId, index: index - 1 })),
      },
      {
        id: 'down',
        label: t('homepage.builder.moveDown'),
        icon: <ArrowDown className="h-4 w-4" />,
        disabled: index === count - 1,
        onSelect: () =>
          moveTo(widget.id, moveWidget(layout, widget.id, { containerId: columnId, index: index + 1 })),
      },
      ...commonItems(widget.hidden, canAddWidget, {
        duplicate: () => onChange(duplicateWidget(layout, widget.id)),
        toggle: () => onChange(updateWidget(layout, { ...widget, hidden: !widget.hidden })),
        remove: () => onChange(removeWidget(layout, widget.id), name),
      }),
      ...others.map((column) => ({
        id: column.id,
        label: t('homepage.builder.moveTo', { place: columnName(layout, column.id, t) }),
        icon: <CornerDownRight className="h-4 w-4" />,
        onSelect: () =>
          moveTo(
            widget.id,
            moveWidget(layout, widget.id, { containerId: column.id, index: Infinity }),
          ),
      })),
    ])
  }

  const draggedWidget = findWidget(layout, dragged?.id ?? null)
  const DraggedIcon = draggedWidget === undefined ? null : WIDGET_ICONS[draggedWidget.type]

  return (
    <>
      <p role="status" className="sr-only">
        {spoken}
      </p>
      <DndContext
        sensors={sensors}
        collisionDetection={pointerOrNearestInColumn}
        measuring={DND_MEASURING}
        accessibility={accessibility}
        onDragStart={onDragStart}
        onDragOver={onDragOver}
        onDragEnd={onDragEnd}
        onDragCancel={onDragCancel}
      >
        <SortableContext
          id="homepage-sections"
          items={layout.sections.map(({ id }) => id)}
          strategy={verticalListSortingStrategy}
        >
          {layout.sections.length === 0 ? (
            <div className="space-y-2 px-6 py-16 text-center">
              <p className="font-display text-xl font-medium text-foreground">
                {t('homepage.builder.emptyCanvasTitle')}
              </p>
              <p className="text-sm text-text-muted">{t('homepage.builder.emptyCanvasBody')}</p>
            </div>
          ) : (
            <ol aria-label={t('homepage.builder.canvas')}>
              {layout.sections.map((section, index) => {
                const name = sectionName(layout, section.id, t)
                return (
                  <SortableSection
                    key={section.id}
                    section={section}
                    name={name}
                    dragged={dragged}
                    selected={selectedId === section.id}
                    invalid={problems.has(section.id)}
                    divided={index > 0}
                    onSelect={() => onSelect(section.id)}
                    actions={sectionActions(section, index, name)}
                    renderColumn={(at) => {
                      const id = columnIdOf(section.id, at)
                      const widgets = section.columns[at]?.widgets ?? []
                      return (
                        <CanvasColumn
                          id={id}
                          name={columnName(layout, id, t)}
                          widgets={widgets}
                          dragged={dragged}
                          active={activeColumnId === id}
                          canAdd={canAddWidget}
                          onAdd={() => onAddTo(id)}
                        >
                          {widgets.map((widget, place) => (
                            <SortableWidget
                              key={widget.id}
                              widget={widget}
                              stats={stats}
                              dragged={dragged}
                              selected={selectedId === widget.id}
                              invalid={problems.has(widget.id)}
                              onSelect={() => onSelect(widget.id)}
                              menu={widgetMenu(widget, id, place, widgets.length)}
                            />
                          ))}
                        </CanvasColumn>
                      )
                    }}
                  />
                )
              })}
            </ol>
          )}
        </SortableContext>

        {createPortal(
          <DragOverlay dropAnimation={reducedMotion ? null : DROP_ANIMATION}>
            {dragged === null ? null : draggedWidget !== undefined && DraggedIcon !== null ? (
              <DragPreview
                title={widgetName(draggedWidget, t)}
                icon={<DraggedIcon className="h-4 w-4 shrink-0 text-accent" aria-hidden="true" />}
              />
            ) : (
              <DragPreview title={sectionName(layout, dragged.id, t)} />
            )}
          </DragOverlay>,
          document.body,
        )}
      </DndContext>

      <div className="flex flex-wrap items-center justify-center gap-3 border-t border-border bg-surface px-4 py-4">
        <AddSectionMenu
          disabled={layout.sections.length >= MAX_SECTIONS}
          onAdd={onAddSection}
        />
        {layout.sections.length >= MAX_SECTIONS && (
          <p className="text-xs text-text-muted">
            {t('homepage.builder.sectionLimit', { max: MAX_SECTIONS })}
          </p>
        )}
      </div>
    </>
  )
}
