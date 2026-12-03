import { execFileSync } from 'node:child_process';
import { test, expect, type Page } from '@playwright/test';

const BASE = process.env.BASE_URL || 'http://localhost:8080';

test.beforeEach(async ({ page }) => {
  const response = await page.request.post(`${BASE}/api/auth/login`, {
    data: { login: 'admin', password: process.env.MM_PASSWORD || 'admin' },
  });
  await expect(response).toBeOK();
  await page.goto(BASE);
  await page.waitForFunction(() => !!(window as any).Alpine?.store('player')?.audioElement);
});

async function installControlledAudio(page: Page, held: string[] = [], mockSidecars = true) {
  await page.evaluate(({ heldSources, mockSidecars }) => {
    const w = window as any;
    const player = w.Alpine.store('player');
    const audio: HTMLAudioElement = player.audioElement;
    const calls: string[] = [];
    const pending = new Map<string, { resolve: () => void; reject: (err: Error) => void }>();
    let src = '';
    let paused = true;
    let currentTime = 0;
    let pauses = 0;

    const fixture = {
      audio,
      player,
      calls,
      ready: 1,
      track(id: string) {
        return { id, path: `${id}.mp3`, title: id, type: 'file', extension: '.mp3', duration: 30, stream_url: `/${id}.mp3` };
      },
      finish(url: string, abort = false) {
        const request = pending.get(url);
        if (!request) throw new Error(`No pending play for ${url}`);
        pending.delete(url);
        if (abort) request.reject(new DOMException('Source changed', 'AbortError'));
        else request.resolve();
      },
      end() {
        paused = true;
        audio.dispatchEvent(new Event('ended'));
      },
      snapshot() {
        return {
          track: player.currentTrack?.id ?? null,
          src,
          paused,
          playing: player.isPlaying,
          loading: player.isLoading,
          position: currentTime,
          index: player.currentIndex,
          queue: player.playlist.map((item: { id: string }) => item.id),
          pauses,
          plays: calls.length,
        };
      },
    };
    const setSource = (value: string) => { src = value; currentTime = 0; paused = true; };
    const removeAttribute = audio.removeAttribute.bind(audio);
    audio.removeAttribute = (name: string) => {
      if (name === 'src') setSource('');
      removeAttribute(name);
    };
    Object.defineProperties(audio, {
      src: {
        get: () => src,
        set: setSource,
      },
      currentTime: { get: () => currentTime, set: (value: number) => { currentTime = value; } },
      paused: { get: () => paused },
      readyState: { get: () => fixture.ready },
    });
    audio.load = () => {};
    audio.play = async () => {
      const requested = src;
      calls.push(requested);
      if (heldSources.includes(requested)) {
        await new Promise<void>((resolve, reject) => pending.set(requested, { resolve, reject }));
      }
      if (requested === src) {
        paused = false;
        audio.dispatchEvent(new Event('play'));
      }
    };
    audio.pause = () => {
      paused = true;
      pauses++;
      audio.dispatchEvent(new Event('pause'));
    };

    // Clock, native events and promise results are controlled on the actual bound element.
    player.ensureAudioContext = () => {};
    const raw = w.api.raw.bind(w.api);
    w.api.raw = (url: string, ...args: unknown[]) => {
      if (mockSidecars && url.startsWith('/lyrics?')) return Promise.resolve({ ok: true, json: async () => ({ kind: 'none' }) });
      if (mockSidecars && url.endsWith('/metadata')) return Promise.resolve({ ok: true, json: async () => ({}) });
      return raw(url, ...args);
    };
    w.playerFixture = fixture;
  }, { heldSources: held, mockSidecars });
}

const snapshot = (page: Page) => page.evaluate(() => (window as any).playerFixture.snapshot());

test('Поздний AbortError предыдущего трека не сбрасывает воспроизведение нового', async ({ page }) => {
  await installControlledAudio(page, ['/A.mp3']);
  await page.evaluate(() => {
    const f = (window as any).playerFixture;
    const tracks = [f.track('A'), f.track('B')];
    f.player.playTrack(tracks[0], tracks);
    f.player.playTrack(tracks[1], tracks);
  });
  await expect.poll(() => snapshot(page)).toMatchObject({ track: 'B', src: '/B.mp3', playing: true });
  await page.evaluate(async () => {
    (window as any).playerFixture.finish('/A.mp3', true);
    await new Promise<void>(resolve => requestAnimationFrame(() => resolve()));
  });
  expect(await snapshot(page)).toMatchObject({ track: 'B', src: '/B.mp3', paused: false, playing: true, loading: false });
});

