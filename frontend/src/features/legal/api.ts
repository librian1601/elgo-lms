import { apiRequest } from '../../api/client.ts'
import { isLegalPage, isLegalPageList } from './guards.ts'
import type { LegalPage, LegalPageList, LegalPageSlug, UpdateLegalPageRequest } from './types.ts'

export function getPublicLegalPage(
  slug: LegalPageSlug,
  signal?: AbortSignal,
): Promise<LegalPage> {
  return apiRequest<LegalPage>(`/api/v1/site/legal/${encodeURIComponent(slug)}`, {
    signal,
    validate: isLegalPage,
  })
}

export function listAdminLegalPages(signal?: AbortSignal): Promise<LegalPageList> {
  return apiRequest<LegalPageList>('/api/v1/admin/site/legal', {
    auth: true,
    signal,
    validate: isLegalPageList,
  })
}

export function updateAdminLegalPage(
  slug: LegalPageSlug,
  body: UpdateLegalPageRequest,
): Promise<LegalPage> {
  return apiRequest<LegalPage>(`/api/v1/admin/site/legal/${encodeURIComponent(slug)}`, {
    method: 'PUT',
    auth: true,
    jsonBody: body,
    validate: isLegalPage,
  })
}
