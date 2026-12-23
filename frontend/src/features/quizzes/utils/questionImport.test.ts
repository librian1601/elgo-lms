import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  acceptForImportFormat,
  correctOptionIdSet,
  explainedItemCount,
  fallbackExportFilename,
  formatExampleSnippet,
  formatSupportsFileCategories,
  importableItemCount,
  MAX_QUESTION_IMPORT_BYTES,
  validateQuestionImportFile,
} from './questionImport.ts'

describe('questionImport helpers', () => {
  it('validates file size and allowed extensions per format', () => {
    assert.equal(validateQuestionImportFile({ name: 'quiz.xml', size: 1024 }, 'elgo_xml'), null)
    assert.equal(validateQuestionImportFile({ name: 'bank.gift', size: 500 }, 'gift'), null)
    assert.equal(validateQuestionImportFile({ name: 'pool.zip', size: 2048 }, 'blackboard'), null)
    assert.equal(validateQuestionImportFile({ name: 'empty.txt', size: 0 }, 'aiken'), 'empty')
    assert.equal(
      validateQuestionImportFile(
        { name: 'huge.txt', size: MAX_QUESTION_IMPORT_BYTES + 1 },
        'aiken',
      ),
      'too_large',
    )
    assert.equal(
      validateQuestionImportFile({ name: 'wrong.pdf', size: 512 }, 'elgo_xml'),
      'invalid_extension',
    )
    assert.equal(
      validateQuestionImportFile({ name: 'archive.zip', size: 512 }, 'aiken'),
      'invalid_extension',
    )
  })

  it('enables file categories only for GIFT and ELGO/Moodle XML', () => {
    assert.equal(formatSupportsFileCategories('gift'), true)
    assert.equal(formatSupportsFileCategories('elgo_xml'), true)
    assert.equal(formatSupportsFileCategories('aiken'), false)
    assert.equal(formatSupportsFileCategories('blackboard'), false)
    assert.equal(formatSupportsFileCategories('missing_word'), false)
  })

  it('computes importable count, accepts, examples, and fallback filenames', () => {
    assert.equal(
      importableItemCount({
        format: 'elgo_xml',
        total_items: 6,
        valid_items: 4,
        warning_items: 1,
        error_items: 1,
        categories_to_create: [],
        items: [],
      }),
      5,
    )
    assert.equal(acceptForImportFormat('gift'), '.gift,.txt')
    assert.ok(formatExampleSnippet('elgo_xml').includes('<elgoquiz'))
    assert.equal(fallbackExportFilename('xhtml', true), 'question-bank-answer-key.xhtml')
    assert.equal(fallbackExportFilename('xhtml', false), 'question-bank.xhtml')
  })

  it('counts the items that bring an explanation, images included', () => {
    assert.equal(
      explainedItemCount([
        { explanation_preview: 'Nilai Q lebih besar.' },
        { explanation_preview: '[mc003-3.jpg]' },
        { explanation_preview: '' },
        {},
      ]),
      2,
    )
    assert.equal(explainedItemCount([]), 0)
  })

  it('extracts correct option IDs for mcq, multi_select, and non-choice kinds', () => {
    const base = {
      id: 'q1',
      course_id: 'c1',
      prompt: '<p>Prompt</p>',
      default_points: 1,
      tags: [],
      created_by: 'u1',
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    }
    const mcq = correctOptionIdSet({
      ...base,
      kind: 'mcq',
      payload: {
        options: [
          { id: 'o1', text: '<img src="/api/v1/course-media/01950000-0000-7000-8000-000000000001.jpg">' },
          { id: 'o2', text: '42' },
        ],
        correct_option_id: 'o1',
      },
    })
    assert.deepEqual([...mcq], ['o1'])

    const multi = correctOptionIdSet({
      ...base,
      kind: 'multi_select',
      payload: {
        options: [
          { id: 'o1', text: 'A' },
          { id: 'o2', text: 'B' },
          { id: 'o3', text: 'C' },
        ],
        correct_option_ids: ['o1', 'o3'],
      },
    })
    assert.deepEqual([...multi], ['o1', 'o3'])

    const tf = correctOptionIdSet({
      ...base,
      kind: 'true_false',
      payload: { correct_answer: true },
    })
    assert.deepEqual([...tf], [])
  })
})