test('Отложенная перемотка фрагмента не применяется к новому треку', async ({ page }) => {
  await installControlledAudio(page, ['/spot.mp3']);
  await page.evaluate(async () => {
    const f = (window as any).playerFixture;
    f.ready = 0;
    f.player.playCensorshipSpot('/spot.mp3', { start_sec: 10, end_sec: 12, word: 'fixture' });
    const track = f.track('B');
    f.player.playTrack(track, [track]);
    f.audio.dispatchEvent(new Event('loadedmetadata'));
    f.finish('/spot.mp3');
    await new Promise<void>(resolve => requestAnimationFrame(() => resolve()));
  });
  expect(await snapshot(page)).toMatchObject({ track: 'B', src: '/B.mp3', position: 0, playing: true, loading: false });
});

test('Таймер фрагмента аудита не ставит следующий трек на паузу', async ({ page }) => {
  await page.clock.install();
  await installControlledAudio(page);
  await page.evaluate(() => {
    const f = (window as any).playerFixture;
    f.player.playCensorshipSpot('/spot.mp3', { start_sec: 10, end_sec: 12, word: 'fixture' });
  });
  await expect.poll(() => snapshot(page)).toMatchObject({ src: '/spot.mp3', position: 10, playing: true });
  await page.evaluate(() => {
    const f = (window as any).playerFixture;
    const track = f.track('B');
    f.player.playTrack(track, [track]);
  });
  await expect.poll(() => snapshot(page)).toMatchObject({ track: 'B', playing: true });
  await page.clock.runFor(2_100);
  expect(await snapshot(page)).toMatchObject({ track: 'B', paused: false, playing: true, pauses: 0 });
});

test('После удаления последней дорожки очередь остаётся пустой', async ({ page }) => {
  await installControlledAudio(page);
  const state = await page.evaluate(async () => {
    const f = (window as any).playerFixture;
    const track = f.track('A');
    f.player.playTrack(track, [track]);
    await Promise.resolve();
    f.player.removeFromQueue(0);
    const removed = f.snapshot();
    f.player.next();
    return { removed, next: f.snapshot() };
  });
  const empty = { track: null, src: '', index: -1, queue: [], playing: false, plays: 1 };
  expect(state.removed).toMatchObject(empty);
  expect(state.next).toMatchObject(empty);
});

test('Запоздавшие текст и метаданные не подменяют активный трек', async ({ page }) => {
  await installControlledAudio(page);
  const state = await page.evaluate(async () => {
    const w = window as any;
    const f = w.playerFixture;
    const deferred: Array<() => void> = [];
    const raw = w.api.raw.bind(w.api);
    w.api.raw = (url: string, ...args: unknown[]) => {
      const lyrics = url.startsWith('/lyrics?');
      if (!lyrics && !url.endsWith('/metadata')) return raw(url, ...args);
      const old = lyrics ? new URL(url, location.origin).searchParams.get('path') === 'A.mp3' : url.includes('/A/');
      const data = lyrics ? { kind: 'lrc', content: `[00:01.00]${old ? 'Old lyrics' : 'Current lyrics'}` } :
        { id: old ? 'A' : 'B', bitrate_kbps: old ? 128 : 320, genre: old ? 'Old genre' : 'Current genre' };
      const response = { ok: true, json: async () => data };
      if (old) return new Promise(resolve => deferred.push(() => resolve(response)));
      return Promise.resolve(response);
    };
    const tracks = [f.track('A'), f.track('B')];
    const read = () => ({
      track: f.player.currentTrack?.id,
      text: f.player.lyricsLines[0]?.text,
      genre: f.player.techSpecs.genre,
      bitrate: f.player.techSpecs.bitrate,
      loading: f.player.lyricsLoading,
    });
    f.player.playTrack(tracks[0], tracks);
    f.player.playTrack(tracks[1], tracks);
    await new Promise<void>(resolve => requestAnimationFrame(() => resolve()));
    const before = read();
    for (const release of deferred) release();
    await new Promise<void>(resolve => requestAnimationFrame(() => resolve()));
    return { before, after: read(), pending: deferred.length };
  });
  expect(state.pending).toBe(2);
  const active = { track: 'B', text: 'Current lyrics', genre: 'Current genre', bitrate: 320, loading: false };
  expect(state.before).toEqual(active);
  expect(state.after).toEqual(active);
});

