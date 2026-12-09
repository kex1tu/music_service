import { useIsMutating, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { downloadsApi, radarApi, type RadarArtist, type RadarProgress, type RadarRelease, type RadarStatus } from '../../shared/api'
import { matchingQueueJob, progressInterval, unwrap } from './model'

export const progressKey = ['radar', 'progress'] as const
const lastProgressKey = ['radar', 'last-progress'] as const
const startedKey = ['radar', 'scan-started'] as const
const writeKey = ['radar', 'write'] as const
const dataKey = ['radar', 'data'] as const
const receiptKey = (id: number) => ['radar', 'queue-receipt', id] as const
type Receipt = 'queued' | 'uncertain'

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
      const result = await unwrap(radarApi.progress(signal))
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
      await unwrap(radarApi.scan(artist))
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
  const download = (release: RadarRelease) => execute(async () => {
    const key = receiptKey(release.id)
    let receipt = client.getQueryData<Receipt>(key)
    if (receipt !== 'queued') {
      if (!release.source_url) throw new Error('У релиза нет ссылки на источник')
      const jobs = await unwrap(downloadsApi.listJobs())
      if (matchingQueueJob(jobs, release.source_url)) {
        receipt = 'queued'
        client.setQueryData<Receipt>(key, receipt)
      } else if (receipt === 'uncertain') {
        throw new Error('Результат постановки в очередь неизвестен. Задача пока не найдена; проверьте раздел загрузок.')
      }
    }
    if (!receipt) {
      if (!release.source_url) throw new Error('У релиза нет ссылки на источник')
      const result = await downloadsApi.createJob({ url: release.source_url, source: 'auto' })
      if (!result.ok) {
        if (['network', 'decode', 'server', 'aborted'].includes(result.error.kind)) {
          client.setQueryData<Receipt>(key, 'uncertain')
        }
        throw new Error(result.error.message)
      }
      client.setQueryData<Receipt>(key, 'queued')
      void client.invalidateQueries({ queryKey: ['queue'] })
      void client.invalidateQueries({ queryKey: ['downloads'] })
    }
    try {
      await unwrap(radarApi.status(release.id, 'downloaded'))
      client.removeQueries({ queryKey: key, exact: true })
    } catch (error) {
      throw new Error('Релиз добавлен в очередь, но статус не обновлён. Повторите только обновление статуса: ' +
        (error instanceof Error ? error.message : 'Ошибка сервера'))
    }
  })
  const saveLinks = (artist: RadarArtist, links: Parameters<typeof radarApi.links>[1]) => execute(async () => {
    await unwrap(radarApi.links(artist, links))
  })
  return { busy, scan, cancel, download, setStatus, saveLinks }
}

export function useQueueReceipt(id: number) {
  const client = useQueryClient()
  return useQuery({
    queryKey: receiptKey(id),
    queryFn: () => client.getQueryData<Receipt>(receiptKey(id)) ?? null,
    enabled: false,
    gcTime: Infinity,
  }).data
}
