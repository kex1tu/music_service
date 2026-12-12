import type { ReactElement } from 'react'
import * as MenuPrimitive from '@radix-ui/react-dropdown-menu'

type MenuItem = { label: string; onSelect: () => void; disabled?: boolean }
type DropdownMenuProps = { trigger: ReactElement; label: string; items: MenuItem[] }

export function DropdownMenu({ trigger, label, items }: DropdownMenuProps) {
  return <MenuPrimitive.Root>
    <MenuPrimitive.Trigger asChild>{trigger}</MenuPrimitive.Trigger>
    <MenuPrimitive.Portal>
      <MenuPrimitive.Content className="ui-menu" align="start" sideOffset={6} aria-label={label}>
        {items.map((item) => <MenuPrimitive.Item key={item.label} className="ui-menu-item" disabled={item.disabled} onSelect={item.onSelect}>{item.label}</MenuPrimitive.Item>)}
      </MenuPrimitive.Content>
    </MenuPrimitive.Portal>
  </MenuPrimitive.Root>
}