test('Повтор после ошибки стриминга заново загружает тот же MP3', async ({ page }) => {
  const mp3 = execFileSync('ffmpeg', [
    '-nostdin', '-v', 'error', '-f', 'lavfi', '-i', 'sine=frequency=440:sample_rate=44100:duration=3',
    '-codec:a', 'libmp3lame', '-b:a', '320k', '-f', 'mp3', 'pipe:1',
  ]);
  let available = false;
  let requests = 0;
  await page.route('**/player-network-fixture.mp3', async route => {
    requests++;
    if (!available) {
      await route.fulfill({ status: 503 });
      return;
    }
    const range = /^bytes=(\d+)-(\d*)$/.exec(route.request().headers().range || '');
    if (!range) {
      await route.fulfill({ contentType: 'audio/mpeg', body: mp3 });
      return;
    }
    const start = Number(range[1]);
    const end = range[2] ? Math.min(Number(range[2]), mp3.length - 1) : mp3.length - 1;
    if (start > end) {
      await route.fulfill({ status: 416, headers: { 'Content-Range': `bytes */${mp3.length}` } });
      return;
    }
    await route.fulfill({
      status: 206, contentType: 'audio/mpeg',
      headers: { 'Accept-Ranges': 'bytes', 'Content-Range': `bytes ${start}-${end}/${mp3.length}` },
      body: mp3.subarray(start, end + 1),
    });
  });
  await page.route(url => url.pathname === '/lyrics', route => route.fulfill({ json: { kind: 'none' } }));
  await page.route('**/api/tracks/retry/metadata', route => route.fulfill({ json: { id: 'retry' } }));

  await page.evaluate(() => {
    const player = (window as any).Alpine.store('player');
    const track = {
      id: 'retry', path: 'retry.mp3', title: 'Трек для повтора', type: 'file', extension: '.mp3',
      stream_url: '/player-network-fixture.mp3',
    };
    // A click supplies browser user activation on the first play as well as on retry.
    const button = document.createElement('button');
    button.textContent = 'Запустить тестовый трек';
    button.onclick = () => { button.remove(); player.playTrack(track, [track]); };
    document.body.prepend(button);
  });
  await page.getByRole('button', { name: 'Запустить тестовый трек' }).click();
  await expect(page.getByText('Ошибка стриминга аудиофайла', { exact: true })).toBeVisible();
  const audio = page.locator('audio[x-ref="nativeAudio"]');
  await expect.poll(() => audio.evaluate((el: HTMLAudioElement) => el.error?.code ?? 0)).toBeGreaterThan(0);
  const before = requests;
  available = true;
  await page.getByRole('button', { name: 'Начать воспроизведение', exact: true }).click();

  await expect.poll(() => audio.evaluate((el: HTMLAudioElement) => el.currentTime)).toBeGreaterThan(0);
  expect(requests).toBeGreaterThan(before);
  const result = await page.evaluate(() => {
    const player = (window as any).Alpine.store('player');
    return { id: player.currentTrack.id, index: player.currentIndex, playing: player.isPlaying, loading: player.isLoading };
  });
  expect(result).toEqual({ id: 'retry', index: 0, playing: true, loading: false });
});

for (const { mode, track, index, position, plays, playing } of [
  { mode: 'none', track: 'B', index: 1, position: 30, plays: 1, playing: false },
  { mode: 'all', track: 'A', index: 0, position: 0, plays: 2, playing: true },
  { mode: 'one', track: 'B', index: 1, position: 0, plays: 2, playing: true },
]) {
  test(`Конец последней дорожки в режиме повтора ${mode}`, async ({ page }) => {
    await installControlledAudio(page);
    await page.evaluate(async loopMode => {
      const f = (window as any).playerFixture;
      const tracks = [f.track('A'), f.track('B')];
      f.player.playTrack(tracks[1], tracks);
      await Promise.resolve();
      f.player.loopMode = loopMode;
      f.audio.currentTime = 30;
      f.audio.dispatchEvent(new Event('timeupdate'));
      f.end();
    }, mode);
    await expect.poll(() => snapshot(page)).toMatchObject({
      track, index, src: `/${track}.mp3`, position, plays, playing, paused: !playing,
    });
  });
}

