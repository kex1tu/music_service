import { access, mkdir, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect } from '@playwright/test'
import { test, type RealApp } from './integration/realServer'

async function login(page: import('@playwright/test').Page, app: RealApp) {
  await page.goto(`${app.url}/app/account`)
  await page.getByLabel('Email').fill('admin@example.test')
  await page.getByLabel('Пароль').fill(app.password)
  await page.getByRole('button', { name: 'Войти' }).click()
  await expect(page.getByRole('link', { name: 'Аккаунт: admin@example.test' })).toBeVisible()
}

test('LIB-08/09: React renames a track with its sidecar through Go and then deletes the selected file', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01. Song.mp3' })).toBeVisible()
  await page.getByRole('checkbox', { name: 'Выбрать 01. Song.mp3' }).check()
  await page.getByRole('textbox', { name: 'Шаблон имени' }).fill('{track}. {title} - copy')
  await page.getByRole('button', { name: 'Проверить переименование' }).click()
  await expect(page.getByText('01. Song.mp3 → 01. Song - copy.mp3', { exact: false })).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Подтвердить переименование' }).click()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01. Song - copy.mp3' })).toBeVisible()
  await expect.poll(async () => (await app.file(`${app.folder}/01. Song - copy.mp3`)).subarray(0, 3).toString()).toBe('ID3')
  await expect.poll(async () => (await app.file(`${app.folder}/01. Song - copy.lrc`)).toString()).toContain('Synthetic lyric')
  await expect(access(join(app.music, app.first))).rejects.toThrow()
  await expect(access(join(app.music, `${app.folder}/01. Song.lrc`))).rejects.toThrow()

  await page.getByRole('checkbox', { name: 'Выбрать 01. Song - copy.mp3' }).check()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Удалить выбранные файлы' }).click()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 01. Song - copy.mp3' })).toHaveCount(0)
  await expect(access(join(app.music, `${app.folder}/01. Song - copy.mp3`))).rejects.toThrow()
  await expect(access(join(app.music, `${app.folder}/01. Song - copy.lrc`))).rejects.toThrow()
  expect((await app.file(app.second)).subarray(0, 3).toString()).toBe('ID3')
  await expect.poll(async () => (await app.databaseState()).tracks).toEqual([app.second])
  await page.reload()
  await expect(page.getByRole('checkbox', { name: 'Выбрать 02. Other.mp3' })).toBeVisible()
})

test('LIB-09: React confirms nested and current folder deletion through Go and SQLite', async ({ page, app }) => {
  const nested = `${app.folder}/Nested`
  await mkdir(join(app.music, nested), { recursive: true })
  await writeFile(join(app.music, nested, '01. Copy.mp3'), await app.file(app.first))
  await app.restart()
  await login(page, app)
  await page.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
  const nestedDelete = page.getByRole('button', { name: `Удалить папку ${nested}` })
  await expect(nestedDelete).toBeVisible()
  let deleteRequests = 0
  page.on('request', (request) => { if (request.method() === 'DELETE' && request.url().includes('/api/files/directory')) deleteRequests++ })
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toContain(nested)
    expect(dialog.message()).toContain('всё её содержимое')
    await dialog.dismiss()
  })
  await nestedDelete.click()
  expect(deleteRequests).toBe(0)
  await access(join(app.music, nested, '01. Copy.mp3'))
  page.once('dialog', (dialog) => dialog.accept())
  await nestedDelete.click()
  await expect(nestedDelete).toHaveCount(0)
  await expect(access(join(app.music, nested))).rejects.toThrow()
  expect((await app.file(app.first)).subarray(0, 3).toString()).toBe('ID3')
  await expect.poll(async () => (await app.databaseState()).tracks).toEqual([app.first, app.second])

  await page.getByRole('button', { name: 'Редактировать Название 01. Song.mp3' }).click()
  await page.getByRole('textbox', { name: 'Правка Название 01. Song.mp3' }).fill('Unsaved')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Удалить текущую папку' }).click()
  await expect(page.getByRole('status')).toContainText('несохранённые изменения')
  expect(deleteRequests).toBe(1)
  await access(join(app.music, app.first))
})

