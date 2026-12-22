import type { TranslationKey } from '../../../core/i18n/locales/id.ts'

/** The ways questions leave a category, other than being deleted. */
export type BankMove = 'moveQuestions' | 'editQuestion' | 'moveCategory' | 'deleteCategory'

const POOL_SHORTAGE_KEYS: Readonly<Record<BankMove, TranslationKey>> = {
  moveQuestions: 'quiz.bank.moveRandomPool',
  editQuestion: 'quiz.questionDialog.moveRandomPool',
  moveCategory: 'quiz.categories.moveRandomPool',
  deleteCategory: 'quiz.categories.deleteRandomPool',
}

/**
 * Messages by error code for a request that would take questions out of a
 * category which the random slots of an active quiz draw from.
 */
export function bankMoveErrors(
  move: BankMove,
  t: (key: TranslationKey) => string,
): Readonly<Record<string, string>> {
  return { random_pool_shortage: t(POOL_SHORTAGE_KEYS[move]) }
}