test('На узком экране мини-плеер показывает таймкоды и не перекрывает управление', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await installControlledAudio(page);
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const tracks = [fixture.track('A'), fixture.track('B')];
    fixture.player.playTrack(tracks[0], tracks);
  });

  const mini = page.locator('div[x-show="$store.player.isVisible"]');
  const timeline = mini.getByRole('slider', { name: 'Перемотка трека' }).locator('..');
  await expect(timeline.locator('span')).toHaveText(['0:00', '0:30']);
  const offsets = await timeline.locator('span').evaluateAll(nodes => nodes.map(node => node.getBoundingClientRect().top));
  expect(offsets[0]).toBe(offsets[1]);

  const nav = page.getByRole('navigation', { name: 'Мобильная навигация' });
  await nav.getByRole('button', { name: 'Плеер', exact: true }).click();
  await page.getByRole('button', { name: 'Панель очереди загрузок' }).click();
  const queue = page.getByRole('region', { name: 'Очередь фоновых загрузок' });
  await expect(queue).toBeVisible();

  const content = await page.locator('main').boundingBox();
  const queueBox = await queue.boundingBox();
  expect(content!.y + content!.height).toBeLessThanOrEqual(queueBox!.y);

  const fullPlayer = page.locator('section[x-show="$store.app.activeTab === \'player\'"]');
  await fullPlayer.getByRole('button', { name: 'Следующий трек', exact: true }).click();
  await expect.poll(() => snapshot(page)).toMatchObject({ track: 'B', index: 1, playing: true });
});

test('В альбомной ориентации заполненная очередь оставляет место для контента и навигации', async ({ page }) => {
  await page.setViewportSize({ width: 667, height: 375 });
  const jobs = Array.from({ length: 10 }, (_, index) => ({
    id: `job-${index}`, status: 'QUEUED', album_title: `Release ${index}`, progress: 0,
  }));
  await page.route('**/downloads', route => route.fulfill({ json: jobs }));
  await installControlledAudio(page);
  await page.evaluate(jobs => {
    const app = (window as any).Alpine.store('app');
    app.queue.jobs = jobs;
    const fixture = (window as any).playerFixture;
    const tracks = [fixture.track('A'), fixture.track('B')];
    fixture.player.playTrack(tracks[0], tracks);
  }, jobs);

  await page.getByRole('button', { name: 'Панель очереди загрузок' }).click();
  const queue = page.getByRole('region', { name: 'Очередь фоновых загрузок' });
  const mainContentHeight = await page.locator('main').evaluate(element => {
    const style = getComputedStyle(element);
    return element.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
  });
  expect(mainContentHeight).toBeGreaterThanOrEqual(44);

  const nav = page.getByRole('navigation', { name: 'Мобильная навигация' });
  await expect(nav).toBeInViewport({ ratio: 1 });
  const lastJob = queue.getByText('Release 9', { exact: true });
  await lastJob.scrollIntoViewIfNeeded();
  await expect(lastJob).toBeInViewport({ ratio: 1 });

  const next = page.locator('#mini-audio-player').getByRole('button', { name: 'Следующий трек', exact: true });
  await expect(next).toBeInViewport({ ratio: 1 });
  await next.click();
  await expect.poll(() => snapshot(page)).toMatchObject({ track: 'B', index: 1, playing: true });
  const audit = nav.getByRole('button', { name: 'Аудит', exact: true });
  await audit.click();
  await expect(audit).toHaveAttribute('aria-current', 'page');
});

