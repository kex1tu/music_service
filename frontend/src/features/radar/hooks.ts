import { useIsMutating, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { downloadsApi, radarApi, type RadarArtist, type RadarProgress, type RadarRelease, type RadarStatus } from '../../shared/api'
import { progressInterval, unwrap } from './model'

export const progressKey = ['radar', 'progress'] as const
const lastProgressKey = ['radar', 'last-progress'] as const
const startedKey = ['radar', 'scan-started'] as const
const failuresKey = ['radar', 'progress-failures'] as const
const writeKey = ['radar', 'write'] as const
const dataKey = ['radar', 'data'] as const

export class RadarDownloadConflict extends Error {}

export function refreshRadar(client: QueryClient) {
  return client.invalidateQueries({ queryKey: dataKey })
}

export function useRadarProgress(enabled: boolean, monitor = false) {
  const client = useQueryClient()
  return useQuery({
    queryKey: progressKey,
    // Only the shell monitor owns automatic progress requests. Page and dialog
    // observers subscribe to the same cache without refetching on mount.
    enabled: enabled && monitor,
    queryFn: async ({ signal }) => {
      const response = await radarApi.progress(signal)
      if (!response.ok) {
        if (!signal.aborted) client.setQueryData(failuresKey, (old: number | undefined) => (old ?? 0) + 1)
        throw new Error(response.error.message)
      }
      client.setQueryData(failuresKey, 0)
      const result = response.data
      const previous = client.getQueryData<RadarProgress>(lastProgressKey)
      const started = client.getQueryData<boolean>(startedKey)
      client.setQueryData(lastProgressKey, result)
      if (!result.is_running && (started || previous?.is_running)) {
        client.setQueryData(startedKey, false)
        void refreshRadar(client)
      }
      return result
    },
    retry: false,
    refetchInterval: monitor ? (query) => progressInterval(
      query.state.data?.is_running,
      query.state.status === 'error',
      client.getQueryData<boolean>(startedKey) === true,
      client.getQueryData<number>(failuresKey) ?? 0,
    ) : false,
    refetchIntervalInBackground: true,
  })
}

export function useRadarWrites() {
  const client = useQueryClient()
  const busy = useIsMutating({ mutationKey: writeKey }) > 0
  const mutation = useMutation({
    mutationKey: writeKey,
    mutationFn: (operation: () => Promise<void>) => operation(),
    retry: false,
    onSettled: async () => { await refreshRadar(client) },
  })
  const execute = async (operation: () => Promise<void>) => {
    if (client.isMutating({ mutationKey: writeKey })) throw new Error('Дождитесь завершения текущего действия')
    await mutation.mutateAsync(operation)
  }
  const observeScan = async () => {
    // A failed HTTP response does not prove that the server did not start or cancel the scan.
    await client.cancelQueries({ queryKey: progressKey, exact: true })
    client.setQueryData(startedKey, true)
    await client.invalidateQueries({ queryKey: progressKey })
  }
  const scan = (artist?: RadarArtist) => execute(async () => {
    if (client.getQueryData<RadarProgress>(progressKey)?.is_running) throw new Error('Сканирование уже выполняется')
    if (artist) {
      try { await unwrap(radarApi.scan(artist)) }
      finally { await observeScan() }
      return
    }
    try {
      const result = await unwrap(radarApi.scan())
      if (!('status' in result) || result.status !== 'started') throw new Error('Сервер не подтвердил запуск сканирования')
    } finally {
      await observeScan()
    }
  })
  const cancel = () => execute(async () => {
    try {
      await unwrap(radarApi.cancel())
    } finally {
      await observeScan()
    }
  })
  const setStatus = (release: RadarRelease, status: RadarStatus) => execute(async () => {
    await unwrap(radarApi.status(release.id, status))
  })
  const download = (release: RadarRelease, previousJobID?: string) => execute(async () => {
    if (!release.source_url) throw new Error('У релиза нет ссылки на источник')
    try {
      // The server creates or reuses the durable job and updates the radar
      // status in one transaction. Repeating this request is safe on reload.
      const response = await downloadsApi.createJob({
        url: release.source_url, source: 'auto', radar_release_id: release.id,
        radar_retry_job_id: previousJobID,
      })
      if (!response.ok) {
        if (response.error.kind === 'http' && response.error.status === 409) {
          throw new RadarDownloadConflict(response.error.message)
        }
        throw new Error(response.error.message)
      }
    } finally {
      void client.invalidateQueries({ queryKey: ['queue'] })
      void client.invalidateQueries({ queryKey: ['downloads'] })
    }
  })
  const saveLinks = (artist: RadarArtist, links: Parameters<typeof radarApi.links>[1]) => execute(async () => {
    await unwrap(radarApi.links(artist, links))
  })
  return { busy, scan, cancel, download, setStatus, saveLinks }
}
