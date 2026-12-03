// Выбор источника релиза и сопоставление его дорожек.
document.addEventListener('alpine:init', () => {
    Alpine.store('releaseSourcePicker', {
        isOpen: false,
        isLoading: false,
        isParsingUrl: false,
        isApplying: false,
        comparisonRevision: 0,
        activeTab: 'candidates', // 'candidates' | 'direct' | 'compare'

        jobId: null,
        targetPath: null,
        missingOnly: false,
        artist: '',
        album: '',

        targetTracks: [],
        candidates: [],
        selectedCandidateIndex: -1,
        versionPolicy: "release",
        searchSerial: 0,
        directSerial: 0,
        hasMoreSoundCloud: false,
        albumOffset: 0,
        playlistOffset: 0,
        albumToken: '',
        playlistToken: '',
        manualOverrides: {}, // targetIdx -> candTrack object
        activeRemapTargetIdx: null,

        directUrl: '',
        directError: '',
        errorMessage: '',
        applyError: '',

        openForJob(job) {
            if (!job) return;
            this.reset();
            this.jobId = job.id;
            this.artist = job.artist_name || '';
            this.album = job.album_title || '';
            this.targetTracks = job.tracks ? JSON.parse(JSON.stringify(job.tracks)) : [];
            if (this.targetTracks.length && this.targetTracks.every(t => t.version_policy === this.targetTracks[0].version_policy)) this.versionPolicy = this.targetTracks[0].version_policy || 'release';
            this.isOpen = true;
            this.loadCandidates();
        },

        openForMissingAlbum(album) {
            if (!album) return;
            this.reset();
            this.jobId = null;
            this.missingOnly = true;
            this.targetPath = album.path || null;
            this.artist = album.artist || '';
            this.album = album.album || '';
            this.isOpen = true;
            this.loadCandidates();
        },

        openForLibraryDirectory(path, artist, album) {
            this.reset();
            this.jobId = null;
            this.targetPath = path || null;
            this.artist = artist || '';
            this.album = album || '';
            this.isOpen = true;
            this.loadCandidates();
        },

        close() {
            if (this.isApplying) return;
            this.isOpen = false;
            this.reset();
        },

        reset() {
            const picker = Alpine.store('soundCloudPicker');
            if (picker?.mode === 'release') picker.close();
            this.hasMoreSoundCloud = false;
            this.albumOffset = 0;
            this.playlistOffset = 0;
            this.albumToken = '';
            this.playlistToken = '';
            this.searchSerial++;
            this.directSerial++;
            this.versionPolicy = 'release';
            this.isLoading = false;
            this.isParsingUrl = false;
            this.isApplying = false;
            this.activeTab = 'candidates';
            this.jobId = null;
            this.targetPath = null;
            this.missingOnly = false;
            this.artist = '';
            this.album = '';
            this.targetTracks = [];
            this.candidates = [];
            this.selectedCandidateIndex = -1;
            this.manualOverrides = {};
            this.activeRemapTargetIdx = null;
            this.directUrl = '';
            this.directError = '';
            this.errorMessage = '';
            this.applyError = '';
        },

        candidateGroups() {
            return [
                { type: 'album', label: 'Альбомы' },
                { type: 'playlist', label: 'Плейлисты' },
            ].map(group => ({
                ...group,
                items: this.candidates.map((candidate, index) => ({ candidate, index }))
                    .filter(entry => (entry.candidate.result_type || (entry.candidate.source === 'soundcloud_set' ? 'playlist' : 'album')) === group.type),
            })).filter(group => group.items.length > 0);
        },

        loadMoreCandidates() {
            if (this.isLoading || !this.hasMoreSoundCloud) return;
            this.loadCandidates(true);
        },

        async loadCandidates(expand = false) {
            const serial = ++this.searchSerial;
            if (!expand) {
                this.directSerial++;
                this.isParsingUrl = false;
                this.directError = '';
                this.albumOffset = 0;
                this.playlistOffset = 0;
                this.albumToken = '';
                this.playlistToken = '';
            }
            this.isLoading = true;
            this.errorMessage = '';
            if (!expand) {
                this.candidates = [];
                this.selectedCandidateIndex = -1;
                this.manualOverrides = {};
                this.activeRemapTargetIdx = null;
                this.applyError = '';
            }

            try {
                const params = new URLSearchParams();
                if (this.artist) params.append('artist', this.artist);
                if (this.album) params.append('album', this.album);
                params.append("version_policy", this.versionPolicy);
                params.append('soundcloud_limit', '30');
                if (expand) {
                    params.append('album_offset', String(this.albumOffset));
                    params.append('playlist_offset', String(this.playlistOffset));
                    if (this.albumToken) params.append('album_token', this.albumToken);
                    if (this.playlistToken) params.append('playlist_token', this.playlistToken);
                }
                if (this.jobId) params.append('job_id', this.jobId);
                if (this.targetPath) params.append('path', this.targetPath);
                if (this.missingOnly) params.set('missing_only', 'true');

                const res = await window.api.raw(`/api/downloads/release-candidates?${params.toString()}`);
                if (!res.ok) {
                    const errData = await res.json().catch(() => ({}));
                    throw new Error(errData.error || `HTTP ${res.status}: Ошибка поиска релизов`);
                }

                const data = await res.json();
                if (serial !== this.searchSerial) return;
                this.artist = data.artist || this.artist;
                this.album = data.album || this.album;
                if (data.target_tracks && data.target_tracks.length > 0) {
                    this.targetTracks = data.target_tracks;
                }

                const newCandidates = data.candidates || [];
                if (expand || this.candidates.length) {
                    const selectedURL = this.currentCandidate()?.url;
                    const existingUrls = new Set(this.candidates.map(candidate => candidate.url));
                    for (const cand of newCandidates) {
                        if (!existingUrls.has(cand.url)) {
                            this.candidates.push(cand);
                            existingUrls.add(cand.url);
                        }
                    }
                    if (selectedURL) {
                        this.selectedCandidateIndex = this.candidates.findIndex(candidate => candidate.url === selectedURL);
                    }
                } else {
                    this.candidates = newCandidates;
                }

                this.hasMoreSoundCloud = Boolean(data.has_more_soundcloud);
                this.albumOffset = data.album_offset ?? -1;
                this.playlistOffset = data.playlist_offset ?? -1;
                this.albumToken = data.album_token || '';
                this.playlistToken = data.playlist_token || '';

                if (this.candidates.length === 0) {
                    this.errorMessage = 'Кандидатов цельного релиза не найдено. Вы можете вставить прямую ссылку на сет или альбом.';
                }
            } catch (err) {
                if (serial !== this.searchSerial) return;
                console.error('[ReleaseSourcePicker] loadCandidates error:', err);
                this.errorMessage = err.message || 'Сбой загрузки кандидатов релиза';
            } finally {
                if (serial === this.searchSerial) this.isLoading = false;
            }
        },

        selectCandidate(idx) {
            if (!this.targetTracks.length || !this.candidates[idx]) return;
            if (idx !== this.selectedCandidateIndex) {
                this.selectedCandidateIndex = idx;
                this.applyError = '';
                this.manualOverrides = {};
                this.activeRemapTargetIdx = null;
            }
            this.showComparison();
        },

        showComparison() {
            if (!this.targetTracks.length || !this.currentCandidate()) return;
            this.activeTab = 'compare';
            this.comparisonRevision++;
        },

        currentCandidate() {
            return this.candidates[this.selectedCandidateIndex] || null;
        },

        getMappedCandidateTrack(targetIdx) {
            if (this.manualOverrides[targetIdx] !== undefined) {
                return this.manualOverrides[targetIdx];
            }
            const cand = this.currentCandidate();
            if (!cand || !cand.track_mapping || !cand.tracks) {
                return null;
            }
            const candURL = cand.track_mapping[targetIdx];
            if (!candURL) {
                return null;
            }
            // Сервер возвращает тот же URL в дорожке и таблице сопоставления.
            return cand.tracks.find(t => t.direct_url === candURL) || null;
        },

        toggleRemapSelector(targetIdx) {
            if (this.activeRemapTargetIdx === targetIdx) {
                this.activeRemapTargetIdx = null;
            } else {
                this.activeRemapTargetIdx = targetIdx;
            }
        },

        selectableTracks() {
            return this.currentCandidate()?.tracks?.filter(track => track.direct_url) || [];
        },

        remapTrack(targetIdx, candTrack) {
            if (!candTrack?.direct_url) return;
            this.manualOverrides[targetIdx] = candTrack;
            this.activeRemapTargetIdx = null;
        },

        clearTrackRemap(targetIdx) {
            // Исключённый трек остаётся без назначенного источника.
            this.manualOverrides[targetIdx] = null;
            this.activeRemapTargetIdx = null;
        },

        resetTrackRemap(targetIdx) {
            delete this.manualOverrides[targetIdx];
            this.activeRemapTargetIdx = null;
        },

        getMatchedCount() {
            let count = 0;
            for (let i = 0; i < this.targetTracks.length; i++) {
                if (this.getMappedCandidateTrack(i)) {
                    count++;
                }
            }
            return count;
        },

        async parseDirectUrl() {
            if (this.isParsingUrl || this.isApplying || !this.targetTracks.length) return;
            const url = this.directUrl.trim();
            if (!url) {
                this.directError = 'Вставьте ссылку на сет SoundCloud или альбом YouTube Music';
                return;
            }

            const serial = ++this.directSerial;
            this.isParsingUrl = true;
            this.directError = '';

            try {
                const cand = await this.fetchCandidate(url);
                if (serial !== this.directSerial) return;
                this.applyCustomCandidate(cand);
                this.directUrl = '';
            } catch (err) {
                if (serial !== this.directSerial) return;
                console.error('[ReleaseSourcePicker] parseDirectUrl error:', err);
                this.directError = err.message || 'Не удалось разобрать ссылку';
            } finally {
                if (serial === this.directSerial) this.isParsingUrl = false;
            }
        },

        async fetchCandidate(url) {
            const res = await window.api.raw('/api/downloads/release-candidates/parse-url', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    url: url,
                    artist: this.artist,
                    album: this.album,
                    target_tracks: this.targetTracks,
                    version_policy: this.versionPolicy,
                }),
            });

            if (!res.ok) {
                const errData = await res.json().catch(() => ({}));
                throw new Error(errData.error || `HTTP ${res.status}: Ошибка парсинга ссылки`);
            }
            return res.json();
        },

        async applyReleaseSource() {
            const cand = this.currentCandidate();
            if (this.isApplying || !cand || !this.getMatchedCount()) return;
            this.isApplying = true;
            this.applyError = '';
            try {
                const trackMapping = {};
                for (let i = 0; i < this.targetTracks.length; i++) {
                    const mapped = this.getMappedCandidateTrack(i);
                    if (mapped?.direct_url) {
                        trackMapping[i] = mapped.direct_url;
                    }
                }

                const payload = {
                    version_policy: this.versionPolicy,
                    target_tracks: this.targetTracks,
                    job_id: this.jobId || '',
                    target_path: this.targetPath || '',
                    missing_only: this.missingOnly,
                    source_url: cand.url || '',
                    track_mapping: trackMapping,
                };

                const res = await window.api.raw('/api/downloads/releases/switch-source', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload),
                });

                if (!res.ok) {
                    const errData = await res.json().catch(() => ({}));
                    throw new Error(errData.error || `HTTP ${res.status}: Сбой применения источника релиза`);
                }

                const result = await res.json();
                const app = Alpine.store('app');
                this.isApplying = false;
                this.close();
                app?.queue?.wakeUpPolling();
                app?.toast(`Источники привязаны: ${result.updated_count} из ${result.total_tracks}. Задача в очереди.`, 'success');
            } catch (err) {
                console.error('[ReleaseSourcePicker] applyReleaseSource error:', err);
                this.applyError = err.message || 'Не удалось применить источники релиза';
            } finally {
                this.isApplying = false;
            }
        },

        openSoundCloudSearch() {
            const picker = Alpine.store('soundCloudPicker');
            if (picker) {
                picker.openForRelease({
                    artist: this.artist,
                    album: this.album,
                });
            }
        },

        applyCustomCandidate(cand) {
            if (!cand) return;
            const existingIdx = this.candidates.findIndex(c => c.url === cand.url);
            if (existingIdx >= 0) {
                this.candidates[existingIdx] = cand;
                this.selectedCandidateIndex = existingIdx;
            } else {
                this.candidates.unshift(cand);
                this.selectedCandidateIndex = 0;
            }
            this.manualOverrides = {};
            this.activeRemapTargetIdx = null;
            this.applyError = '';
            this.showComparison();
        },
    });
});