test('Плеер читает короткие таймкоды LRC и показывает LRC без таймкодов как текст', async ({ page }) => {
  await page.route(url => url.pathname === '/lyrics', route => {
    const path = new URL(route.request().url()).searchParams.get('path');
    const content = path === 'A.mp3' ? '[0:12]Первая строка\n[00:12.5]Вторая строка' : 'Текст без времени\n\nВторой абзац';
    return route.fulfill({ json: { kind: 'lrc', content } });
  });
  await page.route('**/api/tracks/*/metadata', route => route.fulfill({ json: { bitrate_kbps: 320 } }));
  await installControlledAudio(page, [], false);
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const tracks = [fixture.track('A'), { ...fixture.track('B'), id: 42 }];
    fixture.player.playTrack(tracks[0], tracks);
    fixture.player.openPlayerTab('lyrics');
  });

  const synced = page.getByRole('region', { name: 'Синхронный текст песни' });
  await expect(synced.getByRole('button', { name: /Первая строка/ })).toBeVisible();
  await synced.getByRole('button', { name: /Вторая строка/ }).click();
  await expect.poll(async () => (await snapshot(page)).position).toBe(12.5);
  await page.getByRole('region', { name: 'Мини-плеер' }).getByRole('button', { name: 'Следующий трек' }).click();
  const plain = page.getByRole('region', { name: 'Обычный текст песни' });
  await expect(plain).toHaveText('Текст без времени\n\nВторой абзац');
  await page.getByRole('button', { name: 'О файле', exact: true }).click();
  await expect(page.locator('#player-specs').getByText('42', { exact: true })).toBeVisible();
});

test('Редактор сохраняет явно выбранный формат, сообщает об ошибке прокси и возвращает фокус до ответа GET', async ({ page }) => {
  await installControlledAudio(page, [], false);
  await page.route('**/api/tracks/*/metadata', route => route.fulfill({ json: {} }));
  let title = '';
  await page.route('**/lyrics/search?*', route => {
    title = new URL(route.request().url()).searchParams.get('title') || '';
    return route.fulfill({ json: { source: 'none' } });
  });
  let disk = { kind: 'none', content: '' };
  let failSave = true;
  let holdNextRead = false;
  let resumeRead = () => {};
  const waitForRead = () => new Promise<void>(resolve => { resumeRead = resolve; });
  let delayedRead = waitForRead();

  await page.route(url => url.pathname === '/lyrics', async route => {
    const method = route.request().method();
    if (method === 'POST' && failSave) {
      return route.fulfill({ status: 502, contentType: 'text/html', body: '<h1>Bad Gateway</h1>' });
    }
    if (method === 'POST' || method === 'DELETE') {
      disk = method === 'POST' ? route.request().postDataJSON() : { kind: 'none', content: '' };
      holdNextRead = true;
      return route.fulfill({ json: { success: true } });
    }
    if (holdNextRead) {
      holdNextRead = false;
      await delayedRead;
    }
    return route.fulfill({ json: disk });
  });

  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = { ...fixture.track('A'), title: '', name: 'Название файла' };
    fixture.player.playTrack(track, [track]);
    fixture.player.openPlayerTab('lyrics');
  });

  const opener = page.locator('#player-lyrics .player-view-footer button');
  const dialog = page.getByRole('dialog', { name: 'Текст песни' });
  await opener.click();
  await expect.poll(() => title).toBe('Название файла');
  await dialog.getByRole('button', { name: 'LRC', exact: true }).click();
  await dialog.getByRole('textbox', { name: 'Текст песни' }).fill('Обычная строка в файле LRC');
  await expect(dialog.getByRole('button', { name: 'LRC', exact: true })).toHaveAttribute('aria-pressed', 'true');
  const save = dialog.getByRole('button', { name: 'Сохранить текст', exact: true });
  await save.click();
  await expect(page.getByText('Ошибка сохранения текста', { exact: true })).toBeVisible();
  await expect(dialog).toBeVisible();

  failSave = false;
  try {
    await save.click();
    await expect(dialog).toBeHidden();
    await expect(page.locator('#player-lyrics').getByText('Загружаем текст…', { exact: true })).toBeVisible();
    await expect(opener).toBeFocused();
    expect(disk.kind).toBe('lrc');
  } finally {
    resumeRead();
  }
  await expect(opener).toHaveText('Редактировать текст');

  delayedRead = waitForRead();
  await opener.click();
  page.once('dialog', confirmation => confirmation.accept());
  try {
    await dialog.getByRole('button', { name: 'Удалить файл текста', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(page.locator('#player-lyrics').getByText('Загружаем текст…', { exact: true })).toBeVisible();
    await expect(opener).toBeFocused();
  } finally {
    resumeRead();
  }
  await expect(opener).toHaveText('Добавить текст');
});

