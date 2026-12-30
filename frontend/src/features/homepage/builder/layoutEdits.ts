import {
  dropItemOver,
  findPlacement,
  indexOfItem,
  moveItemBetweenContainers,
  reorderList,
} from '../../../shared/dnd/reorderUtils.ts'
import type { ItemContainer, ItemPlacement } from '../../../shared/dnd/reorderUtils.ts'
import type {
  HomepageLayout,
  HomepageSection,
  HomepageWidget,
  SectionLayout,
} from '../types.ts'

/*
 * Every change the builder makes to a layout, as plain functions. Like those of
 * shared/dnd/reorderUtils.ts they return the layout itself when nothing
 * changes, and they never exceed what the server accepts.
 */

export const MAX_SECTIONS = 20
export const MAX_WIDGETS = 30

export const SECTION_LAYOUTS = ['1-col', '2-col-50-50', '2-col-66-33', '3-col'] as const
export const SECTION_SURFACES = ['default', 'subtle', 'accent'] as const

const COLUMN_COUNTS: Readonly<Record<SectionLayout, number>> = {
  '1-col': 1,
  '2-col-50-50': 2,
  '2-col-66-33': 2,
  '3-col': 3,
}

/** A column as a list to drag widgets in and out of. */
export type LayoutColumn = ItemContainer<HomepageWidget>

function newId(prefix: 'section' | 'widget'): string {
  return `${prefix}-${crypto.randomUUID()}`
}

// ---- columns

/** Ids of sections hold no slash, so this names one column only. */
export function columnIdOf(sectionId: string, index: number): string {
  return `${sectionId}/${index}`
}

export function columnsOf(layout: HomepageLayout): readonly LayoutColumn[] {
  return layout.sections.flatMap((section) =>
    section.columns.map((column, index) => ({
      id: columnIdOf(section.id, index),
      items: column.widgets,
    })),
  )
}

function withColumns(layout: HomepageLayout, columns: readonly LayoutColumn[]): HomepageLayout {
  const widgets = new Map(columns.map(({ id, items }) => [id, items]))
  return {
    ...layout,
    sections: layout.sections.map((section) => ({
      ...section,
      columns: section.columns.map((column, index) => ({
        widgets: [...(widgets.get(columnIdOf(section.id, index)) ?? column.widgets)],
      })),
    })),
  }
}

function changeColumns(
  layout: HomepageLayout,
  change: (columns: readonly LayoutColumn[]) => readonly LayoutColumn[],
): HomepageLayout {
  const before = columnsOf(layout)
  const after = change(before)
  return after === before ? layout : withColumns(layout, after)
}

// ---- finding

export function findSection(layout: HomepageLayout, id: string | null): HomepageSection | undefined {
  return layout.sections.find((section) => section.id === id)
}

export function findWidget(layout: HomepageLayout, id: string | null): HomepageWidget | undefined {
  return columnsOf(layout)
    .flatMap(({ items }) => items)
    .find((widget) => widget.id === id)
}

export function countWidgets(layout: HomepageLayout): number {
  return columnsOf(layout).reduce((sum, { items }) => sum + items.length, 0)
}

/** The section and the column, counted from 0, of a column id. */
export function placeOfColumn(
  layout: HomepageLayout,
  columnId: string,
): { readonly section: number; readonly column: number } | null {
  for (const [section, { id, columns }] of layout.sections.entries()) {
    const column = columns.findIndex((_, index) => columnIdOf(id, index) === columnId)
    if (column >= 0) {
      return { section, column }
    }
  }
  return null
}

// ---- sections

function changeSection(
  layout: HomepageLayout,
  id: string,
  change: (section: HomepageSection) => HomepageSection,
): HomepageLayout {
  const section = findSection(layout, id)
  if (section === undefined) {
    return layout
  }
  const next = change(section)
  return next === section
    ? layout
    : { ...layout, sections: layout.sections.map((item) => (item === section ? next : item)) }
}

export function createSection(kind: SectionLayout): HomepageSection {
  return {
    id: newId('section'),
    layout: kind,
    hidden: false,
    surface: 'default',
    columns: Array.from({ length: COLUMN_COUNTS[kind] }, () => ({ widgets: [] })),
  }
}

