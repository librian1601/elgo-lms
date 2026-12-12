import { API_BASE_URL } from '../../../api/types.ts'

/** Where the browser loads a user's picture from, given its API path. */
export function avatarSource(url: string | undefined): string | undefined {
  return url === undefined ? undefined : `${API_BASE_URL}${url}`
}
