import { apiRequest } from '../../api/client.ts'
import { isThemeConfig } from './themeTokens.ts'
import type { ThemeConfig } from './themeTokens.ts'

export const themeQueryKey = ['system', 'theme'] as const

export async function fetchActiveTheme(signal?: AbortSignal): Promise<ThemeConfig> {
  return apiRequest<ThemeConfig>('/api/v1/theme', {
    method: 'GET',
    auth: false,
    signal,
    validate: isThemeConfig,
  })
}
