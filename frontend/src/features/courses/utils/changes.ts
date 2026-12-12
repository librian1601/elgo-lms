type PlainRecord = Readonly<Record<string, unknown>>

function isPlainRecord(value: unknown): value is PlainRecord {
  return (
    typeof value === 'object' && value !== null && Object.getPrototypeOf(value) === Object.prototype
  )
}

function differs(current: unknown, initial: unknown): boolean {
  if (Object.is(current, initial)) {
    return false
  }
  if (isPlainRecord(current) && isPlainRecord(initial)) {
    return hasChanges(current, initial)
  }
  return true
}

/**
 * Whether a form's values differ from those it started with. Nested plain
 * objects compare by content; anything else, such as a picked File, by identity.
 */
export function hasChanges<T extends object>(current: T, initial: T): boolean {
  const keys = Object.keys(current) as (keyof T)[]
  return keys.some((key) => differs(current[key], initial[key]))
}
