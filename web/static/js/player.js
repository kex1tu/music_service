/**
 * Реактивный плеер воспроизведения треков (Alpine Global Store).
 * Поддерживает:
 * 1. HTML5 Range-стриминг аудиопотока (RFC 7233).
 * 2. Web Audio API AnalyserNode & Canvas спектроанализатор частот (Teenage Engineering Hi-Fi).
 * 3. Движок синхронизированного караоке-текста .lrc (автоскролл, подсветка строки, перемотка по клику).
 * 4. Управление интерактивной очередью (перемещение, удаление, рандомизация, зацикливание).
 * 5. Аудиофильский паспорт трека (ID3v2.4 UTF-8, битрейт 320 kbps, 44.1 kHz, SHA-256 хэш).
 */
document.addEventListener('alpine:init', () => {
    function sameTrack(first, second) {
        if (!first || !second) return false;
        const path = first.path || first.file_path;
        return Boolean(
            (path && path === (second.path || second.file_path)) ||
            (first.id && first.id === second.id)
        );
    }

    Alpine.store('player', {
        // Базовое состояние воспроизведения
        currentTrack: null,
        playlist: [],
        currentIndex: -1,
        isPlaying: false,
        isLoading: false,
        currentTime: 0,
        duration: 0,
        volume: 0.8,
        isMuted: false,
        isVisible: false,
        audioElement: null,
        _playbackVersion: 0,
        _playAttempt: 0,
        _spotTimer: null,
        _spotSeek: null,

        // Режимы воспроизведения
        loopMode: 'none', // 'none' | 'all' | 'one'
        isShuffle: false,

        // Студийный монитор (Center Deck)
        centerDeckMode: 'lyrics', // 'spectrum' | 'lyrics' | 'specs'

        // Web Audio API & Спектроанализатор
        audioCtx: null,
        analyserNode: null,
        audioSourceNode: null,
        canvasEl: null,
        canvasCtx: null,
        displayResizeObserver: null,
        spectrumVisible: false,
        levelMeterVisible: false,
        visualizerRunning: false,
        animationFrameId: null,
        peakValues: new Float32Array(32),
        peakVelocities: new Float32Array(32),
        vuMeterL: 0,
        vuMeterR: 0,

        // Движок караоке LRC
        _lyricsRequest: 0,
        lyricsLines: [],
        rawLyrics: '',
        currentLyricIndex: -1,
        lyricsKind: 'none', // 'lrc' | 'txt' | 'none'
        lyricsLoading: false,
        lyricsError: null,
        autoScrollLyrics: true,

        techSpecs: null,
        coverRevision: Date.now(),

        get trackTitle() {
            return this.currentTrack?.title || this.currentTrack?.name || 'Трек не выбран';
        },

        get trackPath() {
            return this.currentTrack?.path || this.currentTrack?.file_path || '';
        },

        get coverURL() {
            const track = this.currentTrack;
            const id = track?.id || this.trackPath;
            const source = track?.cover_url || (track?.has_cover && id ? `/api/tracks/${encodeURIComponent(id)}/cover` : '');
            if (!source) return '';

            const path = source.split(/[?#]/, 1)[0];
            const isTrackCover = path.startsWith('/api/tracks/') && path.endsWith('/cover');
            if (!isTrackCover && path !== '/tags/cover') return source;

            const url = new URL(source, window.location.origin);
            url.searchParams.set('_t', this.coverRevision);
            return url.pathname + url.search + url.hash;
        },

        get playbackProgress() {
            if (!this.duration) return 0;
            return Math.max(0, Math.min(100, this.currentTime / this.duration * 100));
        },

        get canSwitchTracks() {
            return this.playlist.length > 1 && this.currentIndex >= 0;
        },

        get canGoPrevious() {
            return this.currentIndex >= 0 && (this.canSwitchTracks || this.currentTime > 3);
        },

        get loopLabel() {
            return { none: 'Повтор выключен', all: 'Повтор всей очереди', one: 'Повтор трека' }[this.loopMode];
        },

        get hasLyrics() {
            return this.lyricsKind === 'lrc' ? this.lyricsLines.length > 0 : this.rawLyrics.trim().length > 0;
        },

        init() {
            // Восстановление уровня громкости
            try {
                const savedVol = localStorage.getItem('mm_player_volume');
                if (savedVol !== null) {
                    const parsed = parseFloat(savedVol);
                    if (!isNaN(parsed) && parsed >= 0 && parsed <= 1) {
                        this.volume = parsed;
                    }
                }
            } catch (e) {
                // Ignore storage errors
            }

            window.addEventListener('lyrics-updated', ({ detail }) => {
                if (detail.path === this.trackPath) this.loadLyrics(this.currentTrack);
            });

            window.addEventListener('refresh-file-manager', ({ detail }) => {
                // Сохранение тегов передаёт путь или пустую строку для обновления всей медиатеки.
                if (typeof detail === 'string') this.coverRevision++;
            });

            // Глобальные горячие клавиши
            window.addEventListener('keydown', (e) => {
                if (!this.currentTrack || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
                const target = e.target;
                if (target?.isContentEditable || target?.closest?.(
                    'input, textarea, select, button, a[href], summary, [role="button"], [role="slider"], [role="tab"], [role="menuitem"], [role="dialog"]'
                )) return;

                if (e.code === 'Space') {
                    e.preventDefault();
                    this.togglePlay();
                } else if (e.code === 'ArrowRight') {
                    e.preventDefault();
                    this.seek(Math.min(this.duration || Infinity, this.currentTime + 5));
                } else if (e.code === 'ArrowLeft') {
                    e.preventDefault();
                    this.seek(Math.max(0, this.currentTime - 5));
                } else if (e.code === 'KeyM') {
                    e.preventDefault();
                    this.toggleMute();
                } else if (e.code === 'KeyL') {
                    e.preventDefault();
                    this.toggleLoop();
                }
            });
        },

        bindAudio(el) {
            this.audioElement = el;
            if (this.audioElement) {
                this.audioElement.volume = this.isMuted ? 0 : this.volume;
            }
        },

        bindCanvas(canvas) {
            this.canvasEl = canvas;
            this.canvasCtx = canvas.getContext('2d');
            this.observeAudioDisplay(canvas);
        },

        observeAudioDisplay(element) {
            this.displayResizeObserver ??= new ResizeObserver((entries) => {
                for (const { target, contentRect } of entries) {
                    const { width, height } = contentRect;
                    const visible = width > 0 && height > 0;
                    if (target === this.canvasEl) {
                        this.spectrumVisible = visible && !!this.canvasCtx;
                        if (this.spectrumVisible) {
                            const dpr = window.devicePixelRatio || 1;
                            target.width = Math.floor(width * dpr);
                            target.height = Math.floor(height * dpr);
                        }
                    } else {
                        this.levelMeterVisible = visible;
                    }
                }
                if (this.spectrumVisible || this.levelMeterVisible) {
                    this.startVisualizer();
                } else {
                    this.stopVisualizer();
                }
            });
            this.displayResizeObserver.observe(element);
        },

        ensureAudioContext() {
            if (!this.audioCtx) {
                const AudioContextClass = window.AudioContext || window.webkitAudioContext;
                if (AudioContextClass) {
                    this.audioCtx = new AudioContextClass();
                }
            }
            if (this.audioCtx && this.audioCtx.state === 'suspended') {
                this.audioCtx.resume().catch(() => {});
            }
            if (this.audioCtx && !this.audioSourceNode && this.audioElement) {
                try {
                    this.audioSourceNode = this.audioCtx.createMediaElementSource(this.audioElement);
                    this.analyserNode = this.audioCtx.createAnalyser();
                    this.analyserNode.fftSize = 64; // 32 частотных бина
                    this.analyserNode.smoothingTimeConstant = 0.82;
                    this.audioSourceNode.connect(this.analyserNode);
                    this.analyserNode.connect(this.audioCtx.destination);
                } catch (err) {
                    console.warn('Web Audio API connect warning:', err);
                }
            }
        },

        beginPlayback() {
            this._playbackVersion++;
            this._playAttempt++;
            this.clearSpotPlayback();
            this.isPlaying = false;
            this.isLoading = false;
            this.resetLyrics();
            this.techSpecs = null;
            return this._playbackVersion;
        },

        clearSpotPlayback() {
            if (this._spotTimer !== null) {
                clearTimeout(this._spotTimer);
                this._spotTimer = null;
            }
            if (this._spotSeek) {
                this.audioElement?.removeEventListener('loadedmetadata', this._spotSeek);
                this._spotSeek = null;
            }
        },

        startPlayback(onStarted) {
            if (!this.audioElement) return;
            const attempt = ++this._playAttempt;
            this.isLoading = true;
            this.audioElement.play().then(() => {
                if (attempt !== this._playAttempt) return;
                this.isPlaying = true;
                this.isLoading = false;
                onStarted?.();
                this.startVisualizer();
            }).catch(err => {
                if (attempt !== this._playAttempt) return;
                console.warn('Ошибка воспроизведения аудио:', err);
                this.isPlaying = false;
                this.isLoading = false;
                this.stopVisualizer();
            });
        },

        pausePlayback() {
            this._playAttempt++;
            this.audioElement?.pause();
            this.isPlaying = false;
            this.isLoading = false;
            this.stopVisualizer();
        },

        playTrack(track, playlist = []) {
            if (!track) return;
            const trackPath = track.path || track.file_path || '';
            if (sameTrack(this.currentTrack, track)) {
                this.togglePlay();
                return;
            }

            this.beginPlayback();
            this.currentTrack = track;
            this.isVisible = true;
            this.currentTime = 0;
            this.duration = track.duration || 0;

            const trackId = track.id || trackPath;

            if (playlist && playlist.length > 0) {
                this.playlist = playlist.filter(item => (item.type === 'file' || item.file_path) && (item.extension === '.mp3' || (item.file_path && item.file_path.endsWith('.mp3')) || item.stream_url));
            }
            this.currentIndex = this.playlist.findIndex(item => sameTrack(item, track));

            const streamUrl = track.stream_url || `/api/tracks/${trackId}/stream`;

            this.ensureAudioContext();

            if (this.audioElement) {
                this.audioElement.src = streamUrl;
                this.audioElement.load();
                this.startPlayback();
            }

            // Загружаем тексты песен и метаданные трека
            this.loadLyrics({ ...track, path: trackPath });
            this.fetchTrackSpecs({ ...track, path: trackPath, id: trackId });
        },

        playPreviewStream(streamUrl, title, artist) {
            if (!streamUrl) return;
            if (this.currentTrack && this.currentTrack.preview_url === streamUrl && this.isPlaying) {
                this.togglePlay();
                return;
            }
            this.beginPlayback();
            this.currentIndex = -1;
            this.currentTrack = {
                title: title || 'Предпрослушивание',
                artist: artist || 'Фрагмент (15 сек)',
                duration: 15,
                preview_url: streamUrl,
            };
            this.isVisible = true;
            this.currentTime = 0;
            this.duration = 15;
            this.ensureAudioContext();
            if (this.audioElement) {
                this.audioElement.src = streamUrl;
                this.audioElement.load();
                this.startPlayback();
            }
        },

        playCensorshipSpot(streamUrl, spot, trackTitle, trackArtist) {
            if (!streamUrl || !spot) return;

            // Смещение на 2 секунды назад для контекста
            const startTime = Number.isFinite(spot.start_sec) ? Math.max(0, spot.start_sec) : Math.max(0, (spot.time_sec || 0) - 2.0);
            const stopDuration = Number.isFinite(spot.end_sec) ? Math.max(0.2, Math.min(60, spot.end_sec - startTime)) : 5.0;

            const version = this.beginPlayback();
            this.currentIndex = -1;
            this.currentTrack = {
                title: trackTitle || 'Отслушивание точки',
                artist: `${trackArtist || ''} • «${spot.word}» (${spot.time_str || ''})`,
                duration: stopDuration,
                stream_url: streamUrl,
            };
            this.isVisible = true;

            this.ensureAudioContext();

            if (this.audioElement) {
                const audio = this.audioElement;
                const applySeek = () => {
                    if (version !== this._playbackVersion) return;
                    try {
                        audio.currentTime = startTime;
                    } catch (e) {
                        // Ignore seek exceptions
                    }
                };

                const isSameSrc = audio.src && audio.src.includes(streamUrl);
                if (!isSameSrc) {
                    audio.src = streamUrl;
                    audio.load();
                    if (audio.readyState >= 1) {
                        applySeek();
                    } else {
                        this._spotSeek = applySeek;
                        audio.addEventListener('loadedmetadata', applySeek, { once: true });
                    }
                } else {
                    applySeek();
                }

                this.startPlayback(() => {
                    applySeek();
                    this._spotTimer = setTimeout(() => {
                        if (version !== this._playbackVersion) return;
                        this._spotTimer = null;
                        this.pausePlayback();
                    }, stopDuration * 1000);
                });
            }

            const toastMsg = `🎧 Точка: «${spot.word}» (${spot.time_str || ''})${spot.line_text ? '\n' + spot.line_text : ''}`;
            if (window.showToast) {
                window.showToast(toastMsg, 'info');
            } else if (window.Alpine && window.Alpine.store('app') && window.Alpine.store('app').toast) {
                window.Alpine.store('app').toast(toastMsg, 'info');
            }
        },

        togglePlay() {
            if (!this.audioElement || !this.currentTrack) return;

            this.ensureAudioContext();

            if (this.isPlaying) {
                this.pausePlayback();
            } else {
                if (this.audioElement.error) this.audioElement.load();
                this.startPlayback();
            }
        },

        seek(time) {
            if (!this.audioElement || isNaN(time)) return;
            const targetTime = Math.max(0, Math.min(this.duration || Infinity, time));
            this.audioElement.currentTime = targetTime;
            this.currentTime = targetTime;
            this.updateCurrentLyricIndex(targetTime);
        },

        next() {
            if (!this.playlist || this.playlist.length === 0 || this.currentIndex === -1) return;
            const nextIdx = (this.currentIndex + 1) % this.playlist.length;
            this.playTrack(this.playlist[nextIdx], this.playlist);
        },

        prev() {
            if (!this.playlist || this.playlist.length === 0 || this.currentIndex === -1) return;
            if (this.currentTime > 3) {
                this.seek(0);
                return;
            }
            const prevIdx = (this.currentIndex - 1 + this.playlist.length) % this.playlist.length;
            this.playTrack(this.playlist[prevIdx], this.playlist);
        },

        setVolume(val) {
            this.volume = Math.max(0, Math.min(1, val));
            if (this.isMuted && this.volume > 0) {
                this.isMuted = false;
            }
            if (this.audioElement) {
                this.audioElement.volume = this.isMuted ? 0 : this.volume;
            }
            try {
                localStorage.setItem('mm_player_volume', String(this.volume));
            } catch (e) {
                // Ignore storage errors
            }
        },

        toggleMute() {
            this.isMuted = !this.isMuted;
            if (this.audioElement) {
                this.audioElement.volume = this.isMuted ? 0 : this.volume;
            }
        },

        toggleLoop() {
            if (this.loopMode === 'none') {
                this.loopMode = 'all';
            } else if (this.loopMode === 'all') {
                this.loopMode = 'one';
            } else {
                this.loopMode = 'none';
            }
        },

        toggleShuffle() {
            this.isShuffle = !this.isShuffle;
            if (this.isShuffle) {
                this.shuffleQueue();
            }
        },

        // ==================== ОЧЕРЕДЬ (TAPE RACK) ====================

        removeFromQueue(index) {
            if (index < 0 || index >= this.playlist.length) return;
            if (index === this.currentIndex) {
                if (this.playlist.length > 1) {
                    const nextIdx = (this.currentIndex + 1) % this.playlist.length;
                    const nextTrack = this.playlist[nextIdx];
                    this.playlist.splice(index, 1);
                    this.playTrack(nextTrack, this.playlist);
                } else {
                    this.playlist = [];
                    this.currentIndex = -1;
                    this.close();
                }
            } else {
                this.playlist.splice(index, 1);
                if (this.currentTrack) {
                    this.currentIndex = this.playlist.findIndex(track => sameTrack(track, this.currentTrack));
                }
            }
        },

        moveInQueue(fromIdx, toIdx) {
            if (fromIdx < 0 || fromIdx >= this.playlist.length || toIdx < 0 || toIdx >= this.playlist.length) return;
            const item = this.playlist.splice(fromIdx, 1)[0];
            this.playlist.splice(toIdx, 0, item);
            if (this.currentTrack) {
                this.currentIndex = this.playlist.findIndex(track => sameTrack(track, this.currentTrack));
            }
        },

        clearQueue() {
            if (this.currentTrack) {
                this.playlist = [this.currentTrack];
                this.currentIndex = 0;
            } else {
                this.playlist = [];
                this.currentIndex = -1;
            }
        },

        shuffleQueue() {
            if (this.playlist.length <= 2) return;
            const current = this.currentTrack;
            const others = this.playlist.filter((_, i) => i !== this.currentIndex);
            for (let i = others.length - 1; i > 0; i--) {
                const j = Math.floor(Math.random() * (i + 1));
                [others[i], others[j]] = [others[j], others[i]];
            }
            this.playlist = current ? [current, ...others] : others;
            this.currentIndex = current ? 0 : -1;
        },

        get queueTotalDuration() {
            if (!this.playlist || this.playlist.length === 0) return 0;
            return this.playlist.reduce((acc, t) => acc + (t.duration || 0), 0);
        },

        // ==================== WEB AUDIO API СПЕКТРОАНАЛИЗАТОР ====================

        startVisualizer() {
            if (this.visualizerRunning || !this.isPlaying ||
                (!this.spectrumVisible && !this.levelMeterVisible)) return;
            this.visualizerRunning = true;
            this.renderVisualizer();
        },

        stopVisualizer() {
            this.visualizerRunning = false;
            if (this.animationFrameId) {
                cancelAnimationFrame(this.animationFrameId);
                this.animationFrameId = null;
            }
            this.updateLevelMeter(0, 0);
        },

        renderVisualizer() {
            if (!this.visualizerRunning) return;

            if (!this.isPlaying || Alpine.store('app')?.activeTab !== 'player') {
                this.stopVisualizer();
                return;
            }

            const freqData = new Uint8Array(32);
            this.analyserNode?.getByteFrequencyData(freqData);
            if (this.spectrumVisible) this.renderSpectrum(freqData);

            if (this.levelMeterVisible) {
                let sumL = 0;
                let sumR = 0;
                const binsPerChannel = freqData.length / 2;
                for (let i = 0; i < binsPerChannel; i++) {
                    sumL += freqData[i];
                    sumR += freqData[i + binsPerChannel];
                }
                const maxSum = binsPerChannel * 255;
                this.updateLevelMeter(Math.round(sumL * 100 / maxSum), Math.round(sumR * 100 / maxSum));
            }

            this.animationFrameId = requestAnimationFrame(() => this.renderVisualizer());
        },

        renderSpectrum(freqData) {
            const ctx = this.canvasCtx;
            const width = this.canvasEl.width;
            const height = this.canvasEl.height;

            ctx.fillStyle = '#141414';
            ctx.fillRect(0, 0, width, height);

            // Отрисовка тонкой измерительной сетки (децибельные уровни)
            ctx.strokeStyle = 'rgba(255, 255, 255, 0.04)';
            ctx.lineWidth = 1;
            const gridLines = 5;
            for (let i = 1; i <= gridLines; i++) {
                const y = Math.floor((height / (gridLines + 1)) * i);
                ctx.beginPath();
                ctx.moveTo(0, y);
                ctx.lineTo(width, y);
                ctx.stroke();
            }

            const binCount = freqData.length;
            const paddingX = 16 * (window.devicePixelRatio || 1);
            const usableWidth = width - paddingX * 2;
            const gap = 3 * (window.devicePixelRatio || 1);
            const barWidth = Math.max(2, (usableWidth - gap * (binCount - 1)) / binCount);

            const gravity = 0.5 * (window.devicePixelRatio || 1);
            for (let i = 0; i < binCount; i++) {
                const normalized = freqData[i] / 255;
                const barHeight = Math.max(2, normalized * (height - 30));

                const x = paddingX + i * (barWidth + gap);
                const y = height - 16 - barHeight;

                // Пик-холд с физикой гравитации
                if (barHeight >= this.peakValues[i]) {
                    this.peakValues[i] = barHeight;
                    this.peakVelocities[i] = 0;
                } else {
                    this.peakVelocities[i] += gravity * 0.15;
                    this.peakValues[i] = Math.max(2, this.peakValues[i] - this.peakVelocities[i]);
                }

                ctx.fillStyle = '#bdbdbd';
                ctx.fillRect(x, y, barWidth, barHeight);

                const peakY = height - 16 - this.peakValues[i];
                ctx.fillStyle = '#fafafa';
                ctx.fillRect(x, peakY, barWidth, 2 * (window.devicePixelRatio || 1));
            }

            // Частотные подписи внизу
            ctx.fillStyle = '#bdbdbd';
            ctx.font = `${Math.floor(9 * (window.devicePixelRatio || 1))}px monospace`;
            ctx.textAlign = 'center';
            const labels = ['32', '64', '125', '250', '500', '1k', '2k', '4k', '8k', '16k'];
            const step = Math.floor(binCount / labels.length);
            for (let j = 0; j < labels.length; j++) {
                const targetIdx = Math.min(binCount - 1, j * step);
                const lblX = paddingX + targetIdx * (barWidth + gap) + barWidth / 2;
                ctx.fillText(labels[j], lblX, height - 4);
            }
        },

        updateLevelMeter(left, right) {
            const barL = document.getElementById('vu-meter-bar-l');
            const barR = document.getElementById('vu-meter-bar-r');
            const valL = document.getElementById('vu-meter-val-l');
            const valR = document.getElementById('vu-meter-val-r');
            if (barL) barL.style.width = left + '%';
            if (barR) barR.style.width = right + '%';
            if (valL) valL.textContent = left + '%';
            if (valR) valR.textContent = right + '%';
        },

        // ==================== КАРАОКЕ LRC ====================

        resetLyrics() {
            this._lyricsRequest++;
            this.lyricsLines = [];
            this.rawLyrics = '';
            this.lyricsKind = 'none';
            this.currentLyricIndex = -1;
            this.lyricsLoading = false;
            this.lyricsError = null;
            const container = document.getElementById('lyrics-scroll-container');
            if (container) container.scrollTop = 0;
        },

        async loadLyrics(track) {
            const trackPath = track ? (track.path || track.file_path) : null;
            this.resetLyrics();
            if (!trackPath) return;
            const request = this._lyricsRequest;
            this.lyricsLoading = true;

            try {
                const res = await window.api.raw(`/lyrics?path=${encodeURIComponent(trackPath)}`);
                if (!res.ok) throw new Error('Lyrics fetch failed');
                const data = await res.json();
                if (request !== this._lyricsRequest) return;
                const text = data.content || data.lyrics || '';
                if (!text.trim()) return;

                if (data.kind === 'lrc' || data.synced) {
                    this.lyricsLines = this.parseLRC(text);
                    if (this.lyricsLines.length) {
                        this.lyricsKind = 'lrc';
                        this.updateCurrentLyricIndex(this.currentTime);
                        return;
                    }
                }

                this.lyricsKind = 'txt';
                this.rawLyrics = text;
            } catch (e) {
                if (request !== this._lyricsRequest) return;
                console.warn('Lyrics load error:', e);
                this.lyricsError = 'Не удалось загрузить текст песни.';
            } finally {
                if (request === this._lyricsRequest) this.lyricsLoading = false;
            }
        },

        parseLRC(text) {
            if (!text) return [];
            const lines = [];
            const rawLines = text.split(/\r?\n/);
            const timeRegex = /\[(\d{1,3}):(\d{2}(?:\.\d{1,3})?)\]/g;

            for (const line of rawLines) {
                const trimmed = line.trim();
                if (!trimmed) continue;
                if (/^\[[a-zA-Z]+:/.test(trimmed)) continue; // Метаданные тегов [ar:], [ti:]

                const matches = [...trimmed.matchAll(timeRegex)];
                if (matches.length > 0) {
                    const lyricText = trimmed.replace(timeRegex, '').trim();
                    for (const match of matches) {
                        const min = parseInt(match[1], 10);
                        const sec = parseFloat(match[2]);
                        const totalSec = min * 60 + sec;
                        lines.push({
                            time: totalSec,
                            text: lyricText || '♪'
                        });
                    }
                }
            }
            lines.sort((a, b) => a.time - b.time);
            return lines;
        },

        updateCurrentLyricIndex(curTime) {
            if (!this.lyricsLines || this.lyricsLines.length === 0 || this.lyricsKind !== 'lrc') return;
            let idx = -1;
            for (let i = 0; i < this.lyricsLines.length; i++) {
                if (curTime >= this.lyricsLines[i].time) {
                    idx = i;
                } else {
                    break;
                }
            }

            if (idx !== this.currentLyricIndex) {
                this.currentLyricIndex = idx;
                this.scrollToCurrentLyric();
            }
        },

        scrollToCurrentLyric() {
            if (!this.autoScrollLyrics || this.centerDeckMode !== 'lyrics' ||
                Alpine.store('app').activeTab !== 'player') return;

            Alpine.nextTick(() => {
                const container = document.getElementById('lyrics-scroll-container');
                if (!this.autoScrollLyrics || !container?.clientHeight) return;
                const line = document.getElementById(`lyric-line-${this.currentLyricIndex}`);
                const isMobile = window.matchMedia('(width < 768px)').matches;
                const top = line ? line.offsetTop - (isMobile ? line.offsetHeight / 2 : (container.clientHeight - line.offsetHeight) / 2) : 0;
                const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
                container.scrollTo({ top, behavior: reducedMotion ? 'instant' : 'smooth' });
            });
        },

        toggleLyricsFollow() {
            this.autoScrollLyrics = !this.autoScrollLyrics;
            if (this.autoScrollLyrics) {
                this.scrollToCurrentLyric();
                return;
            }

            const container = document.getElementById('lyrics-scroll-container');
            container?.scrollTo({ top: container.scrollTop, behavior: 'instant' });
        },

        openLyricsEditor() {
            if (!this.trackPath) return;
            const track = this.currentTrack;
            Alpine.store('app').openLyricsModal(track.path ? track : { ...track, path: this.trackPath });
        },

        // ==================== СВЕДЕНИЯ О ФАЙЛЕ ====================

        async fetchTrackSpecs(track) {
            if (!track) return;
            const version = this._playbackVersion;
            try {
                const id = track.id || track.path;
                const res = await window.api.raw(`/api/tracks/${encodeURIComponent(id)}/metadata`);
                if (res.ok) {
                    const data = await res.json();
                    if (version !== this._playbackVersion) return;
                    this.techSpecs = {
                        bitrate: data.bitrate_kbps,
                        sampleRate: data.sample_rate,
                        fileSize: data.file_size || track.file_size || null,
                        trackHash: String(data.id || track.id || '—').slice(0, 16),
                        codec: data.codec?.toUpperCase(),
                        trackNumber: data.track_number || null,
                        year: data.year || null,
                        genre: data.genre || '—'
                    };
                }
            } catch (e) {
                if (version === this._playbackVersion) console.warn('Metadata fetch error:', e);
            }
        },

        // ==================== ОБРАБОТЧИКИ СОБЫТИЙ AUDIO ====================

        onTimeUpdate() {
            if (this.audioElement) {
                this.currentTime = this.audioElement.currentTime;
                if (!this.duration && this.audioElement.duration && !isNaN(this.audioElement.duration)) {
                    this.duration = this.audioElement.duration;
                }
                this.updateCurrentLyricIndex(this.currentTime);
            }
        },

        onDurationChange() {
            if (this.audioElement && this.audioElement.duration && !isNaN(this.audioElement.duration)) {
                this.duration = this.audioElement.duration;
            }
        },

        onEnded() {
            if (this.loopMode === 'one') {
                this.seek(0);
                this.startPlayback();
                return;
            }
            if (this.playlist && this.playlist.length > 0) {
                if (this.currentIndex < this.playlist.length - 1) {
                    this.next();
                } else if (this.loopMode === 'all') {
                    this.next();
                } else {
                    this.isPlaying = false;
                    this.stopVisualizer();
                }
            } else {
                this.isPlaying = false;
                this.stopVisualizer();
            }
        },

        onError(e) {
            if (!this.currentTrack || !this.audioElement?.error) return;
            this._playAttempt++;
            this.isLoading = false;
            this.isPlaying = false;
            this.stopVisualizer();
            console.error('Ошибка воспроизведения аудио:', e);
            if (Alpine.store('app') && Alpine.store('app').toast) {
                Alpine.store('app').toast('Ошибка стриминга аудиофайла', 'error');
            }
        },

        close() {
            this.beginPlayback();
            this.currentTrack = null;
            this.currentIndex = -1;
            this.isVisible = false;
            if (this.audioElement) {
                this.audioElement.pause();
                this.audioElement.removeAttribute('src');
                this.audioElement.load();
            }
            this.stopVisualizer();
        },

        // ==================== НАВИГАЦИЯ И ВКЛАДКИ ====================

        openPlayerTab(mode) {
            Alpine.store('app').activeTab = 'player';
            if (mode) this.centerDeckMode = mode;
            this.onTabOpened();
            Alpine.nextTick(() => {
                const heading = document.getElementById('player-title');
                const target = mode === 'lyrics' ? document.getElementById('player-lyrics-view-button') : heading;
                const scrollTarget = mode === 'lyrics' && window.matchMedia('(width < 768px)').matches
                    ? target?.closest('.player-monitor')
                    : heading;
                scrollTarget?.scrollIntoView({ block: 'start' });
                target?.focus({ preventScroll: true });
            });
        },

        onTabOpened() {
            if (this.currentTrack) this.ensureAudioContext();
            this.scrollToCurrentLyric();
        },

        setCenterDeckMode(mode) {
            this.centerDeckMode = mode;
            this.scrollToCurrentLyric();
        },

        // ==================== УТИЛИТЫ ФОРМАТИРОВАНИЯ ====================

        formatDuration(sec) {
            if (sec === 0) return '0:00';
            if (sec === null || sec === undefined || isNaN(sec) || sec < 0) return '0:00';
            if (window.AppFormatters && window.AppFormatters.formatDuration) {
                return window.AppFormatters.formatDuration(sec);
            }
            const m = Math.floor(sec / 60);
            const s = Math.floor(sec % 60);
            return `${m}:${s < 10 ? '0' : ''}${s}`;
        },

        formatBytes(bytes) {
            if (!bytes || isNaN(bytes)) return '—';
            const mb = bytes / (1024 * 1024);
            return `${mb.toFixed(1)} MB`;
        }
    });
});
