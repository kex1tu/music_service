import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { expect, it, vi } from 'vitest'

it('legacy selected tag fix sends versions and reports partial success as an error', async () => {
  const toast = vi.fn()
  const raw = vi.fn().mockResolvedValue({
    ok: true,
    json: async () => ({ success: false, fixed_count: 1, total_found: 2, errors: ['stale second track'] }),
  })
  const window = { api: { raw } } as { api: { raw: typeof raw }; AuditTagAudit?: unknown }
  runInNewContext(readFileSync(new URL('../../../../web/static/js/audit/tag_audit.js', import.meta.url), 'utf8'), {
    window, Alpine: { store: () => ({ toast }) }, console: { error: vi.fn() },
  })
  const loadTagIssues = vi.fn().mockResolvedValue(undefined)
  const loadSummary = vi.fn().mockResolvedValue(undefined)
  const store = Object.assign(window.AuditTagAudit as {
    fixSelectedTagIssues: () => Promise<void>; isFixingSelectedTags: boolean
  }, {
    selectedPaths: ['first.mp3', 'second.mp3'],
    tagIssues: [
      { file_path: 'first.mp3', tag_version: 'v1', proposed: { title: 'First' } },
      { file_path: 'second.mp3', tag_version: 'v2', proposed: { title: 'Second' } },
    ],
    loadTagIssues, loadSummary,
  })
  await store.fixSelectedTagIssues()
  expect(raw).toHaveBeenCalledTimes(1)
  expect(raw.mock.calls[0]?.[0]).toBe('/files/audit/tag-issues/fix-selected')
  expect(JSON.parse(raw.mock.calls[0]?.[1].body).items).toEqual([
    { path: 'first.mp3', expected_version: 'v1', title: 'First' },
    { path: 'second.mp3', expected_version: 'v2', title: 'Second' },
  ])
  expect(toast).toHaveBeenLastCalledWith('Исправлено 1 из 2. stale second track', 'error')
  expect(loadTagIssues).toHaveBeenCalledTimes(1)
  expect(loadSummary).toHaveBeenCalledTimes(1)
  expect(store.isFixingSelectedTags).toBe(false)
})
