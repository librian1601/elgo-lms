import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { dropZoneId } from '../../../shared/dnd/reorderUtils.ts'
import type { HomepageLayout, HomepageSection, HomepageWidget, SectionLayout } from '../types.ts'
import {
  MAX_SECTIONS,
  MAX_WIDGETS,
  addSection,
  addWidget,
  canDuplicateSection,
  changeSectionLayout,
  columnIdOf,
  columnsOf,
  countWidgets,
  createSection,
  dropSection,
  dropWidget,
  duplicateSection,
  duplicateWidget,
  findWidget,
  layoutFingerprint,
  moveSection,
  moveWidget,
  placeOfColumn,
  problemsByElement,
  remainingProblems,
  removeSection,
  removeWidget,
  updateSection,
  updateWidget,
} from './layoutEdits.ts'

function spacer(id: string): HomepageWidget {
  return { id, type: 'spacer_divider', hidden: false, props: { height: 'md', show_divider: false } }
}

function faq(id: string): HomepageWidget {
  return {
    id,
    type: 'faq_accordion',
    hidden: false,
    props: { title: 'FAQ', items: [{ question: 'A', answer: 'B' }] },
  }
}

function section(
  id: string,
  layout: SectionLayout,
  ...columns: readonly (readonly string[])[]
): HomepageSection {
  return {
    id,
    layout,
    hidden: false,
    surface: 'default',
    columns: columns.map((ids) => ({ widgets: ids.map(spacer) })),
  }
}

/** Two sections: `a` with one column and `b` with two, the second one empty. */
const layout: HomepageLayout = {
  schema_version: 1,
  sections: [section('a', '1-col', ['w1', 'w2']), section('b', '2-col-50-50', ['w3'], [])],
}

/** The ids of the widgets by column. */
function shape(of: HomepageLayout): Record<string, string[]> {
  return Object.fromEntries(columnsOf(of).map(({ id, items }) => [id, items.map((w) => w.id)]))
}

function full(): HomepageLayout {
  const ids = Array.from({ length: MAX_WIDGETS }, (_, index) => `w${index}`)
  return { schema_version: 1, sections: [section('a', '1-col', ids)] }
}

describe('sections', () => {
  it('adds a section with its columns, last or behind another one', () => {
    const three = createSection('3-col')
    assert.equal(three.columns.length, 3)
    assert.match(three.id, /^section-[0-9a-f-]{36}$/)
    assert.deepEqual(
      addSection(layout, three).sections.map(({ id }) => id),
      ['a', 'b', three.id],
    )
    assert.deepEqual(
      addSection(layout, three, 'a').sections.map(({ id }) => id),
      ['a', three.id, 'b'],
    )
  })

  it('stops at the most sections the server takes', () => {
    let many = layout
    for (let i = 0; i < MAX_SECTIONS + 5; i += 1) {
      many = addSection(many, createSection('1-col'))
    }
    assert.equal(many.sections.length, MAX_SECTIONS)
    assert.equal(canDuplicateSection(many, 'a'), false)
    assert.equal(duplicateSection(many, 'a'), many)
  })

  it('reorders, and leaves the layout alone when nothing moves', () => {
    assert.deepEqual(moveSection(layout, 'a', 1).sections.map(({ id }) => id), ['b', 'a'])
    assert.deepEqual(dropSection(layout, 'b', 'a').sections.map(({ id }) => id), ['b', 'a'])
    assert.equal(moveSection(layout, 'a', 0), layout)
    assert.equal(moveSection(layout, 'missing', 1), layout)
    assert.equal(dropSection(layout, 'a', 'w3'), layout)
  })

  it('changes one section and removes one', () => {
    const next = updateSection(layout, 'b', { hidden: true, surface: 'accent' })
    assert.equal(next.sections[1]?.hidden, true)
    assert.equal(next.sections[1]?.surface, 'accent')
    assert.equal(next.sections[0], layout.sections[0])
    assert.deepEqual(removeSection(layout, 'a').sections.map(({ id }) => id), ['b'])
    assert.equal(removeSection(layout, 'missing'), layout)
  })

  it('copies a section with new ids throughout', () => {
    const next = duplicateSection(layout, 'a')
    const [original, copy] = next.sections
    assert.equal(next.sections.length, 3)
    assert.equal(original, layout.sections[0])
    const ids = columnsOf(next).flatMap(({ items }) => items.map(({ id }) => id))
    assert.equal(new Set([...ids, ...next.sections.map(({ id }) => id)]).size, 5 + 3)
    assert.equal(copy?.columns[0]?.widgets.length, 2)
    assert.equal(duplicateSection(full(), 'a').sections.length, 1)
  })

  it('keeps every widget when the columns change', () => {
    const wide = changeSectionLayout(layout, 'b', '3-col')
    assert.deepEqual(shape(wide), { 'a/0': ['w1', 'w2'], 'b/0': ['w3'], 'b/1': [], 'b/2': [] })
    const spread: HomepageLayout = {
      schema_version: 1,
      sections: [section('s', '3-col', ['x'], ['y'], ['z'])],
    }
    assert.deepEqual(shape(changeSectionLayout(spread, 's', '2-col-66-33')), {
      's/0': ['x'],
      's/1': ['y', 'z'],
    })
    assert.deepEqual(shape(changeSectionLayout(spread, 's', '1-col')), { 's/0': ['x', 'y', 'z'] })
    assert.equal(changeSectionLayout(spread, 's', '3-col'), spread)
  })
})

