import { execFile, spawn, type ChildProcess } from 'node:child_process'
import { createHash } from 'node:crypto'
import { createServer } from 'node:net'
import { mkdtemp, mkdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { promisify } from 'node:util'
import { test as base } from '@playwright/test'

const password = 'kex36-local-only'
const hash = '$2a$04$6DZQZLD4WYazyUIxRY3gjOt.WLGmd.Lr9SvT5StyBG9klHVEH7vgS'
const execFileAsync = promisify(execFile)

function syncsafe(value: number): Buffer {
  return Buffer.from([(value >>> 21) & 127, (value >>> 14) & 127, (value >>> 7) & 127, value & 127])
}

function frame(id: string, value: string): Buffer {
  const data = Buffer.concat([Buffer.from([3]), Buffer.from(value)])
  return Buffer.concat([Buffer.from(id), syncsafe(data.length), Buffer.alloc(2), data])
}

function syntheticMP3(title: string, track: number, genre = 'Electronic'): Buffer {
  const tags = Buffer.concat([
    frame('TIT2', title), frame('TPE1', 'Artist'), frame('TPE2', 'Artist'),
    frame('TALB', 'Album'), frame('TRCK', String(track)), frame('TPOS', '1'),
    frame('TCON', genre),
  ])
  const header = Buffer.concat([Buffer.from('ID3'), Buffer.from([4, 0, 0]), syncsafe(tags.length)])
  const audio = Buffer.alloc(1044 * 4)
  for (let offset = 0; offset < audio.length; offset += 1044) {
    audio.set([0xff, 0xfb, 0xe0, 0x04], offset)
  }
  return Buffer.concat([header, tags, audio])
}

async function freePort(): Promise<number> {
  const server = createServer()
  await new Promise<void>((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  const address = server.address()
  if (!address || typeof address === 'string') throw new Error('No TCP port assigned')
  await new Promise<void>((resolve) => server.close(() => resolve()))
  return address.port
}

export type RealApp = {
  url: string
  music: string
  staging: string
  database: string
  folder: string
  first: string
  second: string
  password: string
  file: (name: string) => Promise<Buffer>
  restart: () => Promise<void>
  seedStaging: () => Promise<void>
  seedOwnedStaging: (ownerID: string, jobID: string) => Promise<void>
  seedQueue: () => Promise<void>
  seedRedownload: (staleHash?: boolean) => Promise<void>
  databaseState: () => Promise<{ tracks: string[]; ready_jobs: number; jobs: Record<string, string>; genres: Record<string, string[]> }>
}

export const test = base.extend<{ app: RealApp }>({
  app: async ({ browserName }, provideApp) => {
    if (browserName !== 'chromium') throw new Error('Real-backend suite requires Chromium')
    const binary = process.env.PLAYWRIGHT_INTEGRATION_BINARY
    if (!binary) throw new Error('PLAYWRIGHT_INTEGRATION_BINARY is required; run through scripts/verify.sh')
    const seedBinary = process.env.PLAYWRIGHT_STAGING_SEED_BINARY
    if (!seedBinary) throw new Error('PLAYWRIGHT_STAGING_SEED_BINARY is required; run through scripts/verify.sh')
    const root = await mkdtemp(join(tmpdir(), 'music-kex36-'))
    const music = join(root, 'music')
    const staging = join(root, 'staging')
    const database = join(root, 'library.sqlite')
    const folder = 'Album - Artist'
    const first = `${folder}/01. Song.mp3`
    const second = `${folder}/02. Other.mp3`
    let child: ChildProcess | undefined
    let output = ''
    try {
      await mkdir(join(music, folder), { recursive: true })
      await mkdir(staging)
      await writeFile(join(music, first), syntheticMP3('Song', 1, 'Рок\x00Jazz'))
      await writeFile(join(music, second), syntheticMP3('Other', 2))
      await writeFile(join(music, folder, '01. Song.lrc'), '[00:01.00]Synthetic lyric\n')
      const port = await freePort()
      const url = `http://127.0.0.1:${port}`
      const env = {
          PATH: process.env.PATH ?? '', HOME: root, HOST: '127.0.0.1', PORT: String(port),
          MUSIC_DIR: music, TMP_DIR: staging, DATABASE_PATH: database,
          SECRET_KEY: 'kex36-local-session-key-at-least-32-characters',
          ADMIN_LOGIN: 'admin', ADMIN_PASSWORD_HASH: hash,
          HTTP_PROXY: 'http://127.0.0.1:1', HTTPS_PROXY: 'http://127.0.0.1:1',
          ALL_PROXY: 'http://127.0.0.1:1', NO_PROXY: '127.0.0.1,localhost',
          CENSOR_CLOUD_ENABLED: 'false', RADAR_SCAN_INTERVAL_HOURS: '9999',
      }
      await execFileAsync(binary, ['bootstrap-admin', '--email', 'admin@example.test'], { cwd: root, env })

      const start = async () => {
        output = ''
        child = spawn(binary, [], { cwd: root, env, stdio: ['ignore', 'pipe', 'pipe'] })
        child.stdout?.on('data', (chunk: Buffer) => { output += chunk.toString() })
        child.stderr?.on('data', (chunk: Buffer) => { output += chunk.toString() })
        let ready = false
        for (let attempt = 0; attempt < 100; attempt++) {
          if (child.exitCode !== null) break
          try {
            const response = await fetch(`${url}/api/health`, { signal: AbortSignal.timeout(500) })
            if (response.ok) { ready = true; break }
          } catch { /* Wait for the real server to bind. */ }
          await delay(100)
        }
        if (!ready) throw new Error(`Go server failed to start: ${output.slice(-3000)}`)
      }
      const stop = async () => {
        if (!child || child.exitCode !== null || child.signalCode !== null) return
        const stopping = child
        const exited = new Promise<void>((resolve) => stopping.once('exit', () => resolve()))
        stopping.kill('SIGTERM')
        await Promise.race([exited, delay(10000)])
        if (stopping.exitCode === null && stopping.signalCode === null) {
          stopping.kill('SIGKILL')
          await exited
        }
      }
      await start()
      await provideApp({ url, music, staging, database, folder, first, second, password,
        file: (name) => readFile(join(music, name)),
        restart: async () => { await stop(); await start() },
        databaseState: async () => {
          const { stdout } = await execFileAsync(seedBinary, ['inspect', database], { cwd: root, env: { PATH: process.env.PATH ?? '', HOME: root } })
          return JSON.parse(stdout) as { tracks: string[]; ready_jobs: number; jobs: Record<string, string>; genres: Record<string, string[]> }
        },
        seedQueue: async () => {
          await stop()
          await execFileAsync(seedBinary, ['seed-queue', database], { cwd: root, env: { PATH: process.env.PATH ?? '', HOME: root } })
          await start()
        },
        seedRedownload: async (staleHash = false) => {
          await stop()
          const converted = join(staging, 'job-redownload', 'converted')
          await mkdir(converted, { recursive: true })
          await writeFile(join(converted, '1.mp3'), syntheticMP3('Replacement', 1))
          const originalHash = staleHash ? '0'.repeat(64) : createHash('sha256').update(await readFile(join(music, first))).digest('hex')
          await execFileAsync(seedBinary, ['seed-redownload', database, folder, originalHash], { cwd: root, env: { PATH: process.env.PATH ?? '', HOME: root } })
          await start()
        },
        seedStaging: async () => {
          await stop()
          const converted = join(staging, 'job-kex36', 'converted')
          await mkdir(converted, { recursive: true })
          await writeFile(join(converted, '1.mp3'), syntheticMP3('First', 1))
          await writeFile(join(converted, '2.mp3'), syntheticMP3('Second', 2))
          await writeFile(join(converted, '1.lrc'), '[00:01.00]Staged lyric\n')
          await writeFile(join(converted, '2.lrc'), '[00:02.00]Second staged lyric\n')
          await execFileAsync(seedBinary, ['seed', database], { cwd: root, env: { PATH: process.env.PATH ?? '', HOME: root } })
          await start()
        },
        seedOwnedStaging: async (ownerID: string, jobID: string) => {
          await stop()
          const converted = join(staging, jobID, 'converted')
          await mkdir(converted, { recursive: true })
          await writeFile(join(converted, '1.mp3'), syntheticMP3('Song', 1))
          await writeFile(join(converted, '1.jpg'), Buffer.from('staged-sidecar'))
          const publishedCover = join(music, folder, 'cover.jpg')
          const publishedSidecar = join(music, folder, '01. Song.jpg')
          try { await readFile(publishedCover) } catch { await writeFile(publishedCover, Buffer.from('published-cover')) }
          try { await readFile(publishedSidecar) } catch { await writeFile(publishedSidecar, Buffer.from('published-sidecar')) }
          await execFileAsync(seedBinary, ['seed-owned', database, ownerID, jobID], { cwd: root, env: { PATH: process.env.PATH ?? '', HOME: root } })
          await start()
        },
      })
    } finally {
      if (child && child.exitCode === null && child.signalCode === null) {
        const exited = new Promise<void>((resolve) => child!.once('exit', () => resolve()))
        child.kill('SIGTERM')
        await Promise.race([exited, delay(10000)])
        if (child.exitCode === null && child.signalCode === null) { child.kill('SIGKILL'); await exited }
      }
      await rm(root, { recursive: true, force: true })
    }
  },
})
