import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  acceptForImportFormat,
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
})
