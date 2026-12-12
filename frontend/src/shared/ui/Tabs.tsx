import type { ReactNode } from 'react'
import * as TabsPrimitive from '@radix-ui/react-tabs'

type Tab = { value: string; label: string; content: ReactNode }
type TabsProps = { tabs: Tab[]; defaultValue: string; label: string }

export function Tabs({ tabs, defaultValue, label }: TabsProps) {
  return <TabsPrimitive.Root className="ui-tabs" defaultValue={defaultValue}>
    <TabsPrimitive.List className="ui-tabs-list" aria-label={label}>
      {tabs.map((tab) => <TabsPrimitive.Trigger key={tab.value} value={tab.value} className="ui-tab">{tab.label}</TabsPrimitive.Trigger>)}
    </TabsPrimitive.List>
    {tabs.map((tab) => <TabsPrimitive.Content key={tab.value} value={tab.value} className="ui-tab-content">{tab.content}</TabsPrimitive.Content>)}
  </TabsPrimitive.Root>
}
