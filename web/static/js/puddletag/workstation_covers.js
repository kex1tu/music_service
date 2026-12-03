const puddletagWorkstationCovers = {
    // ==================== БЛОК ОБЛОЖКИ (ARTWORK BOX) ====================

    handleCoverDrop(event) {
        event.preventDefault();
        const files = event.dataTransfer?.files;
        if (files && files.length > 0) {
            this.processCoverFile(files[0]);
        }
    },

    handleCoverFileInput(event) {
        const files = event.target?.files;
        if (files && files.length > 0) {
            this.processCoverFile(files[0]);
        }
    },

    processCoverFile(file) {
        if (!file.type.startsWith('image/')) {
            Alpine.store('app').toast('Файл должен быть изображением (JPG, PNG)', 'warning');
            return;
        }

        const targets = this.coverTargetTracks();
        const edit = ++this.coverEditRevision;
        this.isReadingCover = true;
        const reader = new FileReader();
        reader.onload = () => {
            if (edit !== this.coverEditRevision) return;
            this.applyCoverEdit(targets, { cover_base64: reader.result }, reader.result);
            Alpine.store('app').toast('Обложка применена к выбранным трекам', 'success');
        };
        reader.onerror = () => Alpine.store('app').toast('Не удалось прочитать обложку', 'error');
        reader.onloadend = () => {
            if (edit === this.coverEditRevision) this.isReadingCover = false;
        };
        reader.readAsDataURL(file);
    },

    coverTargetTracks() {
        const indices = this.tagPanelTrackIndices;
        if (!this.isReleaseEditor && !indices.length) return this.tracks.slice();
        return indices.map(index => this.tracks[index]).filter(Boolean);
    },

    applyCoverEdit(tracks, edit, preview) {
        for (const track of tracks) {
            if (this.tracks[track._trackIndex] !== track) continue;
            track.cover_preview_url = preview;
            track.cover_url = edit.cover_url || null;
            track.cover_base64 = edit.cover_base64 || null;
            track.has_cover = Boolean(preview);
            if (this.isDownloaderMode) track.coverEdit = edit;
            this.dirtyIndices.add(track._trackIndex);
        }
        this.syncTagPanel();
    },

    removeCover() {
        this.coverEditRevision++;
        this.isReadingCover = false;
        this.applyCoverEdit(this.coverTargetTracks(), { remove_cover: true }, null);
        this.tagPanel.cover_base64 = null;
        Alpine.store('app').toast('Обложка удалена у выбранных треков', 'info');
    },

    openCoverGallery() {
        this.showCoverGalleryModal = true;
        this.coverSourceFilter = 'all';

        const artist = (this.tagPanel.artist || this.tagPanel.album_artist || this.tracks[0]?.artist || '').trim();
        const album = (this.tagPanel.album || this.tracks[0]?.album || '').trim();
        const title = (this.tagPanel.title || this.tracks[0]?.title || '').trim();

        if (artist && album) {
            this.coverSearchQuery = `${artist} ${album}`;
        } else if (artist && title) {
            this.coverSearchQuery = `${artist} ${title}`;
        } else if (album) {
            this.coverSearchQuery = album;
        } else if (artist) {
            this.coverSearchQuery = artist;
        } else {
            this.coverSearchQuery = '';
        }

        if (this.coverSearchQuery) {
            this.searchCovers();
        }
    },

    closeCoverGallery() {
        this.showCoverGalleryModal = false;
    },

    async searchCovers() {
        const q = (this.coverSearchQuery || '').trim();
        if (!q) return;

        this.isSearchingCovers = true;
        this.coverGalleryResults = [];

        try {
            const results = window.apiClient?.tags?.searchCovers
                ? await window.apiClient.tags.searchCovers(q)
                : await window.api.raw(`/tags/covers/search?query=${encodeURIComponent(q)}&limit=24`).then(r => r.json());

            this.coverGalleryResults = Array.isArray(results) ? results : [];
            if (this.coverGalleryResults.length === 0) {
                Alpine.store('app').toast('Обложки не найдены', 'info');
            }
        } catch (err) {
            console.error('[Puddletag] Ошибка поиска обложек:', err);
            Alpine.store('app').toast(`Ошибка поиска обложек: ${err.message || err}`, 'error');
        } finally {
            this.isSearchingCovers = false;
        }
    },

    filteredCoverResults() {
        if (!this.coverGalleryResults || !Array.isArray(this.coverGalleryResults)) {
            return [];
        }
        if (this.coverSourceFilter === 'all') {
            return this.coverGalleryResults;
        }
        return this.coverGalleryResults.filter((item) => item.source === this.coverSourceFilter);
    },

    selectCover(item) {
        if (!item || !item.cover_url) return;

        const targets = this.coverTargetTracks();
        const edit = ++this.coverEditRevision;
        this.isReadingCover = false;
        this.applyCoverEdit(targets, { cover_url: item.cover_url }, item.cover_url);
        if (!this.isDownloaderMode) this.fetchCoverBase64(item.cover_url, targets, edit);

        this.closeCoverGallery();
        const srcLabel = (item.source || 'ONLINE').toUpperCase();
        const resLabel = (item.width && item.height) ? ` (${item.width}×${item.height})` : '';
        Alpine.store('app').toast(`Выбрана обложка ${srcLabel}${resLabel}`, 'success');
    },

    async fetchCoverBase64(url, tracks, edit) {
        if (!url) return;
        try {
            const res = await window.api.raw(url);
            if (res.ok) {
                const blob = await res.blob();
                const reader = new FileReader();
                reader.onload = (e) => {
                    const b64 = e.target.result;
                    if (edit !== this.coverEditRevision) return;
                    this.applyCoverEdit(tracks, { cover_url: url, cover_base64: b64 }, url);
                };
                reader.readAsDataURL(blob);
            }
        } catch (e) {
            console.debug('[Puddletag] Фоновая конвертация обложки в DataURL (будет скачано сервером):', e);
        }
    },
};
