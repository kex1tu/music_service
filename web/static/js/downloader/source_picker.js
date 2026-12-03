// Состояние предпрослушивания принадлежит окну, в котором его запустили.
function sourcePickerDialog() {
    return {
        previewUrl: '',
        previewTitle: '',
        previewError: '',
        view: null,

        syncDialog(open, view) {
            if (!open || this.view !== view) this.stopPreview();
            this.view = view;
            if (open && !this.$el.open) this.$el.showModal();
            if (!open && this.$el.open) this.$el.close();
        },

        listenTo(url, title) {
            if (!url) return;
            if (this.previewUrl === url) {
                this.stopPreview();
                return;
            }
            const player = Alpine.store('player');
            if (player?.isPlaying) player.togglePlay();
            this.previewUrl = url;
            this.previewTitle = title;
            this.previewError = '';
            const audio = this.$refs.sourcePreviewAudio;
            audio.src = '/api/downloads/preview?url=' + encodeURIComponent(url);
            audio.play().catch(() => {});
        },

        stopPreview() {
            if (!this.previewUrl) return;
            const audio = this.$refs.sourcePreviewAudio;
            audio.pause();
            audio.removeAttribute('src');
            audio.load();
            this.previewUrl = '';
            this.previewError = '';
        },

        onPreviewError() {
            if (this.previewUrl) this.previewError = 'Не удалось воспроизвести фрагмент. Попробуйте другой источник.';
        },

        searchWithPolicy() {
            this.stopPreview();
            this.picker[this.policySearch]();
        },

        sourceName(source) {
            return {
                ytmusic: 'YouTube Music',
                ytmusic_album: 'YouTube Music',
                youtube: 'YouTube',
                soundcloud: 'SoundCloud',
                soundcloud_set: 'SoundCloud',
                bandcamp: 'Bandcamp',
                direct_url: 'По ссылке',
            }[source] || source || 'Источник';
        },

        durationText(seconds) {
            return seconds > 0 ? window.AppFormatters.formatDuration(seconds) : 'Длительность неизвестна';
        },

        durationDifference(target, candidate) {
            if (!(target > 0 && candidate > 0)) return '';
            const delta = candidate - target;
            return delta === 0 ? 'Та же длительность' : `Разница ${delta > 0 ? '+' : ''}${delta} с`;
        },

        versionText(claim) {
            return { uncensored: 'Без цензуры', clean: 'С цензурой' }[claim] || 'Версия не подтверждена';
        },
    };
}

/**
 * Track Source Picker Controller (Alpine.js Store).
 * Интерактивный модальный контроллер ручного выбора и привязки источника трека.
 */
