import { Navigate, Outlet, Route, Routes, useLocation, Link } from 'react-router'
import { AccountStatus } from './AccountStatus'
import { sections, type Section } from './sections'
import { Navigation } from '../shared/ui/Navigation'
import { ComponentPreview } from './ComponentPreview'

function SectionPage({ section }: { section: Section }) {
  return (
    <section className="section-page" aria-labelledby="page-title">
      <div className="section-heading">
        <h1 id="page-title">{section.label}</h1>
        <p>{section.description}</p>
      </div>
      <div className="future-panel">
        <div className="future-mark" aria-hidden="true"><span /><span /><span /><span /><span /></div>
        <h2>Раздел готовится</h2>
        <p>Пока эта функция доступна в текущем интерфейсе. Новый раздел появится здесь после переноса.</p>
        <a href="/" className="legacy-link">Открыть текущий интерфейс</a>
      </div>
    </section>
  )
}

function AccountPage() {
  return (
    <section className="section-page" aria-labelledby="page-title">
      <div className="section-heading"><h1 id="page-title">Аккаунт</h1></div>
      <div className="future-panel">
        <h2>Вход в новом интерфейсе появится позже</h2>
        <p>Сейчас войти и управлять аккаунтом можно в текущем интерфейсе.</p>
        <a href="/" className="legacy-link">Открыть текущий интерфейс</a>
      </div>
    </section>
  )
}

function Shell() {
  const { pathname } = useLocation()
  const activeSection = sections.find(({ path }) => pathname === path)
  const title = activeSection?.label ?? (pathname === '/account' ? 'Аккаунт' : import.meta.env.DEV && pathname === '/components' ? 'Компоненты' : 'Страница не найдена')

  return (
    <div className="app-layout">
      <a className="skip-link" href="#main-content">К содержимому</a>
      <Navigation variant="sidebar" items={sections} />
      <div className="main-shell">
        <header className="app-header">
          <div className="header-title"><span className="header-kicker">Music Manager</span><span>{title}</span></div>
          <AccountStatus />
        </header>
        <main className="main-content" id="main-content" tabIndex={-1}><Outlet /></main>
      </div>
      <Navigation variant="bottom" items={sections} />
    </div>
  )
}

function NotFound() {
  return <section className="section-page"><h1>Страница не найдена</h1><Link className="legacy-link" to="/downloads">Перейти к разделам</Link></section>
}

export function App() {
  return (
    <Routes>
      <Route element={<Shell />}>
        <Route index element={<Navigate to="/downloads" replace />} />
        {sections.map((section) => <Route key={section.path} path={section.path} element={<SectionPage section={section} />} />)}
        <Route path="/account" element={<AccountPage />} />
        {import.meta.env.DEV && <Route path="/components" element={<ComponentPreview />} />}
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