/** Puts a section behind the one named, or last. */
export function addSection(
  layout: HomepageLayout,
  section: HomepageSection,
  afterId: string | null = null,
): HomepageLayout {
  if (layout.sections.length >= MAX_SECTIONS) {
    return layout
  }
  const after = afterId === null ? -1 : indexOfItem(layout.sections, afterId)
  const index = after < 0 ? layout.sections.length : after + 1
  return { ...layout, sections: layout.sections.toSpliced(index, 0, section) }
}

export function updateSection(
  layout: HomepageLayout,
  id: string,
  patch: Partial<Pick<HomepageSection, 'hidden' | 'surface'>>,
): HomepageLayout {
  return changeSection(layout, id, (section) => ({ ...section, ...patch }))
}

/**
 * Gives a section other columns. Widgets of columns that go away move to the
 * end of the last one that stays: none is ever lost.
 */
export function changeSectionLayout(
  layout: HomepageLayout,
  id: string,
  kind: SectionLayout,
): HomepageLayout {
  return changeSection(layout, id, (section) => {
    if (section.layout === kind) {
      return section
    }
    const count = COLUMN_COUNTS[kind]
    const columns = Array.from({ length: count }, (_, index) => ({
      widgets:
        index === count - 1
          ? section.columns.slice(index).flatMap(({ widgets }) => widgets)
          : [...(section.columns[index]?.widgets ?? [])],
    }))
    return { ...section, layout: kind, columns }
  })
}

export function moveSection(layout: HomepageLayout, id: string, to: number): HomepageLayout {
  const from = indexOfItem(layout.sections, id)
  const sections = from < 0 ? layout.sections : reorderList(layout.sections, from, to)
  return sections === layout.sections ? layout : { ...layout, sections: [...sections] }
}

/** The section dropped on another one takes its place. */
export function dropSection(layout: HomepageLayout, id: string, overId: string): HomepageLayout {
  const to = indexOfItem(layout.sections, overId)
  return to < 0 ? layout : moveSection(layout, id, to)
}

export function removeSection(layout: HomepageLayout, id: string): HomepageLayout {
  const sections = layout.sections.filter((section) => section.id !== id)
  return sections.length === layout.sections.length ? layout : { ...layout, sections }
}

function copyWidget(widget: HomepageWidget): HomepageWidget {
  return { ...structuredClone(widget), id: newId('widget') }
}

/** Puts a copy right behind the section, if there is room for its widgets. */
export function duplicateSection(layout: HomepageLayout, id: string): HomepageLayout {
  const section = findSection(layout, id)
  if (section === undefined || !canDuplicateSection(layout, id)) {
    return layout
  }
  const copy: HomepageSection = {
    ...section,
    id: newId('section'),
    columns: section.columns.map(({ widgets }) => ({ widgets: widgets.map(copyWidget) })),
  }
  return addSection(layout, copy, id)
}

export function canDuplicateSection(layout: HomepageLayout, id: string): boolean {
  const widgets = findSection(layout, id)?.columns.flatMap((column) => column.widgets).length ?? 0
  return layout.sections.length < MAX_SECTIONS && countWidgets(layout) + widgets <= MAX_WIDGETS
}

// ---- widgets

/** Puts a widget last into a column. */
export function addWidget(
  layout: HomepageLayout,
  columnId: string,
  widget: HomepageWidget,
): HomepageLayout {
  if (countWidgets(layout) >= MAX_WIDGETS) {
    return layout
  }
  return changeColumns(layout, (columns) =>
    columns.some(({ id }) => id === columnId)
      ? columns.map((column) =>
          column.id === columnId ? { ...column, items: [...column.items, widget] } : column,
        )
      : columns,
  )
}

export function createWidgetId(): string {
  return newId('widget')
}