test('Опустевшая очередь сбрасывает режим редактирования', async ({ page }) => {
  await installControlledAudio(page);
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = fixture.track('A');
    fixture.player.playTrack(track, [track]);
    fixture.player.openPlayerTab();
  });
  const queue = page.getByRole('region', { name: 'Очередь воспроизведения' });
  await queue.getByRole('button', { name: 'Изменить', exact: true }).click();
  await queue.getByRole('button', { name: 'Удалить из очереди: A' }).click();
  await expect(queue).toBeHidden();
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = fixture.track('B');
    fixture.player.playTrack(track, [track]);
  });
  await expect(queue.getByRole('button', { name: 'Изменить', exact: true })).toBeVisible();
});

test('Обновление медиатеки меняет URL обложки текущего трека', async ({ page }) => {
  await installControlledAudio(page);
  await page.route('**/api/tracks/A/cover?*', route => route.fulfill({
    contentType: 'image/gif',
    headers: { 'Cache-Control': 'public, max-age=86400' },
    body: Buffer.from('R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7', 'base64'),
  }));
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = { ...fixture.track('A'), cover_url: '/api/tracks/A/cover?size=small' };
    fixture.player.playTrack(track, [track]);
  });
  const cover = page.locator('#mini-audio-player img');
  await expect(cover).toHaveAttribute('src', /size=small/);
  const oldURL = await cover.getAttribute('src');
  await page.evaluate(() => window.dispatchEvent(new CustomEvent('refresh-file-manager', { detail: '' })));
  await expect(cover).not.toHaveAttribute('src', oldURL!);
  await expect(cover).toHaveAttribute('src', /size=small/);
});

test('Горячие клавиши обходят комбинации браузера и элементы управления', async ({ page }) => {
  await installControlledAudio(page);
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = fixture.track('A');
    fixture.player.playTrack(track, [track]);
    fixture.player.seek(10);
  });
  const keys = await page.evaluate(() => {
    const player = (window as any).playerFixture.player;
    const press = (target: EventTarget, code: string, extra: KeyboardEventInit = {}) =>
      target.dispatchEvent(new KeyboardEvent('keydown', { code, bubbles: true, cancelable: true, ...extra }));
    const button = document.querySelector('#mini-audio-player button')!;
    const permitted = [
      press(document.body, 'KeyL', { ctrlKey: true }), press(document.body, 'ArrowLeft', { altKey: true }),
      press(button, 'KeyM'), press(button, 'ArrowRight'),
    ];
    const state = { time: player.currentTime, muted: player.isMuted, loop: player.loopMode };
    const plainArrow = press(document.body, 'ArrowRight');
    let escapeBubbled = false;
    window.addEventListener('keydown', () => { escapeBubbled = true; }, { once: true });
    press(document.querySelector('#mini-player-options input')!, 'Escape', { key: 'Escape' });
    return { permitted, ...state, plainArrow, finalTime: player.currentTime, escapeBubbled };
  });
  expect(keys).toEqual({
    permitted: [true, true, true, true], time: 10, muted: false, loop: 'none',
    plainArrow: false, finalTime: 15, escapeBubbled: true,
  });
});

test('Громкость на узком экране вынесена ниже кнопок воспроизведения', async ({ page }) => {
  await installControlledAudio(page);
  await page.evaluate(() => {
    const fixture = (window as any).playerFixture;
    const track = fixture.track('A');
    fixture.player.playTrack(track, [track]);
    fixture.player.openPlayerTab();
  });
  const player = page.locator('.player-workspace');
  for (const width of [350, 360]) {
    await page.setViewportSize({ width, height: 780 });
    const slider = await player.getByRole('slider', { name: 'Громкость' }).boundingBox();
    const transport = await player.getByRole('group', { name: 'Управление воспроизведением' }).boundingBox();
    expect(slider!.width).toBeGreaterThanOrEqual(80);
    expect(slider!.y).toBeGreaterThanOrEqual(transport!.y + transport!.height);
  }
});
