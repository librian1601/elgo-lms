import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { QuestionCategory } from '../types.ts'
import {
  collectDescendantIds,
  flattenQuestionCategories,
  hasRichTextContent,
  questionCategorySelectOptions,
  questionPromptPreview,
} from './questionCategories.ts'

function makeCategory(overrides: Partial<QuestionCategory> & { id: string; name: string }): QuestionCategory {
  return {
    course_id: 'course-1',
    description: '',
    position: 0,
    is_default: false,
    question_count: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

describe('questionCategories helpers', () => {
  const def = makeCategory({ id: 'def', name: 'Default', is_default: true, question_count: 2 })
  const alg = makeCategory({ id: 'alg', name: 'Algebra', position: 1, question_count: 3 })
  const lin = makeCategory({ id: 'lin', name: 'Linear', parent_id: 'alg', position: 1, question_count: 4 })
  const mat = makeCategory({ id: 'mat', name: 'Matrices', parent_id: 'lin', position: 1, question_count: 5 })
  const geo = makeCategory({ id: 'geo', name: 'Geometry', position: 2, question_count: 1 })

  it('flattens tree in depth-first order with default first and recursive counts', () => {
    const nodes = flattenQuestionCategories([geo, mat, alg, def, lin])
    assert.deepEqual(
      nodes.map((node) => ({
        id: node.category.id,
        depth: node.depth,
        total: node.totalCount,
        children: node.childCount,
      })),
      [
        { id: 'def', depth: 0, total: 2, children: 0 },
        { id: 'alg', depth: 0, total: 12, children: 1 },
        { id: 'lin', depth: 1, total: 9, children: 1 },
        { id: 'mat', depth: 2, total: 5, children: 0 },
        { id: 'geo', depth: 0, total: 1, children: 0 },
      ],
    )
    assert.equal(nodes[3]?.pathLabel, 'Algebra / Linear / Matrices')
  })

  it('collects self and all descendants to block cycle selection', () => {
    const blocked = collectDescendantIds([def, alg, lin, mat, geo], 'alg')
    assert.deepEqual([...blocked].sort(), ['alg', 'lin', 'mat'])

    const options = questionCategorySelectOptions(flattenQuestionCategories([def, alg, lin, mat, geo]), {
      excludeIds: blocked,
      showCounts: true,
    })
    assert.deepEqual(
      options.map((opt) => opt.value),
      ['def', 'geo'],
    )
    assert.equal(options[0]?.label, 'Default (2)')
  })

  it('stays safe on malformed cycles in input data', () => {
    const a = makeCategory({ id: 'a', name: 'A', parent_id: 'b', question_count: 1 })
    const b = makeCategory({ id: 'b', name: 'B', parent_id: 'a', question_count: 2 })
    const nodes = flattenQuestionCategories([a, b])
    assert.equal(nodes.length, 2)
  })

  it('extracts clean prompt previews and detects rich text / image-only prompts', () => {
    assert.equal(
      questionPromptPreview('<p>Hitung <strong>2 &lt; 3</strong>&nbsp;dan <em>x</em>.</p>', '[Gambar]'),
      'Hitung 2 < 3 dan x.',
    )
    assert.equal(
      questionPromptPreview('<p><img src="/api/v1/course-media/abc.png" alt="chart"></p>', '[Gambar]'),
      '[Gambar]',
    )
    assert.equal(hasRichTextContent('<p>   </p>'), false)
    assert.equal(hasRichTextContent('<p><img src="/api/v1/course-media/abc.png"></p>'), true)
  })
})
