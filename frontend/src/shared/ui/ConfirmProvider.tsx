import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react'
import { Button } from './Button'
import { Modal } from './Dialog'

export type ConfirmOptions = {
  title?: string
  message: string
  description?: string
  confirmLabel?: string
  cancelLabel?: string
  destructive?: boolean
}
type PendingConfirm = { id: number; options: ConfirmOptions; resolve: (accepted: boolean) => void }
type ConfirmFn = (options: ConfirmOptions | string) => Promise<boolean>
const ConfirmContext = createContext<ConfirmFn | null>(null)

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [active, setActive] = useState<PendingConfirm | null>(null)
  const activeRef = useRef<PendingConfirm | null>(null)
  const queue = useRef<PendingConfirm[]>([])
  const nextID = useRef(0)
  const confirm = useCallback<ConfirmFn>((input) => new Promise((resolve) => {
    const options = typeof input === 'string' ? { message: input } : input
    const request = { id: ++nextID.current, options, resolve }
    if (!activeRef.current) { activeRef.current = request; setActive(request) }
    else queue.current.push(request)
  }), [])
  const settle = useCallback((accepted: boolean) => {
    const current = activeRef.current
    if (!current) return
    current.resolve(accepted)
    const next = queue.current.shift() ?? null
    activeRef.current = next
    setActive(next)
  }, [])
  return <ConfirmContext.Provider value={confirm}>
    {children}
    <Modal open={active !== null} onOpenChange={(open) => { if (!open) settle(false) }}
      title={active?.options.title ?? 'Подтверждение действия'} description={active?.options.description}>
      <div className="ui-confirm-body">
        <p className="ui-confirm-message">{active?.options.message ?? ''}</p>
        <div className="ui-confirm-actions">
          <Button variant="default" onClick={() => settle(false)}>{active?.options.cancelLabel ?? 'Нет'}</Button>
          <Button variant={active?.options.destructive ? 'danger' : 'primary'} onClick={() => settle(true)}>
            {active?.options.confirmLabel ?? 'Да'}
          </Button>
        </div>
      </div>
    </Modal>
  </ConfirmContext.Provider>
}
export function useConfirm(): ConfirmFn {
  const confirm = useContext(ConfirmContext)
  if (!confirm) throw new Error('useConfirm must be used inside ConfirmProvider')
  return confirm
}
