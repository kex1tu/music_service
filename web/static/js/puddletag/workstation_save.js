const puddletagWorkstationSave = {
    // ==================== СОХРАНЕНИЕ И ОТКАТ (PERSISTENCE) ====================

    saveChanges() {
        return this.saveAllChanges();
    },

    async saveAllChanges() {
        if (this.isSaving || this.isReadingCover) return;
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
                const dirtyTracksList = Array.from(this.dirtyIndices).map(idx => this.tracks[idx]);
                // Режим медиатеки: атомарно перезаписываем ID3v2.4 теги
                const res = await window.api.raw('/tags/batch', {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        album: {
                            album_artist: this.tagPanel.album_artist || '',
                            album: this.tagPanel.album || '',
                            year: Number(this.tagPanel.year) || null,
                            genre: this.tagPanel.genre || ''
                        },
                        tracks: dirtyTracksList,
                        source_dir: this.currentPath,
                        cover_base64: this.tagPanel.cover_base64 || '',
                        cover_url: this.tagPanel.cover_url || '',
                        reorganize: false
                    })
                });

                if (!res.ok) {
                    const err = await res.json().catch(() => ({}));
                    throw new Error(err.error || 'Ошибка записи ID3-тегов');
                }
                window.api.tags.requireCompleteBatch(await res.json());

                Alpine.store('app').toast(`Успешно сохранено ${dirtyTracksList.length} файлов! (ID3v2.4)`, 'success');
                this.dirtyIndices.clear();
                this.originalTracks = JSON.parse(JSON.stringify(this.tracks));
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
            const commonTag = (field, fallback) => {
                const value = tracks[0][field];
                return tracks.every(track => track[field] === value) ? value : fallback;
            };
            const album = {
                album_artist: commonTag('album_artist', release.album_artist || release.albumArtist) || '',
                album: commonTag('album', release.album) || '',
                year: Number(commonTag('year', release.year)) || null,
                genre: commonTag('genre', release.genre) || '',
            };
            const trackEdits = {};
            const coverUploads = {};
            const coverUploadKeys = new Map();
            let hasCoverEdits = false;
            const albumTracks = tracks.map(track => {
                const index = track._trackIndex;
                const { coverEdit, cover_preview_url, cover_base64, cover_url, ...tags } = track;
                const edit = { ...coverEdit };
                if (coverEdit) hasCoverEdits = true;
                if (edit.cover_base64) {
                    const image = edit.cover_base64;
                    if (!coverUploadKeys.has(image)) {
                        const key = String(coverUploadKeys.size);
                        coverUploadKeys.set(image, key);
                        coverUploads[key] = image;
                    }
                    edit.cover_upload = coverUploadKeys.get(image);
                    delete edit.cover_base64;
                }
                if (!track.year && this.isCellDirty(index, 'year')) edit.clear_year = true;
                if (!track.genre && this.isCellDirty(index, 'genre')) edit.clear_genre = true;
                if (Object.keys(edit).length) trackEdits[track.path] = edit;
                return tags;
            });
            const title = album.album || tracks[0].album || tracks[0].title;
            try {
                const result = await window.api.tags.batchSave({
                    album,
                    tracks: albumTracks,
                    cover_uploads: coverUploads,
                    source_dir: this.jobIds.length === 1 ? this.currentPath : `tmp_downloads/${jobId}/converted`,
                    target_album_path: release.targetAlbumPath || undefined,
                    track_edits: trackEdits,
                    cover_base64: hasCoverEdits ? '' : tracks[0].cover_base64 || '',
                    cover_url: hasCoverEdits ? '' : tracks[0].cover_url || release.coverUrl || '',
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
        const selected = [];
        for (const track of this.tracks) {
            const oldIndex = track._trackIndex;
            if (imported.has(oldIndex)) continue;
            const index = tracks.length;
            tracks.push({ ...track, _trackIndex: index });
            originals.push({ ...this.originalTracks[oldIndex], _trackIndex: index });
            if (this.dirtyIndices.has(oldIndex)) dirty.add(index);
            if (this.isTrackSelected(oldIndex)) selected.push(index);
        }
        this.tracks = tracks;
        this.originalTracks = originals;
        this.dirtyIndices = dirty;
        this.releases = this.releases.filter(release => tracks.some(track => track.job_id === release.jobId));
        this.activeReleaseTab = 'all';
        this.currentPage = 1;
        this.releaseTagView = 'common';
        this.inspectedTrackIndex = null;
        this.lastClickedIndex = null;
        this.selectedIndices = selected;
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