test('LIB-09: deleting the open folder returns to its parent', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
  const remove = page.getByRole('button', { name: 'Удалить текущую папку' })
  await expect(remove).toBeVisible()
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toContain(app.folder)
    await dialog.accept()
  })
  await remove.click()
  await expect(page).toHaveURL(`${app.url}/app/library`)
  await expect(page.getByRole('button', { name: 'Удалить текущую папку' })).toHaveCount(0)
  await expect(access(join(app.music, app.folder))).rejects.toThrow()
  await expect.poll(async () => (await app.databaseState()).tracks).toEqual([])
})

test('AUD-01/02: React audit summary agrees with the indexed synthetic library in SQLite', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/audit`)
  const summary = page.getByLabel('Сводка аудита')
  await expect(summary.getByRole('link', { name: /Треков/ })).toContainText('2')
  await expect(summary.getByRole('link', { name: /Без текстов/ })).toContainText('1')
  const response = await page.request.get(`${app.url}/api/audit/summary`)
  expect(response.ok()).toBe(true)
  const body = await response.json() as { total_tracks: number; missing_lyrics_count: number }
  expect(body.total_tracks).toBe(2)
  expect(body.missing_lyrics_count).toBe(1)
  expect((await app.databaseState()).tracks).toEqual([app.first, app.second])
  await access(app.database)
  expect((await app.file(app.first)).subarray(0, 3).toString()).toBe('ID3')
  expect((await app.file(app.second)).subarray(0, 3).toString()).toBe('ID3')
})

test('DL-08: React pause/resume controls reach Go and queue reloads after restart', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/downloads`)
  const queue = page.getByRole('region', { name: 'Очередь задач' })
  await queue.getByRole('button', { name: 'Пауза' }).click()
  await expect(queue.getByRole('button', { name: 'Возобновить' })).toBeVisible()
  const before = await page.request.get(`${app.url}/downloads/queue/summary`)
  expect((await before.json() as { is_paused: boolean }).is_paused).toBe(true)
  await queue.getByRole('button', { name: 'Возобновить' }).click()
  await expect(queue.getByRole('button', { name: 'Пауза' })).toBeVisible()
  const resumed = await page.request.get(`${app.url}/downloads/queue/summary`)
  expect((await resumed.json() as { is_paused: boolean }).is_paused).toBe(false)
  await app.restart()
  await page.reload()
  await expect(queue.getByRole('button', { name: 'Пауза' })).toBeVisible()
  const after = await page.request.get(`${app.url}/downloads/queue/summary`)
  expect((await after.json() as { is_paused: boolean }).is_paused).toBe(false)
  await access(app.database)
})

test('DL-08: React cancel, retry and clear update distinct SQLite jobs across restart', async ({ page, app }) => {
  await app.seedQueue()
  await login(page, app)
  await page.goto(`${app.url}/app/downloads`)
  const queue = page.getByRole('region', { name: 'Очередь задач' })
  await expect(queue.getByRole('button', { name: 'Artist — job-cancel' })).toBeVisible()
  expect((await app.databaseState()).ready_jobs).toBe(1)
  await queue.getByRole('button', { name: 'Пауза' }).click()
  await expect(queue.getByRole('button', { name: 'Возобновить' })).toBeVisible()
  await queue.getByRole('button', { name: 'Отмена', exact: true }).click()
  await expect.poll(async () => (await app.databaseState()).jobs['job-cancel']).toBeUndefined()
  await queue.getByRole('button', { name: 'Повторить', exact: true }).click()
  await expect.poll(async () => (await app.databaseState()).jobs['job-retry']).toBe('QUEUED')
  await queue.getByRole('button', { name: 'Очистить завершённые' }).click()
  await expect.poll(async () => (await app.databaseState()).jobs).toEqual({ 'job-retry': 'QUEUED' })
  expect((await app.databaseState()).ready_jobs).toBe(0)
  await app.restart()
  await page.reload()
  await expect(queue.getByRole('button', { name: 'Artist — job-retry' })).toBeVisible()
  const jobs = (await app.databaseState()).jobs
  expect(jobs['job-cancel']).toBeUndefined()
  expect(jobs['job-clear']).toBeUndefined()
  expect(jobs['job-retry']).toBeTruthy()
})

