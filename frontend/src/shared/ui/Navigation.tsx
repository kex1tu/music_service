import type { LucideIcon } from 'lucide-react'
import { NavLink } from 'react-router'

type NavItem = { path: string; label: string; icon: LucideIcon }

export function Navigation({ variant, items }: { variant: 'sidebar' | 'bottom'; items: readonly NavItem[] }) {
  return (
    <nav className={`app-navigation app-navigation--${variant}`} aria-label={variant === 'sidebar' ? 'Основная навигация' : 'Нижняя навигация'}>
      {variant === 'sidebar' && <div className="brand"><div className="brand-symbol" aria-hidden="true">♫</div><div><strong>Music Manager</strong><small>Моя музыка</small></div></div>}
      <div className="nav-items">
        {items.map(({ path, label, icon: Icon }) => {
          return <NavLink key={path} to={path} className={({ isActive }) => `nav-link${isActive ? ' is-active' : ''}`}>
            <Icon aria-hidden="true" size={19} strokeWidth={1.8} />
            <span>{label === 'SoundCloud' ? <>Sound<wbr />Cloud</> : label}</span>
          </NavLink>
        })}
      </div>
      {variant === 'sidebar' && <div className="sidebar-foot">Новый интерфейс в разработке</div>}
    </nav>
  )
}
