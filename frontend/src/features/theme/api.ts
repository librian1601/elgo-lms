import { apiRequest } from '../../api/client.ts'
import { isThemeConfig, isThemeLogoUploadResponse } from '../../core/theme/index.ts'
import type {
  ThemeConfig,
  ThemeLogoUploadResponse,
  UpdateThemeRequest,
} from '../../core/theme/index.ts'

export async function updateTheme(payload: UpdateThemeRequest): Promise<ThemeConfig> {
  return apiRequest<ThemeConfig>('/api/v1/theme', {
    method: 'PUT',
    auth: true,
    jsonBody: payload,
    validate: isThemeConfig,
  })
}

export async function resetTheme(): Promise<ThemeConfig> {
  return apiRequest<ThemeConfig>('/api/v1/theme', {
    method: 'DELETE',
    auth: true,
    validate: isThemeConfig,
  })
}

export async function uploadThemeLogo(file: File): Promise<ThemeLogoUploadResponse> {
  const formData = new FormData()
  formData.append('file', file)
  return apiRequest<ThemeLogoUploadResponse>('/api/v1/theme/logo', {
    method: 'POST',
    auth: true,
    body: formData,
    acceptedStatuses: [201],
    validate: isThemeLogoUploadResponse,
  })
}
