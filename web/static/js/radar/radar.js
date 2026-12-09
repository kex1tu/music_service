/**
 * Alpine Store & Controller для Release Radar & Gap Detector.
 */
document.addEventListener('alpine:init', () => {
    Alpine.store('radar', {
        activeSubTab: 'feed', // 'feed' | 'artists'
        feedItems: [],
        feedTotal: 0,
        feedPage: 1,
        feedVersion: null,
        feedGeneration: 0,
        feedFilterKey: '',
        feedLimit: 24,
        feedType: 'all',
        feedSearch: '',
        unreadCount: 0,
        isLoading: false,
        isLoadingMore: false,

        artists: [],
        artistsTotal: 0,
        artistsSearch: '',

        // Прогресс сканирования
        progress: {
            is_running: false,
            current_index: 0,
            total_artists: 0,
            current_artist: '',
            new_releases_found: 0,
            last_error: ''
        },
        pollTimer: null,

        // Модальное окно дискографии артиста
        isDiscographyModalOpen: false,
        selectedArtist: null,
        artistTrackedInfo: null,
        discographyReleases: [],
        isDiscographyLoading: false,
        customAlias: '',
        customDeezerId: '',
        customMbId: '',
        customYandexId: '',

        init() {
            this.fetchUnreadCount();
            this.fetchFeed(1);
            this.fetchArtists();
            this.pollProgress();
        },

        async fetchUnreadCount() {
            try {
                const res = await window.api.raw('/api/radar/unread-count');
                if (res.ok) {
                    const data = await res.json();
                    this.unreadCount = data.unread || 0;
                }
            } catch (err) {
                console.error('[Radar] Error fetching unread count:', err);
            }
        },

        feedParams(page) {
            return new URLSearchParams({ page, limit: this.feedLimit, type: this.feedType, search: this.feedSearch.trim() });
        },

        async fetchFeed(page = 1) {
            const generation = ++this.feedGeneration;
            const params = this.feedParams(page);
            const filterKey = this.feedParams(1).toString();
            this.isLoading = true;
            this.isLoadingMore = false;
            try {
                const res = await window.api.raw(`/api/radar/feed?${params.toString()}`);
                if (!res.ok) throw new Error('Ошибка загрузки ленты');
                const data = await res.json();
                if (generation !== this.feedGeneration || filterKey !== this.feedParams(1).toString()) return;
                this.feedItems = data.items || [];
                this.feedPage = data.page || page;
                this.feedVersion = data.version;
                this.feedFilterKey = filterKey;
                this.feedTotal = data.total || 0;
                this.unreadCount = data.unread || 0;
            } catch (err) {
                if (generation === this.feedGeneration) {
                    console.error('[Radar] Error fetching feed:', err);
                    Alpine.store('app').showToast('Не удалось обновить ленту', 'error');
                }
            } finally {
                if (generation === this.feedGeneration) this.isLoading = false;
            }
        },

        async loadMoreFeed() {
            if (this.isLoadingMore || this.isLoading) return;
            if (this.feedFilterKey !== this.feedParams(1).toString()) {
                await this.fetchFeed(1);
                return;
            }
            if (this.feedItems.length >= this.feedTotal) return;
            const generation = ++this.feedGeneration;
            const nextPage = this.feedPage + 1;
            const params = this.feedParams(nextPage);
            const filterKey = this.feedParams(1).toString();
            this.isLoadingMore = true;
            try {
                const res = await window.api.raw(`/api/radar/feed?${params.toString()}`);
                if (!res.ok) throw new Error('Ошибка загрузки страницы');
                const data = await res.json();
                if (generation !== this.feedGeneration || filterKey !== this.feedParams(1).toString()) return;
                if (this.feedVersion !== data.version) {
                    await this.fetchFeed(1);
                    return;
                }
                const existing = new Set(this.feedItems.map(item => item.id));
                this.feedItems = [...this.feedItems, ...(data.items || []).filter(item => !existing.has(item.id))];
                this.feedPage = data.page || nextPage;
                this.feedTotal = data.total || 0;
                this.unreadCount = data.unread || 0;
            } catch (err) {
                if (generation === this.feedGeneration) {
                    console.error('[Radar] Error loading more feed items:', err);
                    Alpine.store('app').showToast('Не удалось загрузить страницу', 'error');
                }
            } finally {
                if (generation === this.feedGeneration) this.isLoadingMore = false;
            }
        },

        changeFeedLimit(newLimit) {
            this.feedLimit = newLimit;
            this.fetchFeed(1);
        },

        goToFeedPage(page) {
            if (page < 1 || (page > Math.ceil(this.feedTotal / this.feedLimit) && this.feedTotal > 0)) {
                return;
            }
            this.fetchFeed(page);
        },

        async fetchArtists() {
            this.isLoading = true;
            try {
                const params = new URLSearchParams();
                const search = this.artistsSearch.trim();
                if (search) params.set('search', search);
                const res = await window.api.raw(`/api/radar/artists?${params.toString()}`);
                if (res.ok) {
                    const data = await res.json();
                    if (this.artistsSearch.trim() !== search) return;
                    this.artists = data.items || [];
                    this.artistsTotal = data.total || 0;
                }
            } catch (err) {
                console.error('[Radar] Error fetching artists:', err);
            } finally {
                this.isLoading = false;
            }
        },

        async triggerScan(artistName = '', artistId = 0) {
            try {
                const body = artistName ? { artist: artistName, artist_id: artistId || undefined } : {};
                const res = await window.api.raw('/api/radar/scan', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(body)
                });
                if (res.ok) {
                    if (artistName) {
                        const data = await res.json();
                        Alpine.store('app').showToast(`Дискография ${artistName} обновлена: найдено ${data.new_releases || 0} новинок`, 'success');
                        this.fetchFeed(1);
                        this.fetchArtists();
                    } else {
                        Alpine.store('app').showToast('Запущено фоновое сканирование всех артистов', 'info');
                        this.progress.is_running = true;
                        this.progress.current_artist = 'запуск...';
                        this.pollProgress();
                    }
                } else {
                    const data = await res.json().catch(() => ({}));
                    Alpine.store('app').showToast(data.error || 'Ошибка сканирования', 'error');
                }
            } catch (err) {
                console.error('[Radar] Error triggering scan:', err);
                Alpine.store('app').showToast('Ошибка запуска сканирования', 'error');
            }
        },

        async pollProgress() {
            if (this.pollTimer) clearInterval(this.pollTimer);
            let wasRunning = this.progress.is_running;
            const check = async () => {
                try {
                    const res = await window.api.raw('/api/radar/progress');
                    if (res.ok) {
                        const data = await res.json();
                        const previouslyRunning = wasRunning || this.progress.is_running;
                        this.progress = data;
                        wasRunning = data.is_running;
                        if (!data.is_running) {
                            clearInterval(this.pollTimer);
                            this.pollTimer = null;
                            if (previouslyRunning) {
                                Alpine.store('app').showToast(`Сканирование завершено: найдено ${data.new_releases_found || 0} новинок`, 'success');
                            }
                            this.fetchUnreadCount();
                            this.fetchFeed(1);
                            this.fetchArtists();
                        }
                    }
                } catch (e) {
                    // ignore network errors
                }
            };
            await check();
            if (this.progress.is_running) {
                this.pollTimer = setInterval(check, 1200);
            }
        },

        async cancelScan() {
            try {
                const response = await window.api.raw('/api/radar/cancel', { method: 'POST' });
                if (!response.ok) throw new Error('Ошибка отмены сканирования');
                Alpine.store('app').showToast('Запрошена отмена сканирования', 'warning');
                if (!this.pollTimer) await this.pollProgress();
            } catch (err) {
                console.error('[Radar] Error cancelling scan:', err);
            }
        },

        async setReleaseStatus(release, status) {
            try {
                const res = await window.api.raw(`/api/radar/releases/${release.id}/status`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ status })
                });
                if (res.ok) {
                    release.status = status;
                    if (status === 'ignored') {
                        Alpine.store('app').showToast(`Релиз скрыт: ${release.title}`, 'info');
                    }
                    if (status === 'ignored' || status === 'downloaded') {
                        this.fetchFeed(1);
                    }
                    this.fetchUnreadCount();
                }
            } catch (err) {
                console.error('[Radar] Error setting release status:', err);
            }
        },

        async downloadRelease(release, retry = false) {
            if (!release.source_url) {
                Alpine.store('app').showToast('URL источника отсутствует', 'warning');
                return;
            }
            try {
                const send = (previousJobID) => window.api.raw('/downloads', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ url: release.source_url, source: 'auto', radar_release_id: release.id, radar_retry_job_id: previousJobID })
                });
                let res;
                if (!retry) res = await send();
                if (retry || res.status === 409) {
                    const detail = await window.api.raw(`/api/radar/releases/${release.id}`);
                    if (detail.ok) {
                        const current = await detail.json();
                        if (current.source_url === release.source_url && current.download_receipt_job_id &&
                            window.confirm('Подтвердить повторную загрузку «' + release.title + '»?')) {
                            res = await send(current.download_receipt_job_id);
                        } else if (retry) {
                            return;
                        }
                    } else if (retry) {
                        Alpine.store('app').showToast('Не удалось получить квитанцию', 'error');
                        return;
                    }
                }
                if (res.ok) {
                    release.status = 'downloaded';
                    this.fetchFeed(1);
                    this.fetchUnreadCount();
                    this.fetchArtists();
                    Alpine.store('app').showToast(`Загрузка "${release.title}" добавлена в очередь`, 'success');
                    if (Alpine.store('queueManager')) {
                        Alpine.store('queueManager').fetchQueue();
                    }
                } else {
                    const data = await res.json();
                    Alpine.store('app').showToast(data.error || 'Ошибка добавления в очередь', 'error');
                }
            } catch (err) {
                console.error('[Radar] Error creating download job:', err);
            }
        },

        async openDiscography(artist) {
            const chosen = typeof artist === 'object' ? artist : null;
            const targetArtist = chosen ? chosen.name : artist?.split(',')[0].trim();
            this.artistTrackedInfo = null;
            this.selectedArtist = targetArtist;
            this.isDiscographyModalOpen = true;
            this.isDiscographyLoading = true;
            this.discographyReleases = [];

            try {
                const artistQuery = artist?.artist_id ? `?artist_id=${encodeURIComponent(artist.artist_id)}` : '';
                const res = await window.api.raw(`/api/radar/artists/${encodeURIComponent(targetArtist)}/discography${artistQuery}`);
                if (res.ok) {
                    const data = await res.json();
                    this.discographyReleases = data.releases || [];
                    this.artistTrackedInfo = data.tracked || chosen || null;
                    if (this.artistTrackedInfo) {
                        this.customAlias = this.artistTrackedInfo.custom_search_alias || '';
                        this.customDeezerId = this.artistTrackedInfo.custom_deezer_id || '';
                        this.customMbId = this.artistTrackedInfo.musicbrainz_id || '';
                        this.customYandexId = this.artistTrackedInfo.yandex_id || '';
                    }
                }
            } catch (err) {
                console.error('[Radar] Error fetching discography:', err);
            } finally {
                this.isDiscographyLoading = false;
            }
        },

        async saveCustomLinks() {
            if (!this.artistTrackedInfo?.id) return;
            try {
                const res = await window.api.raw(`/api/radar/artists/${encodeURIComponent(this.selectedArtist)}/custom-links`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        artist_id: this.artistTrackedInfo.artist_id || undefined,
                        alias: this.customAlias.trim(),
                        deezer_id: this.customDeezerId.trim(),
                        musicbrainz_id: this.customMbId.trim(),
                        yandex_id: this.customYandexId.trim()
                    })
                });
                if (res.ok) {
                    Alpine.store('app').showToast('Идентификаторы артиста сохранены', 'success');
                    this.triggerScan(this.selectedArtist, this.artistTrackedInfo.artist_id);
                }
            } catch (err) {
                console.error('[Radar] Error saving custom links:', err);
            }
        }
    });
});