test('DL-09/LIB-03: React imports one staged track and Go preserves the other', async ({ page, app }) => {
  await app.seedStaging()
  await login(page, app)
  await page.goto(`${app.url}/app/library/staging?job=job-kex36`)
  await expect(page.getByRole('heading', { name: 'Редактор скачанных релизов' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Artist — Staged Album' })).toContainText('2')
  await page.getByText('First · tmp_downloads/job-kex36/converted/1.mp3', { exact: true }).click()
  await page.getByRole('checkbox', { name: 'Выбрать First' }).check()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Импортировать выбранные (1)' }).click()
  await expect(page.getByText('Импортировано: 1', { exact: true })).toBeVisible()
  await expect.poll(async () => (await app.file('Staged Album - Artist/01. First.mp3')).subarray(0, 3).toString()).toBe('ID3')
  await expect.poll(async () => (await app.file('Staged Album - Artist/01. First.lrc')).toString()).toContain('Staged lyric')
  await expect(access(join(app.staging, 'job-kex36/converted/1.mp3'))).rejects.toThrow()
  await access(join(app.staging, 'job-kex36/converted/2.mp3'))
  const job = await page.request.get(`${app.url}/downloads/job-kex36`)
  expect(job.ok()).toBe(true)
  expect((await job.json() as { status: string }).status).toBe('READY')
  expect((await app.databaseState()).ready_jobs).toBe(1)
  await app.restart()
  await page.reload()
  await expect(page.getByText('Second · tmp_downloads/job-kex36/converted/2.mp3', { exact: true })).toBeVisible()
  const restored = await page.request.get(`${app.url}/downloads/job-kex36`)
  expect((await restored.json() as { status: string }).status).toBe('READY')
  expect((await app.databaseState()).ready_jobs).toBe(1)
})

test('DL-09/LIB-03: real companion conflict leaves a failed staging track recoverable', async ({ page, app }) => {
  await app.seedStaging()
  const destination = join(app.music, 'Staged Album - Artist')
  await mkdir(destination, { recursive: true })
  await writeFile(join(destination, '02. Second.lrc'), '[00:02.00]Existing lyric\n')
  await login(page, app)
  await page.goto(`${app.url}/app/library/staging?job=job-kex36`)
  await page.getByRole('button', { name: 'Выбрать всё', exact: true }).click()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Импортировать выбранные (2)' }).click()
  await expect(page.getByText(/Импортировано: 1\. Не завершено:/)).toContainText('companion')
  expect((await app.file('Staged Album - Artist/01. First.mp3')).includes(Buffer.from('ID3'))).toBe(true)
  await access(join(app.staging, 'job-kex36/converted/2.mp3'))
  expect(await readFile(join(destination, '02. Second.lrc'), 'utf8')).toContain('Existing lyric')
  expect((await app.databaseState()).tracks).toContain('Staged Album - Artist/01. First.mp3')
  expect((await app.databaseState()).jobs['job-kex36']).toBe('READY')
  await app.restart()
  await page.goto(`${app.url}/app/downloads`)
  await page.goto(`${app.url}/app/library/staging?job=job-kex36`)
  await expect(page.getByText('Second · tmp_downloads/job-kex36/converted/2.mp3', { exact: true })).toBeVisible()
  await expect(page.getByText('First · tmp_downloads/job-kex36/converted/1.mp3', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('status').filter({ hasText: 'Не завершено:' })).toContainText('companion')
  await rm(join(destination, '02. Second.lrc'))
  await page.getByText('Second · tmp_downloads/job-kex36/converted/2.mp3', { exact: true }).click()
  await page.getByRole('checkbox', { name: 'Выбрать Second' }).check()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Импортировать выбранные (1)' }).click()
  await expect(page.getByText('Импортировано: 1', { exact: true })).toBeVisible()
  await expect.poll(async () => (await app.file('Staged Album - Artist/02. Second.lrc')).toString()).toContain('Second staged lyric')
  await page.reload()
  await expect(page.getByRole('status').filter({ hasText: 'Не завершено:' })).toHaveCount(0)
})

test('DL-10: React confirmation refuses a stale replacement and preserves original audio', async ({ page, app }) => {
  await app.seedRedownload(true)
  const original = await app.file(app.first)
  const staged = join(app.staging, 'job-redownload/converted/1.mp3')
  await login(page, app)
  await page.goto(`${app.url}/app/downloads`)
  await page.getByRole('button', { name: 'Подтвердить замену', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Подтверждение замены файлов' })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Принять выбранные (1)' }).click()
  await expect(dialog.getByRole('alert')).toContainText('исходный файл изменился после постановки задачи')
  expect(await app.file(app.first)).toEqual(original)
  await access(staged)
  expect((await app.databaseState()).jobs['job-redownload']).toBe('READY')
  await app.restart()
  await page.reload()
  expect(await app.file(app.first)).toEqual(original)
  await access(staged)
  await expect(page.getByRole('button', { name: 'Подтвердить замену', exact: true })).toBeVisible()
})

test('DL-10: React confirmation publishes the staged replacement and retains original lyrics', async ({ page, app }) => {
  await app.seedRedownload()
  const original = await app.file(app.first)
  const staged = join(app.staging, 'job-redownload/converted/1.mp3')
  await login(page, app)
  await page.goto(`${app.url}/app/downloads`)
  await page.getByRole('button', { name: 'Подтвердить замену', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Подтверждение замены файлов' })
  await dialog.getByRole('button', { name: 'Принять выбранные (1)' }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(async () => (await app.file(app.first)).equals(original)).toBe(false)
  await expect(access(staged)).rejects.toThrow()
  expect((await app.file(`${app.folder}/01. Song.lrc`)).toString()).toContain('Synthetic lyric')
  expect((await app.databaseState()).tracks).toContain(app.first)
  await app.restart()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Подтвердить замену', exact: true })).toHaveCount(0)
  expect((await app.file(app.first)).equals(original)).toBe(false)
})

test('LIB-06: React applies and removes a selected cover through Go without changing its neighbor', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
  await page.getByRole('checkbox', { name: 'Выбрать 01. Song.mp3' }).check()
  await page.getByRole('tab', { name: 'Обложка' }).click()
  const cover = Buffer.from(await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 32
    const context = canvas.getContext('2d')!
    context.fillStyle = '#c45144'
    context.fillRect(0, 0, 32, 32)
    return canvas.toDataURL('image/png').split(',')[1]
  }), 'base64')
  await page.getByLabel('Файл JPEG/PNG').setInputFiles({ name: 'cover.png', mimeType: 'image/png', buffer: cover })
  await expect(page.getByRole('status').filter({ hasText: 'Выбрана: cover.png' })).toBeVisible()
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  await expect.poll(async () => (await app.file(app.first)).includes(Buffer.from('APIC'))).toBe(true)
  await access(join(app.music, `${app.folder}/01. Song.jpg`))
  expect((await app.file(app.second)).includes(Buffer.from('APIC'))).toBe(false)
  await page.getByRole('button', { name: 'Удалить обложку', exact: true }).click()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Сохранить выбранные' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Сохранено дорожек: 1' })).toBeVisible()
  await expect.poll(async () => (await app.file(app.first)).includes(Buffer.from('APIC'))).toBe(false)
  await expect(access(join(app.music, `${app.folder}/01. Song.jpg`))).rejects.toThrow()
  expect((await app.file(app.second)).includes(Buffer.from('APIC'))).toBe(false)
})

test('AUD-02: React genre correction updates ID3 and SQLite while keeping another genre', async ({ page, app }) => {
  await login(page, app)
  await page.goto(`${app.url}/app/audit/genres`)
  await expect(page.getByText('Рок → Rock')).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Исправить жанр' }).click()
  await expect.poll(async () => (await app.databaseState()).genres[app.first]).toEqual(['Jazz', 'Rock'])
  const audio = await app.file(app.first)
  expect(audio.includes(Buffer.from('Rock'))).toBe(true)
  expect(audio.includes(Buffer.from('Jazz'))).toBe(true)
  expect(audio.includes(Buffer.from('Рок'))).toBe(false)
  await page.reload()
  await expect(page.getByText('Рок → Rock')).toHaveCount(0)
})

test('KEX-40: isolates two users, keeps shared library read-only, and preserves published files on import', async ({ browser, app }) => {
  const userAContext = await browser.newContext()
  const userBContext = await browser.newContext()
  const adminContext = await browser.newContext()
  const userAPage = await userAContext.newPage()
  const adminPage = await adminContext.newPage()

  try {
    await userAPage.goto(`${app.url}/app/account`)
    await userAPage.getByRole('button', { name: 'Создать аккаунт' }).click()
    await userAPage.getByLabel('Email').fill('listener-a@example.test')
    await userAPage.getByLabel('Пароль').fill('listener-a-password-123')
    await userAPage.getByRole('button', { name: 'Зарегистрироваться' }).click()
    await expect(userAPage.getByRole('link', { name: 'Аккаунт: listener-a@example.test' })).toBeVisible()
    await userAPage.reload()
    await expect(userAPage.getByRole('link', { name: 'Аккаунт: listener-a@example.test' })).toBeVisible()
    await userAPage.goto(`${app.url}/app/account`)
    await userAPage.getByRole('button', { name: 'Выйти' }).click()
    await expect(userAPage.getByText('Сессия завершена.')).toBeVisible()
    await userAPage.getByLabel('Email').fill('listener-a@example.test')
    await userAPage.getByLabel('Пароль').fill('listener-a-password-123')
    await userAPage.getByRole('button', { name: 'Войти' }).click()
    await expect(userAPage.getByRole('link', { name: 'Аккаунт: listener-a@example.test' })).toBeVisible()

    const registerB = await userBContext.request.post(`${app.url}/api/auth/register`, {
      data: { email: 'listener-b@example.test', password: 'listener-b-password-123' },
    })
    expect(registerB.status()).toBe(200)
    const userB = await registerB.json() as { user: { id: string; role: string } }
    expect(userB.user.role).toBe('user')

    const meAResponse = await userAContext.request.get(`${app.url}/api/auth/me`)
    const userA = await meAResponse.json() as { user: { id: string; role: string } }
    expect(userA.user.role).toBe('user')

    await app.seedOwnedStaging(userA.user.id, 'job-user-a')
    await app.seedOwnedStaging(userB.user.id, 'job-user-b')

    const adminLogin = await adminContext.request.post(`${app.url}/api/auth/login`, {
      data: { email: 'admin@example.test', password: app.password },
    })
    expect(adminLogin.status()).toBe(200)
    const adminMe = await adminContext.request.get(`${app.url}/api/auth/me`)
    const admin = await adminMe.json() as { user: { role: string } }
    expect(admin.user.role).toBe('admin')

    const userAJobsResponse = await userAContext.request.get(`${app.url}/downloads`)
    const userAJobs = await userAJobsResponse.json() as Array<{ id: string }>
    expect(userAJobs.map((job) => job.id)).toContain('job-user-a')
    expect(userAJobs.map((job) => job.id)).not.toContain('job-user-b')

    const userBJobsResponse = await userBContext.request.get(`${app.url}/downloads`)
    const userBJobs = await userBJobsResponse.json() as Array<{ id: string }>
    expect(userBJobs.map((job) => job.id)).toEqual(['job-user-b'])

    const adminJobsResponse = await adminContext.request.get(`${app.url}/downloads`)
    const adminJobs = await adminJobsResponse.json() as Array<{ id: string }>
    expect(adminJobs.map((job) => job.id)).toEqual(expect.arrayContaining(['job-user-a', 'job-user-b']))

    // A user cannot read, retry, or delete another account's job.
    expect((await userAContext.request.get(`${app.url}/downloads/job-user-b`)).status()).toBe(404)
    expect((await userAContext.request.post(`${app.url}/downloads/job-user-b/retry`)).status()).toBe(404)
    expect((await userAContext.request.delete(`${app.url}/downloads/job-user-b`)).status()).toBe(404)

    const publishedAudioBefore = await app.file(app.first)
    const publishedCoverBefore = await app.file(`${app.folder}/cover.jpg`)
    const publishedSidecarBefore = await app.file(`${app.folder}/01. Song.jpg`)
    const ownStagingPath = 'tmp_downloads/job-user-a/converted/1.mp3'
    const otherStagingPath = 'tmp_downloads/job-user-b/converted/1.mp3'

    // Hiding controls in React is not the security boundary: server-side RBAC must reject direct requests.
    const forbiddenResponses = await Promise.all([
      userAContext.request.post(`${app.url}/downloads/pause`),
      userAContext.request.post(`${app.url}/downloads/queue/clear`),
      userAContext.request.delete(`${app.url}/files`),
      userAContext.request.post(`${app.url}/files/rename`),
      userAContext.request.delete(`${app.url}/files/directory`),
      userAContext.request.post(`${app.url}/tags/batch-edit`),
      userAContext.request.post(`${app.url}/api/audit/refresh`),
      userAContext.request.post(`${app.url}/api/radar/scan`),
      userAContext.request.post(`${app.url}/api/auth/musicbrainz/disconnect`),
    ])
    expect(forbiddenResponses.map((response) => response.status())).toEqual([403, 403, 403, 403, 403, 403, 403, 403, 403])

    const foreignImport = await userAContext.request.post(`${app.url}/tags/batch`, {
      data: { source_dir: 'tmp_downloads/job-user-b/converted', tracks: [] },
    })
    expect(foreignImport.status()).toBe(404)

    const stagingEdit = await userAContext.request.post(`${app.url}/tags`, {
      data: { path: ownStagingPath, title: 'Song', artist: 'Artist', album: 'Album', album_artist: 'Artist', genre: 'Staging Edited Genre', track_number: 1 },
    })
    expect(stagingEdit.status()).toBe(200)
    expect((await userAContext.request.get(`${app.url}/tags?path=${encodeURIComponent(ownStagingPath)}`)).status()).toBe(200)

    expect(await app.file(app.first)).toEqual(publishedAudioBefore)
    expect(await app.file(`${app.folder}/cover.jpg`)).toEqual(publishedCoverBefore)
    expect(await app.file(`${app.folder}/01. Song.jpg`)).toEqual(publishedSidecarBefore)
    expect((await userAContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(ownStagingPath)}`)).status()).toBe(200)
    expect((await userBContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(200)
    expect((await userAContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(app.first)}`)).status()).toBe(200)
    expect((await userAContext.request.get(`${app.url}/tags?path=${encodeURIComponent(app.first)}`)).status()).toBe(200)
    expect((await userAContext.request.post(`${app.url}/tags`, { data: { path: app.first, title: 'Injected by user' } })).status()).toBe(403)
    expect((await userAContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(404)
    expect((await userAContext.request.get(`${app.url}/tags?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(404)
    expect((await userAContext.request.get(`${app.url}/tags/cover?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(404)
    expect((await userAContext.request.get(`${app.url}/downloads/job-user-b`)).status()).toBe(404)
    expect((await userAContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(404)
    expect((await adminContext.request.get(`${app.url}/api/stream?path=${encodeURIComponent(otherStagingPath)}`)).status()).toBe(200)

    const importResponse = await userAContext.request.post(`${app.url}/tags/batch`, {
      data: {
        source_dir: 'tmp_downloads/job-user-a/converted',
        album: { album_artist: 'Artist', album: 'Album', year: null, genre: 'Test Genre' },
        tracks: [{
          path: 'tmp_downloads/job-user-a/converted/1.mp3',
          title: 'Song',
          artist: 'Artist',
          album: 'Album',
          album_artist: 'Artist',
          track_number: 1,
          disc_number: 1,
          genre: 'Staging Edited Genre',
        }],
        cover_base64: Buffer.from('new-cover').toString('base64'),
        reorganize: true,
      },
    })
    expect(importResponse.status()).toBe(200)
    const importResult = await importResponse.json() as { success: boolean; track_results: Array<{ status: string; destination_path: string }> }
    expect(importResult.success).toBe(true)
    expect(importResult.track_results[0]?.status).toBe('moved')
    const importedPath = importResult.track_results[0]?.destination_path
    if (!importedPath) throw new Error('User import did not return a destination path')
    expect(importedPath).not.toBe(app.first)
    await access(join(app.music, importedPath))

    const importedAudioBefore = await app.file(importedPath)
    expect(importedAudioBefore.includes(Buffer.from('Staging Edited Genre'))).toBe(true)
    const editPublishedTrack = await userAContext.request.post(`${app.url}/tags`, {
      data: { path: importedPath, title: 'Injected after import' },
    })
    expect(editPublishedTrack.status()).toBe(403)
    expect(await app.file(importedPath)).toEqual(importedAudioBefore)

    expect(await app.file(app.first)).toEqual(publishedAudioBefore)
    expect(await app.file(`${app.folder}/cover.jpg`)).toEqual(publishedCoverBefore)
    expect(await app.file(`${app.folder}/01. Song.jpg`)).toEqual(publishedSidecarBefore)

    await userAPage.goto(`${app.url}/app/downloads`)
    await expect(userAPage.getByRole('button', { name: 'Пауза', exact: true })).toHaveCount(0)
    await expect(userAPage.getByRole('button', { name: 'Очистить завершённые', exact: true })).toHaveCount(0)
    await userAPage.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
    await expect(userAPage.getByRole('heading', { name: 'Редактор тегов' })).toHaveCount(0)
    await expect(userAPage.getByRole('button', { name: 'Удалить текущую папку' })).toHaveCount(0)
    await userAPage.goto(`${app.url}/app/radar`)
    await expect(userAPage.getByRole('button', { name: 'Сканировать всех' })).toHaveCount(0)
    await userAPage.goto(`${app.url}/app/audit`)
    await expect(userAPage.getByRole('button', { name: 'Обновить индекс' })).toHaveCount(0)
    await userAPage.goto(`${app.url}/app/library/backfill?job=job-user-a`)
    await expect(userAPage.getByRole('alert')).toContainText('только администратору')

    await adminPage.goto(`${app.url}/app/downloads`)
    await expect(adminPage.getByRole('button', { name: 'Пауза', exact: true })).toBeVisible()
    await expect(adminPage.getByRole('button', { name: 'Очистить завершённые', exact: true })).toBeVisible()
    await adminPage.goto(`${app.url}/app/library?path=${encodeURIComponent(app.folder)}`)
    await expect(adminPage.getByRole('heading', { name: 'Редактор тегов' })).toBeVisible()
  } finally {
    await userAContext.close()
    await userBContext.close()
    await adminContext.close()
  }
})
