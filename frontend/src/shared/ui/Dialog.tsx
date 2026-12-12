import type { ReactElement, ReactNode } from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'

type DialogProps = { trigger: ReactElement; title: string; description: string; children: ReactNode }

export function Dialog({ trigger, title, description, children }: DialogProps) {
  return (
    <DialogPrimitive.Root>
      <DialogPrimitive.Trigger asChild>{trigger}</DialogPrimitive.Trigger>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="ui-dialog-overlay" />
        <DialogPrimitive.Content className="ui-dialog-content">
          <div className="ui-dialog-header">
            <div>
              <DialogPrimitive.Title className="ui-dialog-title">{title}</DialogPrimitive.Title>
              <DialogPrimitive.Description className="ui-dialog-description">{description}</DialogPrimitive.Description>
            </div>
            <DialogPrimitive.Close className="ui-icon-button" aria-label="Закрыть">
              <X size={18} aria-hidden="true" />
            </DialogPrimitive.Close>
          </div>
          {children}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

type ModalProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description?: string
  size?: 'default' | 'large'
  preventClose?: boolean
  onCloseAutoFocus?: (event: Event) => void
  children: ReactNode
}

export function Modal({
  open,
  onOpenChange,
  title,
  description,
  size = 'default',
  preventClose = false,
  onCloseAutoFocus,
  children,
}: ModalProps) {
  return (
    <DialogPrimitive.Root open={open} onOpenChange={preventClose ? undefined : onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="ui-dialog-overlay" />
        <DialogPrimitive.Content
          className={`ui-dialog-content ${size === 'large' ? 'ui-dialog-content--large' : ''}`}
          onCloseAutoFocus={onCloseAutoFocus}
          onEscapeKeyDown={preventClose ? (event) => event.preventDefault() : undefined}
          onPointerDownOutside={preventClose ? (event) => event.preventDefault() : undefined}
        >
          <div className="ui-dialog-header">
            <div className="ui-dialog-heading">
              <DialogPrimitive.Title className="ui-dialog-title">{title}</DialogPrimitive.Title>
              {description ? (
                <DialogPrimitive.Description className="ui-dialog-description">{description}</DialogPrimitive.Description>
              ) : (
                <DialogPrimitive.Description className="sr-only">{title}</DialogPrimitive.Description>
              )}
            </div>
            <DialogPrimitive.Close
              className="ui-icon-button"
              aria-label="Закрыть"
              disabled={preventClose}
            >
              <X size={18} aria-hidden="true" />
            </DialogPrimitive.Close>
          </div>
          {children}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