document.addEventListener('alpine:init', () => {
    Alpine.store('sourcePicker', {
        isOpen: false,
        activeTab: 'search', // 'direct' | 'search'

        // Контекст открытого трека
        context: {
            jobId: null,
            trackId: null,
            trackNumber: 1,
            title: '',
            artist: '',
            album: '',
            expectedDuration: 0,
            albumPath: null,
            mode: 'queue', // 'queue' | 'missing'
        },

        // Вкладка 1: Прямая ссылка
        directUrl: '',

        // Вкладка 2: Мульти-поиск кандидатов
        searchQuery: '',
        versionPolicy: "release",
        searchSerial: 0,
        soundCloudLimit: 30,
        hasMoreSoundCloud: false,
        explain(e) {
            const names = { title_mismatch: 'Другое название', artist_mismatch: 'Другой исполнитель', version_mismatch: 'Другая версия записи', duration_mismatch: 'Существенное отличие длительности', short_title_mismatch: 'Короткое название не совпало', remix_identity_unknown: 'Не подтверждён тот же ремикс', version_detail_mismatch: 'Другая редакция версии' };
            return (e?.conflicts || []).map(v => names[v] || v).join(' · ');
        },
        isLoadingCandidates: false,
        candidates: [],
        manualSoundCloudCandidate: null,
        candidatesError: null,
        selectedCandidate: null,

        // Состояние отправки / инлайн-прогресс
        isSubmitting: false,
        submitError: null,

        openForQueueTrack(job, track) {
            this.reset();
            this.versionPolicy = track.version_policy || 'release';
            this.context = {
                jobId: job ? job.id : null,
                trackId: track.track_id || track.id || '',
                isrc: track.isrc || '',
                trackNumber: track.track_number || 1,
                discNumber: track.disc_number || 1,
                title: track.title || '',
                artist: track.artist || (job ? job.artist_name : '') || '',
                album: track.album || (job ? job.album_title : '') || '',
                expectedDuration: track.duration || 0,
                error: track.error || '',
                albumPath: job ? job.target_album_path : null,
                mode: 'queue',
            };
            this.directUrl = '';
            this.searchQuery = `${this.context.artist} - ${this.context.title}`.trim();
            if (this.searchQuery === '-') this.searchQuery = '';
            this.isOpen = true;
            this.activeTab = 'search';
            this.searchCandidates();
        },

        openForMissingTrack(album, track) {
            this.reset();
            const art = track.artist || album.artist || '';
            const tit = track.title || `Трек #${track.track_number}`;
            this.context = {
                jobId: null,
                trackId: track.track_number ? `missing_${track.disc_number || 1}_${track.track_number}` : '',
                isrc: track.isrc || '',
                trackNumber: track.track_number || 1,
                discNumber: track.disc_number || 1,
                deezerId: track.deezer_id || '',
                title: tit,
                artist: art,
                album: album.album || '',
                expectedDuration: track.duration || 0,
                albumPath: album.path || null,
                mode: 'missing',
            };
            this.directUrl = '';
            this.searchQuery = `${art} - ${tit}`.trim();
            if (this.searchQuery === '-') this.searchQuery = '';
            this.isOpen = true;
            this.activeTab = 'search';
            this.searchCandidates();
        },

        close() {
            if (this.isSubmitting) return;
            this.isOpen = false;
            this.reset();
        },

        reset() {
            const picker = Alpine.store('soundCloudPicker');
            if (picker?.mode === 'track') picker.close();
            this.soundCloudLimit = 30;
            this.hasMoreSoundCloud = false;
            this.searchSerial++;
            this.versionPolicy = 'release';
            this.directUrl = '';
            this.searchQuery = '';
            this.isLoadingCandidates = false;
            this.candidates = [];
            this.manualSoundCloudCandidate = null;
            this.candidatesError = null;
            this.selectedCandidate = null;
            this.isSubmitting = false;
            this.submitError = null;
        },

        openSoundCloudSearch() {
            const scp = Alpine.store('soundCloudPicker');
            if (scp) {
                scp.openForTrack(this.context);
            }
        },

        addCustomSoundCloudTrack(item) {
            if (!item || !item.url) return;
            const dur = item.duration || 0;
            const delta = (this.context.expectedDuration > 0 && dur > 0) ? (dur - this.context.expectedDuration) : 0;
            const cand = {
                id: item.id || ('sc_' + Math.random().toString(36).slice(2, 8)),
                source: 'soundcloud',
                title: item.title,
                uploader: item.uploader || item.artist || 'SoundCloud',
                url: item.url,
                duration: dur,
                delta_seconds: delta,
                is_topic: false,
                search_incomplete: false,
            };
            const existingIdx = this.candidates.findIndex(c => c.url === cand.url);
            if (existingIdx >= 0) {
                this.candidates.splice(existingIdx, 1);
            }
            this.manualSoundCloudCandidate = cand;
            this.candidates.unshift(cand);
            this.selectCandidate(cand);
            this.activeTab = 'search';
            this.candidatesError = null;
            if (Alpine.store('app') && typeof Alpine.store('app').toast === 'function') {
                Alpine.store('app').toast('Трек SoundCloud добавлен в список кандидатов', 'info');
            }
        },

        loadMoreCandidates() {
            if (this.isLoadingCandidates || !this.hasMoreSoundCloud) return;
            this.soundCloudLimit = Math.min(100, this.soundCloudLimit + 30);
            this.searchCandidates(true);
        },

        async searchCandidates(expand = false) {
            const serial = ++this.searchSerial;
            if (!expand) this.soundCloudLimit = 30;
            const q = this.searchQuery.trim();
            if (!q && !this.context.title) return;

            this.isLoadingCandidates = true;
            this.candidatesError = null;
            if (!expand) {
                this.candidates = [];
                this.selectedCandidate = null;
                this.submitError = null;
            }

            try {
                const params = new URLSearchParams({
                    artist: this.context.artist || '',
                    title: this.context.title || '',
                    duration: String(this.context.expectedDuration || 0),
                    version_policy: this.versionPolicy,
                    isrc: this.context.isrc || '',
                    q: q,
                    soundcloud_limit: String(this.soundCloudLimit),
                });

                const res = await window.api.raw(`/api/downloads/candidates?${params.toString()}`);
                if (!res.ok) {
                    const errData = await res.json().catch(() => ({}));
                    throw new Error(errData.error || `HTTP ${res.status}: Ошибка поиска кандидатов`);
                }

                const data = await res.json();
                if (serial !== this.searchSerial) return;
                this.candidates = data.candidates || [];
                this.hasMoreSoundCloud = this.soundCloudLimit < 100 && this.candidates.filter(candidate => candidate.source === 'soundcloud').length >= this.soundCloudLimit;
                const manual = this.manualSoundCloudCandidate;
                if (manual) this.candidates = [manual, ...this.candidates.filter(candidate => candidate.url !== manual.url)];
                if (this.selectedCandidate) {
                    this.selectedCandidate = this.candidates.find(candidate => candidate.url === this.selectedCandidate.url) || null;
                }
                if (this.candidates.length === 0) {
                    this.candidatesError = 'По запросу кандидатов не найдено. Попробуйте уточнить поисковый запрос.';
                }
            } catch (err) {
                if (serial !== this.searchSerial) return;
                console.error('[SourcePicker] Ошибка поиска:', err);
                this.candidatesError = err.message || 'Сбой выполнения мульти-поиска';
            } finally {
                if (serial === this.searchSerial) this.isLoadingCandidates = false;
            }
        },

        setTab(tab) {
            this.activeTab = tab;
            this.submitError = null;
        },

        selectCandidate(candidate) {
            this.selectedCandidate = candidate;
            this.submitError = null;
        },

        confirmSource() {
            const url = this.activeTab === 'direct' ? this.directUrl.trim() : this.selectedCandidate?.url;
            if (url) return this.executeBind(url);
            if (this.activeTab === 'direct') this.submitError = 'Вставьте ссылку на дорожку.';
        },

        async executeBind(targetUrl) {
            if (this.isSubmitting) return;
            this.isSubmitting = true;
            this.submitError = null;

            try {
                if (this.context.mode === 'missing') {
                    const payload = {
                        path: this.context.albumPath,
                        album_title: this.context.album,
                        artist_name: this.context.artist,
                        track_title: this.context.title,
                        track_number: this.context.trackNumber,
                        isrc: this.context.isrc || undefined,
                        disc_number: this.context.discNumber,
                        deezer_id: this.context.deezerId,
                        target_url: targetUrl,
                        version_policy: this.versionPolicy,
                        duration: this.context.expectedDuration,
                    };

                    const res = await window.api.raw('/api/downloads/backfill/bind-source', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(payload),
                    });

                    if (!res.ok) {
                        const errData = await res.json().catch(() => ({}));
                        throw new Error(errData.error || `HTTP ${res.status}: Сбой привязки источника`);
                    }
                } else {
                    const res = await window.api.raw(`/api/downloads/tracks/${encodeURIComponent(this.context.trackId)}/bind-source`, {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ target_url: targetUrl, version_policy: this.versionPolicy, job_id: this.context.jobId }),
                    });

                    if (!res.ok) {
                        const errData = await res.json().catch(() => ({}));
                        throw new Error(errData.error || `HTTP ${res.status}: Сбой привязки источника`);
                    }
                }

                const app = Alpine.store('app');
                this.isSubmitting = false;
                this.close();
                app?.queue?.wakeUpPolling();
                app?.toast('Источник привязан. Трек поставлен в очередь.', 'success');
            } catch (err) {
                console.error('[SourcePicker] Ошибка bind:', err);
                this.submitError = err.message || 'Не удалось привязать источник трека';
            } finally {
                this.isSubmitting = false;
            }
        },
    });
});