/** Replaces the widget with the same id. */
export function updateWidget(layout: HomepageLayout, widget: HomepageWidget): HomepageLayout {
  return changeColumns(layout, (columns) => {
    const columnId = findPlacement(columns, widget.id)?.containerId
    return columnId === undefined
      ? columns
      : columns.map((column) =>
          column.id === columnId
            ? { ...column, items: column.items.map((item) => (item.id === widget.id ? widget : item)) }
            : column,
        )
  })
}

export function removeWidget(layout: HomepageLayout, id: string): HomepageLayout {
  return changeColumns(layout, (columns) =>
    findPlacement(columns, id) === null
      ? columns
      : columns.map((column) => ({
          ...column,
          items: column.items.filter((widget) => widget.id !== id),
        })),
  )
}

/** Puts a copy right behind the widget. */
export function duplicateWidget(layout: HomepageLayout, id: string): HomepageLayout {
  const widget = findWidget(layout, id)
  if (widget === undefined || countWidgets(layout) >= MAX_WIDGETS) {
    return layout
  }
  return changeColumns(layout, (columns) => {
    const place = findPlacement(columns, id)
    return place === null
      ? columns
      : columns.map((column) =>
          column.id === place.containerId
            ? { ...column, items: column.items.toSpliced(place.index + 1, 0, copyWidget(widget)) }
            : column,
        )
  })
}

/** Moves a widget within its column or into another one, also an empty one. */
export function moveWidget(
  layout: HomepageLayout,
  id: string,
  target: ItemPlacement,
): HomepageLayout {
  return changeColumns(layout, (columns) => moveItemBetweenContainers(columns, id, target))
}

/** What dropping a widget on another one, or on the drop zone of a column, does. */
export function dropWidget(
  layout: HomepageLayout,
  id: string,
  overId: string,
  after = false,
): HomepageLayout {
  return changeColumns(layout, (columns) => dropItemOver(columns, id, overId, after))
}

// ---- comparing

function sortKeys(_key: string, value: unknown): unknown {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return value
  }
  return Object.fromEntries(Object.entries(value).toSorted(([a], [b]) => (a < b ? -1 : 1)))
}

/**
 * The same text for the same layout. The database returns the keys of a stored
 * layout in an order of its own, which is no change.
 */
export function layoutFingerprint(layout: HomepageLayout): string {
  return JSON.stringify(layout, sortKeys)
}

// ---- problems the server found

export type FieldProblems = Readonly<Record<string, string>>

const PROBLEM_PATH =
  /^sections\[(\d+)\](?:\.columns\[(\d+)\]\.widgets\[(\d+)\])?(?:\.(?:props\.)?(.+))?$/

/**
 * Sorts the problems of a refused layout by the section or widget they are in.
 * Their paths count positions, so `layout` has to be the one that was sent.
 */
export function problemsByElement(
  layout: HomepageLayout,
  problems: FieldProblems,
): ReadonlyMap<string, FieldProblems> {
  const byElement = new Map<string, FieldProblems>()
  for (const [path, message] of Object.entries(problems)) {
    const [, section, column, widget, field = ''] = PROBLEM_PATH.exec(path) ?? []
    const target = layout.sections[Number(section)]
    const id =
      widget === undefined
        ? target?.id
        : target?.columns[Number(column)]?.widgets[Number(widget)]?.id
    if (id !== undefined) {
      byElement.set(id, { ...byElement.get(id), [field]: message })
    }
  }
  return byElement
}

function valueAt(source: unknown, path: string): unknown {
  return path
    .split(/[.[\]]+/)
    .filter((name) => name !== '')
    .reduce<unknown>(
      (value, name) =>
        typeof value === 'object' && value !== null
          ? new Map<string, unknown>(Object.entries(value)).get(name)
          : undefined,
      source,
    )
}

/**
 * The problems left after a change: those of fields that are as they were.
 * Switches are refused as a group, so changing any of them clears them.
 */
export function remainingProblems(
  problems: FieldProblems,
  before: unknown,
  after: unknown,
): FieldProblems {
  return Object.fromEntries(
    Object.entries(problems).filter(([path]) => {
      const value = valueAt(after, path)
      return typeof value !== 'boolean' && value === valueAt(before, path)
    }),
  )
}
