import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, Navigate, Outlet, Route, Routes, useLocation } from 'react-router'
import {
  AUTH_QUERY_KEY,
  AccountPage,
  sanitizeReturnTo,
  useSessionQuery,
} from '../features/auth'
import { DownloadsPage } from '../features/downloader'
import { RadarPage, RadarReleasePage, RadarMonitor } from '../features/radar/RadarPage'
import { AuditPage } from '../features/audit/AuditPage'
import { AuditBackgroundMonitor } from '../features/audit/AuditBackgroundMonitor'
import { LibraryPage } from '../features/library/LibraryPage'
import { StagingEditor } from '../features/library/StagingEditor'
import { BackfillEditor } from '../features/library/BackfillEditor'
import { SoundCloudDetailsPage } from '../features/soundcloud/SoundCloudDetailsPage'
import { SoundCloudPage } from '../features/soundcloud/SoundCloudPage'
import { registerUnauthorizedHandler, type ApiResult, type AuthSession } from '../shared/api'
import { Button } from '../shared/ui/Button'
import { Navigation } from '../shared/ui/Navigation'
import { AccountStatus } from './AccountStatus'
import { ComponentPreview } from './ComponentPreview'
import { GridExperiment } from './GridExperiment'
import { sections } from './sections'
import symbol from '../assets/branding/symbol-dark.svg'

function Shell() {
  const { pathname, search, hash } = useLocation()
  const normalizedPath = pathname.replace(/\/+$/, '') || '/'
  const queryClient = useQueryClient()
  const sessionQuery = useSessionQuery()
  const sessionResult = sessionQuery.data
  const signedIn = Boolean(sessionResult?.ok && sessionResult.data.authenticated)
  const isAudit = normalizedPath === '/audit' || normalizedPath.startsWith('/audit/')
  const [visitedAudit, setVisitedAudit] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => window.localStorage.getItem('sidebar-collapsed') === 'true')
  useEffect(() => window.localStorage.setItem('sidebar-collapsed', String(sidebarCollapsed)), [sidebarCollapsed])
  useEffect(() => {
    if (isAudit) setVisitedAudit(true)
    if (normalizedPath === '/account') setVisitedAudit(false)
  }, [isAudit, normalizedPath])

  useEffect(() => {
    return registerUnauthorizedHandler(() => {
      const clearedSession: ApiResult<AuthSession> = {
        ok: true,
        data: { authenticated: false, login: '', email: '', role: '' },
      }
      queryClient.setQueryData(AUTH_QUERY_KEY, clearedSession)
      void queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY })
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== 'auth',
      })

    })
  }, [queryClient])

  const activeSection = sections.find(({ path }) => normalizedPath === path || normalizedPath.startsWith(`${path}/`))
  const title = activeSection?.label ?? (normalizedPath === '/account' ? 'Аккаунт' : import.meta.env.DEV && normalizedPath === '/components' ? 'Компоненты' : import.meta.env.DEV && normalizedPath === '/grid-lab' ? 'Эксперимент грида' : 'Страница не найдена')
  const returnTo = sanitizeReturnTo(`${pathname}${search}${hash}`)
  const sectionContent = !activeSection || signedIn ? <Outlet /> : (
    <section className="section-page" aria-labelledby="page-title">
      {sessionQuery.isPending ? (
        <div className="account-card" role="status">Проверяем сессию…</div>
      ) : !sessionResult || !sessionResult.ok ? (
        <div className="account-card">
          <p className="account-alert" role="alert">Не удалось проверить статус сессии. {sessionResult && !sessionResult.ok ? sessionResult.error.message : 'Сервер недоступен'}</p>
          <Button onClick={() => void sessionQuery.refetch()} loading={sessionQuery.isFetching}>Повторить</Button>
        </div>
      ) : (
        <div className="account-card">
          <p>Для раздела «{title}» требуется вход.</p>
          <Link className="legacy-link" to="/account" state={{ from: returnTo }}>Перейти ко входу</Link>
        </div>
      )}
    </section>
  )

  return (
    <div className={`app-layout${sidebarCollapsed ? ' is-sidebar-collapsed' : ''}`}>
      <RadarMonitor />
      <AuditBackgroundMonitor enabled={visitedAudit && signedIn && !isAudit && normalizedPath !== "/account"} />
      <a className="skip-link" href="#main-content">К содержимому</a>
      <Navigation variant="sidebar" items={sections} collapsed={sidebarCollapsed} onToggleCollapsed={() => setSidebarCollapsed((value) => !value)} />
      <div className="main-shell">
        <header className="app-header">
          <div className="header-brand-title"><img className="header-brand-symbol" src={symbol} alt="Music Service" width={28} height={28} /><div className="header-title"><span className="header-kicker">Music Service</span><h1 id="page-title">{title}</h1></div></div>
          <AccountStatus />
        </header>
        <main className="main-content" id="main-content" tabIndex={-1}>{sectionContent}</main>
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
        <Route path="/library/staging" element={<StagingEditor />} />
        <Route path="/library/backfill" element={<BackfillEditor />} />
        <Route path="/radar" element={<RadarPage />} />
        <Route path="/radar/releases/:id" element={<RadarReleasePage />} />
        <Route path="/audit/:category?" element={<AuditPage />} />
        <Route path="/soundcloud" element={<SoundCloudPage />} />
        <Route path="/soundcloud/details" element={<SoundCloudDetailsPage />} />
        <Route path="/account" element={<AccountPage />} />
        {import.meta.env.DEV && <Route path="/components" element={<ComponentPreview />} />}
        {import.meta.env.DEV && <Route path="/grid-lab" element={<GridExperiment />} />}
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
