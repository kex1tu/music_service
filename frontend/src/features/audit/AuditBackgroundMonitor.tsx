import { useQuery, useQueryClient } from '@tanstack/react-query'
import { auditApi, type BatchProgress, type CensorshipRuns } from '../../shared/api'

// Remains mounted with the application shell when the audit route unmounts.
// Failed requests never replace the last successful observation.
function useProgressMonitor(kind: 'lyrics' | 'covers', enabled: boolean) {
  const qc = useQueryClient()
  useQuery({
    queryKey: ['audit', kind + '-progress'],
    enabled,
    queryFn: async ({ signal }) => {
      const result = await (kind === 'lyrics' ? auditApi.lyricsProgress(signal) : auditApi.coversProgress(signal))
      if (result.ok) {
        const key = ['audit', 'last-success', kind]
        const previous = qc.getQueryData<BatchProgress>(key)
        qc.setQueryData(key, result.data)
        if (previous?.is_running && !result.data.is_running) {
          void qc.invalidateQueries({ queryKey: ['audit', 'summary'] })
          void qc.invalidateQueries({ queryKey: ['audit', kind] })
          void qc.invalidateQueries({ queryKey: ['library'] })
        }
      }
      return result
    },
    refetchInterval: (query) => query.state.data?.ok && !query.state.data.data.is_running ? 15000 : 2000,
    retry: false,
  })
}

export function AuditBackgroundMonitor({ enabled }: { enabled: boolean }) {
  useProgressMonitor('lyrics', enabled)
  useProgressMonitor('covers', enabled)
  const qc = useQueryClient()
  useQuery({
    queryKey: ['audit', 'censorship', 'runs', ''],
    enabled,
    queryFn: async ({ signal }) => {
      const result = await auditApi.censorshipRuns(undefined, signal)
      if (result.ok) {
        const key = ['audit', 'last-success', 'censorship', '']
        const previous = qc.getQueryData<CensorshipRuns>(key)
        qc.setQueryData(key, result.data)
        if (previous?.active && !result.data.active) {
          void qc.invalidateQueries({ queryKey: ['audit', 'censorship', 'items'] })
        }
      }
      return result
    },
    refetchInterval: (query) => query.state.data?.ok && !query.state.data.data.active ? 15000 : 3000,
    retry: false,
  })
  return null
}
