import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import { quizzesEnMessages } from '../../../core/i18n/locales/quizzes.en.ts'
import { quizzesIdMessages } from '../../../core/i18n/locales/quizzes.id.ts'
import { bankMoveErrors } from './bankErrors.ts'
import type { BankMove } from './bankErrors.ts'

const MOVES: readonly BankMove[] = [
  'moveQuestions',
  'editQuestion',
  'moveCategory',
  'deleteCategory',
]

function messagesFrom(dictionary: Readonly<Record<string, string>>): readonly string[] {
  const t = (key: TranslationKey) => dictionary[key] ?? ''
  return MOVES.map((move) => bankMoveErrors(move, t)['random_pool_shortage'] ?? '')
}

describe('bankMoveErrors', () => {
  it('explains a shortage of random questions in Indonesian', () => {
    for (const message of messagesFrom(quizzesIdMessages)) {
      assert.match(message, /tidak dapat/)
      assert.match(message, /masih dibutuhkan slot soal acak pada kuis aktif/)
    }
  })

  it('explains a shortage of random questions in English', () => {
    for (const message of messagesFrom(quizzesEnMessages)) {
      assert.match(message, /cannot/)
      assert.match(message, /random question slots of an active quiz still need/)
    }
  })

  it('says for each action what can be done instead', () => {
    for (const dictionary of [quizzesIdMessages, quizzesEnMessages]) {
      assert.equal(new Set(messagesFrom(dictionary)).size, MOVES.length)
    }
  })

  it('leaves other errors to the screen', () => {
    for (const move of MOVES) {
      assert.deepEqual(Object.keys(bankMoveErrors(move, (key) => key)), ['random_pool_shortage'])
    }
  })
})
