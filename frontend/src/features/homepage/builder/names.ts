import type { I18nContextValue } from '../../../core/i18n/index.ts'
import type { HomepageLayout } from '../types.ts'
import { findSection, placeOfColumn } from './layoutEdits.ts'

type Translate = I18nContextValue['t']

/** Sections have no title, so they are called by their place. */
export function sectionName(layout: HomepageLayout, id: string, t: Translate): string {
  const index = layout.sections.findIndex((section) => section.id === id)
  return t('homepage.builder.sectionName', { number: index + 1 })
}

/** A column by its place, or the section alone if it has only one. */
export function columnName(layout: HomepageLayout, columnId: string, t: Translate): string {
  const place = placeOfColumn(layout, columnId)
  const section = place === null ? undefined : layout.sections[place.section]
  if (place === null || section === undefined) {
    return ''
  }
  return section.columns.length === 1
    ? sectionName(layout, section.id, t)
    : t('homepage.builder.columnName', { section: place.section + 1, column: place.column + 1 })
}

/** The first column of a section, or of the page. */
export function firstColumnOf(layout: HomepageLayout, sectionId: string | null): string | null {
  const section = findSection(layout, sectionId) ?? layout.sections[0]
  return section === undefined ? null : `${section.id}/0`
}
