import { useIsMutating, useMutation, useQueryClient } from '@tanstack/react-query'

const mutationKey = ['audit', 'write'] as const

export function useAuditWrite() {
  const qc = useQueryClient()
  const busy = useIsMutating({ mutationKey }) > 0
  const mutation = useMutation({
    mutationKey,
    mutationFn: (operation: () => Promise<void>) => operation(),
  })
  return {
    busy,
    isBusy: () => qc.isMutating({ mutationKey }) > 0,
    execute: mutation.mutateAsync,
  }
}
