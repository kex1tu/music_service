import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { describe, expect, it, vi } from 'vitest'

type Track = { path: string; filename: string }
type Group = { key: string; title: string; artist: string; tracks: Track[] }
type LegacyApp = {
  activeModal: string | null
  deleteConfirmBusy: boolean
  deleteConfirmData: { duplicateResolution?: unknown } | null
  toast: (message: string, level: string) => void
  executeDeleteConfirm: () => Promise<void>
}
type LegacyAudit = {
  promptDeleteDuplicate: (group: Group, track: Track) => void
  fixDuplicateGroup: (group: Group) => Promise<void>
  fixAllDuplicates: () => Promise<void>
  loadDuplicates?: () => Promise<void>
  loadSummary?: () => Promise<void>
}

const legacy = (path: string) => readFileSync(new URL('../../../../web/' + path, import.meta.url), 'utf8')
const group: Group = {
  key: 'Album::intro', title: 'Intro', artist: 'Artist',
  tracks: [{ path: 'Album/one.mp3', filename: 'one.mp3' }, { path: 'Album/two.mp3', filename: 'two.mp3' }],
}

function setup(result: { success: boolean; deleted_count: number; review_groups: number; errors: string[] }) {
  const stores = new Map<string, unknown>()
  const listeners = new Map<string, () => void>()
  const raw = vi.fn(async () => ({ ok: true, json: async () => result }))
  const deleteFile = vi.fn()
  const toast = vi.fn()
  const scopeWindow = {
    api: { raw, files: { delete: deleteFile, deleteBatch: deleteFile } },
    dispatchEvent: vi.fn(),
    AuditFixes: undefined as unknown as LegacyAudit,
  }
  const scope = {
    window: scopeWindow,
    document: { addEventListener: (name: string, fn: () => void) => listeners.set(name, fn) },
    Alpine: {
      store(name: string, value?: unknown) {
        if (value !== undefined) stores.set(name, value)
        return stores.get(name)
      },
    },
    CustomEvent: class { constructor(public type: string, public options: unknown) {} },
    console,
  }
  runInNewContext(legacy('static/js/store/app_store.js'), scope)
  listeners.get('alpine:init')?.()
  runInNewContext(legacy('static/js/audit/fixes.js'), scope)
  const app = stores.get('app') as LegacyApp
  app.toast = toast
  scopeWindow.AuditFixes.loadDuplicates = vi.fn(async () => {})
  scopeWindow.AuditFixes.loadSummary = vi.fn(async () => {})
  return { app, audit: scopeWindow.AuditFixes, raw, toast, deleteFile }
}

describe('legacy audit duplicate confirmation', () => {
  it('uses the group-aware endpoint rather than ordinary deletion', async () => {
    const { app, audit, raw, toast, deleteFile } = setup({
      success: false, deleted_count: 0, review_groups: 1, errors: ['stale group'],
    })
    expect(legacy('templates/components/audit_duplicates.html')).toContain('promptDeleteDuplicate(grp, trk)')
    audit.promptDeleteDuplicate(group, group.tracks[1])
    expect(app.activeModal).toBe('delete_confirm')
    expect(app.deleteConfirmData?.duplicateResolution).toEqual({
      group_key: group.key, keep_path: group.tracks[0].path, paths_to_delete: [group.tracks[1].path],
    })
    await app.executeDeleteConfirm()
    expect(raw).toHaveBeenCalledTimes(1)
    expect(raw).toHaveBeenCalledWith('/api/audit/duplicates/resolve', expect.objectContaining({
      method: 'POST',
      body: JSON.stringify({ group_key: group.key, keep_path: group.tracks[0].path, paths_to_delete: [group.tracks[1].path] }),
    }))
    expect(deleteFile).not.toHaveBeenCalled()
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('stale group'), 'error')
  })

  it('initializes the confirmation guard and prevents duplicate submission while awaiting the server', async () => {
    const { app, audit, raw } = setup({ success: true, deleted_count: 1, review_groups: 0, errors: [] })
    expect(legacy('templates/modals/confirmations.html')).toContain(':disabled="$store.app.deleteConfirmBusy || !$store.app.deleteConfirmData"')
    audit.promptDeleteDuplicate(group, group.tracks[1])
    expect(app.deleteConfirmBusy).toBe(false)
    const pending = app.executeDeleteConfirm()
    expect(app.deleteConfirmBusy).toBe(true)
    await app.executeDeleteConfirm()
    expect(raw).toHaveBeenCalledTimes(1)
    await pending
    expect(app.deleteConfirmBusy).toBe(false)
  })

  it('releases the confirmation guard after a network error and permits retry', async () => {
    const { app, audit, raw, toast } = setup({ success: true, deleted_count: 1, review_groups: 0, errors: [] })
    raw.mockRejectedValueOnce(new Error('network failure'))
    audit.promptDeleteDuplicate(group, group.tracks[1])
    await app.executeDeleteConfirm()
    expect(app.deleteConfirmBusy).toBe(false)
    expect(app.activeModal).toBe('delete_confirm')
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('network failure'), 'error')
    await app.executeDeleteConfirm()
    expect(raw).toHaveBeenCalledTimes(2)
    expect(app.deleteConfirmBusy).toBe(false)
    expect(app.activeModal).toBe(null)
  })

  it('shows conflicts as warnings instead of successful deletion', async () => {
    const { app, audit, toast } = setup({ success: true, deleted_count: 0, review_groups: 1, errors: [] })
    audit.promptDeleteDuplicate(group, group.tracks[1])
    await app.executeDeleteConfirm()
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('ручной проверки'), 'warning')
  })

  it('shows legacy group and bulk API errors despite HTTP 200', async () => {
    const { audit, toast } = setup({ success: false, deleted_count: 0, review_groups: 0, errors: ['stale group'] })
    await audit.fixDuplicateGroup({ ...group })
    await audit.fixAllDuplicates()
    expect(toast.mock.calls.filter(call => call[1] === 'error')).toHaveLength(2)
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('stale group'), 'error')
  })
})
