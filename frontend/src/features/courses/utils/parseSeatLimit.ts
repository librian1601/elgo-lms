import { ApiError } from '../../../api/types.ts'

/** Reads the optional seat limit; null means unlimited. */
export function parseSeatLimit(input: string): number | null {
  if (input.trim() === '') {
    return null
  }
  const value = Number(input)
  if (!Number.isInteger(value) || value < 1) {
    throw new ApiError(400, 'validation_failed', 'Periksa isian yang ditandai.', {
      max_students: 'Isi dengan bilangan bulat minimal 1, atau kosongkan.',
    })
  }
  return value
}
