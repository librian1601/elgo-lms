import type { I18nContextValue } from '../../../core/i18n/index.ts'
import { invalidField } from '../utils/format.ts'
import { describePackageProblem } from './imscpLogic.ts'

/** Turns a refused package into a message at the file field; other errors stay as they are. */
export function explainPackageError(error: unknown, t: I18nContextValue['t']): unknown {
  const problem = describePackageProblem(error)
  if (problem === null) {
    return error
  }
  const text = t(problem.key)
  return invalidField('file', problem.subject === null ? text : `${text} (${problem.subject})`)
}
