import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, Navigate, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router'
import {
  AUTH_QUERY_KEY,
  AccountPage,
  sanitizeReturnTo,
} from '../features/auth'
import { DownloadsPage } from '../features/downloader'
import { RadarPage, RadarReleasePage, RadarMonitor } from '../features/radar/RadarPage'
import { AuditPage } from '../features/audit/AuditPage'
import { AuditBackgroundMonitor } from '../features/audit/AuditBackgroundMonitor'
import { LibraryPage } from '../features/library/LibraryPage'
import { SoundCloudDetailsPage } from '../features/soundcloud/SoundCloudDetailsPage'
import { SoundCloudPage } from '../features/soundcloud/SoundCloudPage'
import { registerUnauthorizedHandler, type ApiResult, type AuthSession } from '../shared/api'
import { Navigation } from '../shared/ui/Navigation'
import { AccountStatus } from './AccountStatus'
import { ComponentPreview } from './ComponentPreview'
import { GridExperiment } from './GridExperiment'
import { sections, type Section } from './sections'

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

function Shell() {
  const { pathname, search, hash } = useLocation()
  const normalizedPath = pathname.replace(/\/+$/, '') || '/'
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isAudit = normalizedPath === '/audit' || normalizedPath.startsWith('/audit/')
  const [visitedAudit, setVisitedAudit] = useState(false)
  useEffect(() => {
    if (isAudit) setVisitedAudit(true)
    if (normalizedPath === '/account') setVisitedAudit(false)
  }, [isAudit, normalizedPath])

  useEffect(() => {
    const currentPath = `${pathname}${search}${hash}`
    return registerUnauthorizedHandler(() => {
      const clearedSession: ApiResult<AuthSession> = {
        ok: true,
        data: { authenticated: false, login: '' },
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, clearedSession)
      void queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== 'auth',
      })

      if (normalizedPath !== '/account') {
        navigate('/account', {
          replace: true,
          state: { from: sanitizeReturnTo(currentPath), reason: 'unauthorized' },
        })
      }
    })
  }, [hash, navigate, normalizedPath, pathname, queryClient, search])

  const activeSection = sections.find(({ path }) => normalizedPath === path || normalizedPath.startsWith(`${path}/`))
  const title = activeSection?.label ?? (normalizedPath === '/account' ? 'Аккаунт' : import.meta.env.DEV && normalizedPath === '/components' ? 'Компоненты' : import.meta.env.DEV && normalizedPath === '/grid-lab' ? 'Эксперимент грида' : 'Страница не найдена')

  return (
    <div className="app-layout">
      <RadarMonitor />
      <AuditBackgroundMonitor enabled={visitedAudit && !isAudit && normalizedPath !== "/account"} />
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
        <Route path="/downloads" element={<DownloadsPage />} />
        <Route path="/library" element={<LibraryPage />} />
        <Route path="/radar" element={<RadarPage />} />
        <Route path="/radar/releases/:id" element={<RadarReleasePage />} />
        <Route path="/audit/:category?" element={<AuditPage />} />
        <Route path="/soundcloud" element={<SoundCloudPage />} />
        <Route path="/soundcloud/details" element={<SoundCloudDetailsPage />} />
        {sections
          .filter((section) => section.path !== '/downloads' && section.path !== '/soundcloud' && section.path !== '/library' && section.path !== '/audit' && section.path !== '/radar')
          .map((section) => (
            <Route key={section.path} path={section.path} element={<SectionPage section={section} />} />
          ))}
        <Route path="/account" element={<AccountPage />} />
        {import.meta.env.DEV && <Route path="/components" element={<ComponentPreview />} />}
        {import.meta.env.DEV && <Route path="/grid-lab" element={<GridExperiment />} />}
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
