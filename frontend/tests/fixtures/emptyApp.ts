import type { Page } from '@playwright/test'

export async function mockEmptyApp(page: Page) {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: true, email: 'admin@example.test', login: 'admin@example.test', role: 'admin', user: { id: 'admin-test', email: 'admin@example.test', role: 'admin' } } }))
  await page.route(/^https?:\/\/[^/]+\/downloads(?:\?|$)/, (route) => route.request().resourceType() === 'document' ? route.continue() : route.fulfill({ json: [] }))
  await page.route('**/api/audit/summary', (route) => route.fulfill({ json: {
    total_tracks: 0, total_albums: 0, missing_lyrics_count: 0, missing_covers_count: 0,
    duplicates_count: 0, incomplete_albums_count: 0, invalid_paths_count: 0,
    non_en_genres_count: 0, tag_issues_count: 0,
  } }))
  await page.route('**/api/audit/missing-lyrics/progress', (route) => route.fulfill({ json: { is_running: false, total: 0, current: 0, found: 0, failed: 0 } }))
  await page.route('**/api/audit/missing-covers/progress', (route) => route.fulfill({ json: { is_running: false, total: 0, current: 0, found: 0, failed: 0 } }))
  await page.route('**/api/radar/feed?*', (route) => route.fulfill({ json: { items: [], total: 0, page: 1, limit: 20, unread: 0, version: 'empty' } }))
  await page.route('**/api/radar/unread-count', (route) => route.fulfill({ json: { unread: 0 } }))
  await page.route('**/api/radar/progress', (route) => route.fulfill({ json: { is_running: false, current_index: 0, total_artists: 0, current_artist: '', started_at: '', new_releases_found: 0, last_error: '' } }))
  await page.route(/\/files(?:\?|$)/, (route) => route.fulfill({ json: {
    current_path: '', parent_path: null, breadcrumbs: [{ name: 'Корень', path: '' }],
    items: [], total_directories: 0, total_files: 0,
  } }))
}
