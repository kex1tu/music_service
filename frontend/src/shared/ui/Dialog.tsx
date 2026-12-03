import type { ReactElement, ReactNode } from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'

type DialogProps = { trigger: ReactElement; title: string; description: string; children: ReactNode }

export function Dialog({ trigger, title, description, children }: DialogProps) {
  return <DialogPrimitive.Root>
    <DialogPrimitive.Trigger asChild>{trigger}</DialogPrimitive.Trigger>
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="ui-dialog-overlay" />
      <DialogPrimitive.Content className="ui-dialog-content">
        <div className="ui-dialog-header">
          <div>
            <DialogPrimitive.Title className="ui-dialog-title">{title}</DialogPrimitive.Title>
            <DialogPrimitive.Description className="ui-dialog-description">{description}</DialogPrimitive.Description>
          </div>
          <DialogPrimitive.Close className="ui-icon-button" aria-label="Закрыть"><X size={18} aria-hidden="true" /></DialogPrimitive.Close>
        </div>
        {children}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  </DialogPrimitive.Root>
}
