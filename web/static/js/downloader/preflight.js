/**
 * Pre-Flight Check & Track Selection Controller (Alpine.js Store).
 * Предварительная проверка релиза, дедупликация и выборочная загрузка дорожек.
 */
document.addEventListener('alpine:init', () => {
    Alpine.store('preflight', {
        isOpen: false,
        isLoading: false,
        isStartingDownload: false,
        url: '',
        source: 'auto',
        preflightId: '',
        requestId: 0,
        error: '',
        downloadError: '',
        auditionIndex: null,
        release: null,
        coverFailed: false,
        tracks: [],
        summary: null,
        selectedIndices: {},
        hideExisting320k: false,

        open(rawUrl, source = 'auto') {
            if (this.isStartingDownload) return;
            this.reset();
            this.url = (rawUrl || '').trim();
            this.source = source || 'auto';
            if (!this.url) {
                if (Alpine.store('app')) {
                    Alpine.store('app').toast('Введите корректный URL для предпросмотра', 'warning');
                }
                return;
            }
            this.isOpen = true;
            this.fetchPreflight();
        },

        reset() {
            this.requestId++;
            this.error = '';
            this.downloadError = '';
            this.auditionIndex = null;
            this.isLoading = false;
            this.isStartingDownload = false;
            this.release = null;
            this.coverFailed = false;
            this.preflightId = '';
            this.tracks = [];
            this.summary = null;
            this.selectedIndices = {};
            this.hideExisting320k = false;
        },

        close() {
            this.requestId++;
            this.isLoading = false;
            this.isOpen = false;
        },

        setPreflightData(url, source, data) {
            this.reset();
            this.url = url;
            this.source = source;
            this.preflightId = data.preflight_id;
            this.release = data.release || null;
            this.tracks = data.tracks || [];
            this.summary = data.summary || null;

            this.selectedIndices = Object.fromEntries(
                this.tracks.filter(track => track.default_selected).map(track => [track.index, true])
            );
            this.isOpen = true;
        },

        async fetchPreflight() {
            if (!this.url || this.isLoading) return;
            const requestId = ++this.requestId;
            this.error = '';
            this.isLoading = true;
            try {
                const resp = await window.api.raw('/downloads/preflight', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ url: this.url, source: this.source }),
                });
                const data = await resp.json().catch(() => ({}));
                if (!resp.ok) throw new Error(data.message || data.error || 'Не удалось проверить релиз');
                if (!data.release) throw new Error('В источнике не найден треклист релиза');
                if (requestId === this.requestId) this.setPreflightData(this.url, this.source, data);
            } catch (err) {
                if (requestId === this.requestId) this.error = err.message;
            } finally {
                if (requestId === this.requestId) this.isLoading = false;
            }
        },

        get sourceLabel() {
            if (this.source !== 'auto') {
                return {
                    soundcloud: 'SoundCloud', deezer: 'Deezer', spotify: 'Spotify',
                    applemusic: 'Apple Music', youtube: 'YouTube / YT Music', yandex: 'Яндекс Музыка',
                    torrent: 'Торрент / Magnet',
                }[this.source] || this.source;
            }
            try {
                return new URL(this.url.includes('://') ? this.url : 'https://' + this.url).hostname.replace(/^www\./, '');
            } catch {
                return '';
            }
        },

        trackStatus(status) {
            return {
                NEW: 'Новый',
                EXISTS_UPGRADE_AVAILABLE: 'Можно улучшить',
                EXISTS_HIGH_QUALITY: 'Уже в медиатеке',
            }[status] || 'Статус неизвестен';
        },

        get playingLibraryTrack() {
            const player = Alpine.store('player');
            const path = player.currentTrack?.path || player.currentTrack?.file_path;
            return !!path && this.tracks.some(track => track.existing_track?.file_path === path);
        },

        isLibraryTrackPlaying(track) {
            const player = Alpine.store('player');
            const path = player.currentTrack?.path || player.currentTrack?.file_path;
            return !!path && player.isPlaying && this.auditionIndex === track.index && path === track.existing_track?.file_path;
        },

        playLibraryTrack(track) {
            const existing = track.existing_track;
            if (!existing?.file_path) return;
            this.auditionIndex = track.index;
            Alpine.store('player').playTrack({
                path: existing.file_path,
                title: existing.title || track.title,
                artist: existing.artist || track.artist,
                stream_url: '/api/stream?path=' + encodeURIComponent(existing.file_path),
            });
        },

        get visibleTracks() {
            if (!this.hideExisting320k) {
                return this.tracks;
            }
            return this.tracks.filter(t => t.status !== 'EXISTS_HIGH_QUALITY');
        },

        get selectedCount() {
            return Object.keys(this.selectedIndices).filter(k => this.selectedIndices[k]).length;
        },

        get isAllSelected() {
            return this.visibleTracks.length > 0 && this.visibleTracks.every(track => this.isSelected(track.index));
        },

        get isIndeterminate() {
            return !this.isAllSelected && this.visibleTracks.some(track => this.isSelected(track.index));
        },

        toggleSelectAll(checked) {
            const next = { ...this.selectedIndices };
            for (const track of this.visibleTracks) {
                if (checked) next[track.index] = true;
                else delete next[track.index];
            }
            this.selectedIndices = next;
        },

        selectOnlyNewAndUpgrade() {
            const next = {};
            for (const tr of this.tracks) {
                if (tr.status === 'NEW' || tr.status === 'EXISTS_UPGRADE_AVAILABLE') {
                    next[tr.index] = true;
                }
            }
            this.selectedIndices = next;
        },

        selectOnlyNew() {
            const next = {};
            for (const tr of this.tracks) {
                if (tr.status === 'NEW') {
                    next[tr.index] = true;
                }
            }
            this.selectedIndices = next;
        },

        toggleTrack(index) {
            const copy = { ...this.selectedIndices };
            if (copy[index]) {
                delete copy[index];
            } else {
                copy[index] = true;
            }
            this.selectedIndices = copy;
        },

        isSelected(index) {
            return !!this.selectedIndices[index];
        },

        async startDownload() {
            if (this.isStartingDownload || !this.release) return;
            const selected = Object.keys(this.selectedIndices)
                .filter(k => this.selectedIndices[k])
                .map(k => parseInt(k, 10))
                .sort((a, b) => a - b);

            if (selected.length === 0) {
                if (Alpine.store('app')) {
                    Alpine.store('app').toast('Выберите хотя бы один трек для загрузки', 'warning');
                }
                return;
            }

            this.isStartingDownload = true;
            this.downloadError = '';
            try {
                const resp = await window.api.raw('/downloads', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        url: this.url,
                        source: this.source,
                        selected_track_indices: selected,
                        preflight_id: this.preflightId,
                    }),
                });

                if (!resp.ok) {
                    const err = await resp.json().catch(() => ({}));
                    throw new Error(err.message || err.error || 'Ошибка постановки задачи');
                }

                const job = await resp.json();
                const totalTracks = this.tracks.length;
                this.close();

                if (Alpine.store('app')) {
                    Alpine.store('app').currentJobId = job.id;
                    Alpine.store('app').toast(`Задача добавлена в очередь (${selected.length} из ${totalTracks} треков)`, 'info');
                }

                // Уведомляем компонент загрузки о созданной задаче
                window.dispatchEvent(new CustomEvent('job-created', {
                    detail: { job, url: this.url }
                }));
            } catch (err) {
                this.downloadError = err.message;
            } finally {
                this.isStartingDownload = false;
            }
        }
    });
});

window.DownloaderPreflight = {
    open(url, source) {
        const store = Alpine.store('preflight');
        if (store) {
            store.open(url, source);
        }
    }
};
