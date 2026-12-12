import { useIsMutating, useMutation, useQueryClient } from '@tanstack/react-query'

const mutationKey = ['audit', 'write'] as const

export function useAuditWrite() {
  const qc = useQueryClient()
  const busy = useIsMutating({ mutationKey }) > 0
  const mutation = useMutation({
    mutationKey,
    mutationFn: async (operation: () => Promise<void>) => {
      try {
        await operation()
      } finally {
        await Promise.all([
          qc.invalidateQueries({ queryKey: ['audit'] }),
          qc.invalidateQueries({ queryKey: ['library'] }),
          qc.invalidateQueries({ queryKey: ['downloads'] }),
        ])
      }
    },
  })
  return {
    busy,
    isBusy: () => qc.isMutating({ mutationKey }) > 0,
    execute: async (operation: () => Promise<void>, onError: (message: string) => void) => {
      try {
        await mutation.mutateAsync(operation)
      } catch (error) {
        onError(error instanceof Error ? error.message : 'Не удалось выполнить операцию')
      }
    },
  }
}