describe('widgets', () => {
  it('adds a widget last into the chosen column', () => {
    assert.deepEqual(shape(addWidget(layout, 'b/1', faq('new'))), {
      'a/0': ['w1', 'w2'],
      'b/0': ['w3'],
      'b/1': ['new'],
    })
    assert.equal(addWidget(layout, 'b/2', faq('new')), layout)
    const most = full()
    assert.equal(addWidget(most, 'a/0', faq('new')), most)
    assert.equal(duplicateWidget(most, 'w1'), most)
  })

  it('changes, copies and removes one widget', () => {
    const changed: HomepageWidget = { ...spacer('w3'), hidden: true }
    assert.equal(findWidget(updateWidget(layout, changed), 'w3')?.hidden, true)
    assert.equal(updateWidget(layout, spacer('missing')), layout)

    const twice = duplicateWidget(addWidget(layout, 'b/1', faq('q')), 'q')
    const [first, second] = columnsOf(twice).at(-1)?.items ?? []
    assert.equal(first?.id, 'q')
    assert.notEqual(second?.id, 'q')
    // The copy has items of its own.
    assert.deepEqual(second?.props, first?.props)
    assert.notEqual(second?.props, first?.props)

    assert.equal(countWidgets(removeWidget(layout, 'w1')), 2)
    assert.equal(removeWidget(layout, 'missing'), layout)
  })

  it('moves a widget across columns and sections', () => {
    assert.deepEqual(shape(moveWidget(layout, 'w1', { containerId: 'b/1', index: 0 })), {
      'a/0': ['w2'],
      'b/0': ['w3'],
      'b/1': ['w1'],
    })
    assert.deepEqual(shape(moveWidget(layout, 'w1', { containerId: 'a/0', index: 1 }))['a/0'], [
      'w2',
      'w1',
    ])
    assert.equal(moveWidget(layout, 'w1', { containerId: 'a/0', index: 0 }), layout)
  })

  it('drops a widget on another one and into an empty column', () => {
    assert.deepEqual(shape(dropWidget(layout, 'w1', 'w3'))['b/0'], ['w1', 'w3'])
    assert.deepEqual(shape(dropWidget(layout, 'w1', 'w3', true))['b/0'], ['w3', 'w1'])
    assert.deepEqual(shape(dropWidget(layout, 'w3', dropZoneId('b/1'))), {
      'a/0': ['w1', 'w2'],
      'b/0': [],
      'b/1': ['w3'],
    })
    assert.equal(dropWidget(layout, 'w1', 'w1'), layout)
  })

  it('names the place of a column', () => {
    assert.deepEqual(placeOfColumn(layout, columnIdOf('b', 1)), { section: 1, column: 1 })
    assert.equal(placeOfColumn(layout, 'c/0'), null)
  })
})

describe('unsaved changes', () => {
  it('ignores the order of keys, which the database does not keep', () => {
    const stored: HomepageLayout = {
      sections: layout.sections.map(({ columns, surface, hidden, layout: kind, id }) => ({
        columns,
        surface,
        hidden,
        layout: kind,
        id,
      })),
      schema_version: 1,
    }
    assert.notEqual(JSON.stringify(stored), JSON.stringify(layout))
    assert.equal(layoutFingerprint(stored), layoutFingerprint(layout))
  })

  it('notices every change, and that it was taken back', () => {
    const before = layoutFingerprint(layout)
    for (const next of [
      moveSection(layout, 'a', 1),
      dropWidget(layout, 'w1', 'w2'),
      updateSection(layout, 'a', { surface: 'subtle' }),
      updateWidget(layout, {
        id: 'w1',
        type: 'spacer_divider',
        hidden: false,
        props: { height: 'lg', show_divider: false },
      }),
    ]) {
      assert.notEqual(layoutFingerprint(next), before)
    }
    assert.equal(layoutFingerprint(moveSection(moveSection(layout, 'a', 1), 'a', 0)), before)
  })
})

describe('problemsByElement', () => {
  it('finds the section or widget a problem is in', () => {
    const problems = problemsByElement(layout, {
      'sections[0].columns[0].widgets[1].props.title': 'one',
      'sections[0].columns[0].widgets[1].props.items[2].href': 'two',
      'sections[1].surface': 'three',
      'sections[7].id': 'no such section',
      sections: 'nothing to show',
    })
    assert.deepEqual(Object.fromEntries(problems), {
      w2: { title: 'one', 'items[2].href': 'two' },
      b: { surface: 'three' },
    })
  })
})

describe('remainingProblems', () => {
  const items = [{ question: '', answer: '' }]
  const problems = { title: 'one', 'items[0].question': 'two', 'items[0].answer': 'three' }

  it('drops those of the changed fields only', () => {
    const before = { title: '', items }
    const after = { title: '', items: [{ question: 'A', answer: '' }] }
    assert.deepEqual(remainingProblems(problems, before, after), {
      title: 'one',
      'items[0].answer': 'three',
    })
    assert.deepEqual(remainingProblems(problems, before, { ...before, title: 'T' }), {
      'items[0].question': 'two',
      'items[0].answer': 'three',
    })
  })

  it('drops those of switches with any change', () => {
    const before = { show_courses: false, show_students: false }
    assert.deepEqual(
      remainingProblems({ show_courses: 'one' }, before, { ...before, show_students: true }),
      {},
    )
  })
})
