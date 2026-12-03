const puddletagWorkstationSave = {
    // ==================== СОХРАНЕНИЕ И ОТКАТ (PERSISTENCE) ====================

    saveChanges() {
        return this.saveAllChanges();
    },

    async saveAllChanges() {
        if (this.isSaving) return;
        this.saveEdit();
        if (!this.isDownloaderMode && this.dirtyIndices.size === 0) {
            Alpine.store('app').toast('Нет несохраненных изменений', 'info');
            return;
        }
        if (!this.tracks || this.tracks.length === 0) {
            Alpine.store('app').toast('Нет треков для сохранения', 'warning');
            return;
        }

        this.saveError = '';
        this.isSaving = true;
        this.saveStatus = 'saving';
        try {
            if (this.isDownloaderMode) {
                await this.importReleaseTracks();
            } else {
                const saved = await this.saveLibraryChanges();
                Alpine.store('app').toast(`Сохранено треков: ${saved}`, 'success');
                window.dispatchEvent(new CustomEvent('refresh-file-manager', { detail: '' }));
                this.saveStatus = 'saved';
                setTimeout(() => { if (this.saveStatus === 'saved') this.saveStatus = 'idle'; }, 4000);
            }
        } catch (err) {
            this.saveStatus = 'error';
            this.saveError = err.message;
            Alpine.store('app').toast(`Ошибка: ${err.message}`, 'error');
        } finally {
            this.isSaving = false;
        }
    },

    async saveLibraryChanges() {
        const indices = Array.from(this.dirtyIndices);
        if (indices.some(index => this.isCellDirty(index, 'cover_preview_url'))) {
            const result = await window.api.tags.batchSave({
                album: {
                    album_artist: this.tagPanel.album_artist || '',
                    album: this.tagPanel.album || '',
                    year: Number(this.tagPanel.year) || null,
                    genre: this.tagPanel.genre || ''
                },
                tracks: indices.map(index => this.tracks[index]),
                source_dir: this.currentPath,
                cover_base64: this.tagPanel.cover_base64 || '',
                cover_url: this.tagPanel.cover_url || '',
                reorganize: false
            });
            window.api.tags.requireCompleteBatch(result);
            this.dirtyIndices.clear();
            this.originalTracks = JSON.parse(JSON.stringify(this.tracks));
            return indices.length;
        }

        // /tags пишет ID3 на месте. Пакетный маршрут раскладывает файлы через органайзер.
        let saved = 0;
        const failures = [];
        for (const index of indices) {
            const track = { ...this.tracks[index] };
            try {
                const { tracks: [stored] } = await window.api.tags.get(track.path);
                if (!stored) throw new Error('Теги не найдены');
                for (const field of Object.keys(stored)) {
                    if (field !== 'path' && this.isCellDirty(index, field)) stored[field] = track[field];
                }
                await window.api.tags.save(stored);
                this.originalTracks[index] = track;
                this.dirtyIndices.delete(index);
                saved++;
            } catch (error) {
                failures.push(`${track.name || track.path}: ${error.message}`);
            }
        }
        if (failures.length) {
            throw new Error(`Сохранено: ${saved} из ${indices.length}. Повторите запись для треков с ошибкой. ${failures.join('; ')}`);
        }
        return saved;
    },

    async importReleaseTracks() {
        this.importErrors = [];
        const app = Alpine.store('app');
        const byJob = new Map();
        for (const track of this.tracks) {
            if (!byJob.has(track.job_id)) byJob.set(track.job_id, []);
            byJob.get(track.job_id).push(track);
        }
        const imported = new Set();
        const completedJobs = [];
        const destinations = new Set();
        const messages = [];

        for (const [jobId, tracks] of byJob) {
            const release = this.releases.find(item => item.jobId === jobId) || this.releaseAlbum;
            const album = {
                album_artist: release.album_artist || release.albumArtist || '',
                album: release.album || '',
                year: Number(release.year) || null,
                genre: release.genre || '',
            };
            const title = album.album || tracks[0].album || tracks[0].title;
            try {
                const result = await window.api.tags.batchSave({
                    album,
                    tracks,
                    source_dir: this.jobIds.length === 1 ? this.currentPath : `tmp_downloads/${jobId}/converted`,
                    target_album_path: release.targetAlbumPath || undefined,
                    cover_base64: tracks[0].cover_base64 || '',
                    cover_url: tracks[0].cover_url || release.coverUrl || '',
                    reorganize: true,
                });
                const confirmed = (result.track_results || []).filter(item => item.status === 'moved');
                for (const item of confirmed) {
                    const path = item.destination_path || '';
                    if (path.includes('/')) destinations.add(path.slice(0, path.lastIndexOf('/')));
                }
                if (!confirmed.length && result.success && result.destination_dir) destinations.add(result.destination_dir);
                if (result.success === true) {
                    completedJobs.push(jobId);
                    tracks.forEach(track => imported.add(track._trackIndex));
                    continue;
                }

                const results = new Map((result.track_results || []).map(item => [item.source_path, item]));
                for (const track of tracks) {
                    const outcome = results.get(track.path);
                    const name = track.title || track.name;
                    if (outcome?.status === 'moved') {
                        imported.add(track._trackIndex);
                    } else {
                        messages.push(`${name} — требуется повторить импорт`);
                    }
                }
            } catch (error) {
                messages.push(`${title} — ${error.message}`);
            }
        }

        if (completedJobs.length) {
            const results = await Promise.allSettled(completedJobs.map(id => window.api.downloader.finishImport(id)));
            if (results.some(result => result.status === 'rejected' || result.value?.status === 'pending')) {
                app.toast('Файлы перенесены. Некоторые задачи пока остались в очереди.', 'info');
            }
            await app.queue?.fetchQueue();
        }
        if (imported.size) {
            const path = destinations.size === 1 ? [...destinations][0] : '';
            window.dispatchEvent(new CustomEvent('refresh-file-manager', { detail: path }));
        }

        if (messages.length) {
            if (imported.size) {
                const titles = this.tracks.filter(track => imported.has(track._trackIndex))
                    .map(track => `${track.title || track.name} — в медиатеке`);
                messages.unshift(`Перенесено в медиатеку за эту попытку: ${imported.size}`, ...titles);
                this.retainUnimportedTracks(imported);
            }
            this.importErrors = messages;
            this.saveStatus = 'error';
            this.$nextTick(() => this.$refs.releaseImportError?.focus());
            return;
        }

        this.dirtyIndices.clear();
        this.saveStatus = 'saved';
        app.closeTagEditor();
        const folderLabel = destinations.size === 1 ? 'Папка' : 'Папки';
        app.toast(destinations.size ? `Импорт завершён. ${folderLabel}: ${[...destinations].join(', ')}` : 'Релиз добавлен в медиатеку', 'success');
    },

    retainUnimportedTracks(imported) {
        const tracks = [];
        const originals = [];
        const dirty = new Set();
        for (const track of this.tracks) {
            const oldIndex = track._trackIndex;
            if (imported.has(oldIndex)) continue;
            const index = tracks.length;
            tracks.push({ ...track, _trackIndex: index });
            originals.push({ ...this.originalTracks[oldIndex], _trackIndex: index });
            if (this.dirtyIndices.has(oldIndex)) dirty.add(index);
        }
        this.tracks = tracks;
        this.originalTracks = originals;
        this.dirtyIndices = dirty;
        this.releases = this.releases.filter(release => tracks.some(track => track.job_id === release.jobId));
        this.activeReleaseTab = 'all';
        this.currentPage = 1;
        this.releaseTagView = 'common';
        this.commonTagSelection = [];
        this.lastClickedIndex = null;
        this.selectedIndices = tracks.map(track => track._trackIndex);
        this._selectedSet = new Set(this.selectedIndices);
        this.syncTagPanel();
    },

    revertAllChanges() {
        if (this.dirtyIndices.size === 0) return;
        this.tracks = JSON.parse(JSON.stringify(this.originalTracks));
        this.dirtyIndices.clear();
        this.syncTagPanel();
        Alpine.store('app').toast('Все изменения отменены', 'info');
    },

    promptCloseTagEditor() {
        if (Alpine.store('app').activeModal !== 'tag_editor' || this.isSaving) return;
        if (this.hasDirtyChanges) {
            if (!confirm(`Есть несохранённые изменения (${this.dirtyIndices.size} файлов). Закрыть без сохранения?`)) {
                return;
            }
        }
        Alpine.store('app').closeTagEditor();
    },
};
