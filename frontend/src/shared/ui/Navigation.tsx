import type { LucideIcon } from 'lucide-react'
import { PanelLeftClose, PanelLeftOpen } from 'lucide-react'
import { NavLink } from 'react-router'
import logo from '../../assets/branding/logo-horizontal-dark.svg'
import symbol from '../../assets/branding/symbol-dark.svg'

type NavItem = { path: string; label: string; icon: LucideIcon }

export function Navigation({ variant, items, collapsed = false, onToggleCollapsed }: { variant: 'sidebar' | 'bottom'; items: readonly NavItem[]; collapsed?: boolean; onToggleCollapsed?: () => void }) {
  return (
    <nav className={`app-navigation app-navigation--${variant}`} aria-label={variant === 'sidebar' ? 'Основная навигация' : 'Нижняя навигация'}>
      {variant === 'sidebar' && <><div className="brand" role="img" aria-label="Music Manager"><img className="brand-symbol" src={symbol} alt="" width={34} height={34} /><img className="brand-logo" src={logo} alt="" width={818} height={256} /></div><button type="button" className="sidebar-collapse" aria-label={collapsed ? 'Развернуть меню' : 'Свернуть меню'} title={collapsed ? 'Развернуть меню' : 'Свернуть меню'} aria-expanded={!collapsed} onClick={onToggleCollapsed}>{collapsed ? <PanelLeftOpen aria-hidden="true" size={19} /> : <PanelLeftClose aria-hidden="true" size={19} />}<span>{collapsed ? 'Развернуть' : 'Свернуть'}</span></button></>}
      <div className="nav-items">
        {items.map(({ path, label, icon: Icon }) => {
          return <NavLink key={path} to={path} aria-label={collapsed && variant === 'sidebar' ? label : undefined} title={collapsed && variant === 'sidebar' ? label : undefined} className={({ isActive }) => `nav-link${isActive ? ' is-active' : ''}`}>
            <Icon aria-hidden="true" size={19} strokeWidth={1.8} />
            <span>{label === 'SoundCloud' ? <>Sound<wbr />Cloud</> : label}</span>
          </NavLink>
        })}
      </div>
      {variant === 'sidebar' && <div className="sidebar-foot">Новый интерфейс в разработке</div>}
    </nav>
  )
}
