import { keepPreviousData, useInfiniteQuery, useMutation } from '@tanstack/react-query'
import { triggerBlobDownload } from '../../courses/utils/courseTransfer.ts'
import { exportAuditLogs, listAuditLogs } from './api.ts'
import { isRangeReversed } from './auditLogs.ts'
import type { AuditFilters } from './auditLogs.ts'

export function useAuditLogsQuery(filters: AuditFilters) {
  return useInfiniteQuery({
    queryKey: ['admin', 'audit-logs', filters] as const,
    queryFn: ({ pageParam, signal }) => listAuditLogs(filters, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor ?? null,
    enabled: !isRangeReversed(filters),
    // Changing a filter keeps the last result on screen until the next arrives.
    placeholderData: keepPreviousData,
  })
}

export function useExportAuditLogsMutation() {
  return useMutation<void, Error, AuditFilters>({
    mutationFn: async (filters) => {
      const file = await exportAuditLogs(filters)
      triggerBlobDownload(file.blob, file.filename ?? 'elgo-audit-logs.csv')
    },
  })
}
