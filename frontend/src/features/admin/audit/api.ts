import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { AUDIT_PAGE_SIZE, auditQuery } from './auditLogs.ts'
import type { AuditFilters } from './auditLogs.ts'
import { isAuditLogList } from './guards.ts'
import type { AuditLogList } from './types.ts'

const AUDIT_PATH = '/api/v1/admin/audit-logs'

export function listAuditLogs(
  filters: AuditFilters,
  cursor: string | null,
  signal?: AbortSignal,
): Promise<AuditLogList> {
  const query = auditQuery(filters)
  query.set('limit', String(AUDIT_PAGE_SIZE))
  if (cursor !== null) {
    query.set('cursor', cursor)
  }
  return apiRequest<AuditLogList>(`${AUDIT_PATH}?${query.toString()}`, {
    auth: true,
    signal,
    validate: isAuditLogList,
  })
}

/** Every entry that matches the filters, not only the loaded pages. */
export function exportAuditLogs(filters: AuditFilters): Promise<DownloadedFile> {
  return apiDownload(`${AUDIT_PATH}/export?${auditQuery(filters).toString()}`, { accept: 'text/csv' })
}
