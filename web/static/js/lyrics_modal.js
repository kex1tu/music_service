/** Поиск, редактирование и сохранение внешних файлов LRC и TXT. */
function lyricsModalComponent() {
    return {
        track: null,
        opener: null,
        session: 0,
        content: '',
        kind: 'lrc',
        manualKind: false,
        savedKind: 'none',
        source: '',
        isLoading: false,
        isSaving: false,

        get trackLabel() {
            if (!this.track) return '';
            return [this.track.artist, this.track.title || this.track.name].filter(Boolean).join(' — ');
        },

        get sourceLabel() {
            return this.source ? `Источник: ${this.source}` : 'Текст пока не добавлен.';
        },

        init() {
            this.$watch('$store.app.activeModal', (modal, previous) => {
                if (previous !== 'lyrics' || modal === 'lyrics') return;
                this.session++;
                this.$nextTick(() => this.opener?.focus());
            });

            window.addEventListener('lyrics-modal-opened', ({ detail }) => {
                this.session++;
                this.opener = document.activeElement;
                this.track = detail;
                this.content = '';
                this.kind = 'lrc';
                this.manualKind = false;
                this.savedKind = 'none';
                this.source = '';
                this.isSaving = false;
                this.$refs.lyricsFile.value = '';
                this.$nextTick(() => this.$refs.dialog.focus());
                this.loadExistingOrSearch();
            });
        },

        trapFocus(event) {
            const dialog = this.$refs.dialog;
            const controls = Array.from(dialog.querySelectorAll('button:not(:disabled), textarea'))
                .filter(control => control.getClientRects().length);
            const first = controls[0];
            const last = controls.at(-1);
            if (event.shiftKey && (document.activeElement === first || document.activeElement === dialog)) {
                event.preventDefault();
                last?.focus();
            } else if (!event.shiftKey && document.activeElement === last) {
                event.preventDefault();
                first?.focus();
            }
        },

        async loadExistingOrSearch() {
            if (!this.track) return;
            const session = this.session;
            this.isLoading = true;

            try {
                const res = await window.api.raw(`/lyrics?path=${encodeURIComponent(this.track.path)}`);
                if (res.ok) {
                    const data = await res.json();
                    if (session !== this.session) return;
                    const text = data.lyrics || data.content;
                    if (data.kind && data.kind !== 'none' && text) {
                        this.savedKind = data.kind;
                        if (!this.content) {
                            this.content = text;
                            if (!this.manualKind) this.kind = data.kind;
                            this.source = `Файл .${data.kind}`;
                        }
                        return;
                    }
                }

                if (session === this.session && !this.content) await this.searchOnline();
            } catch (err) {
                if (session === this.session) {
                    console.error('Ошибка загрузки текста:', err);
                    this.source = 'Ошибка загрузки файла';
                }
            } finally {
                if (session === this.session) this.isLoading = false;
            }
        },

        async searchOnline() {
            if (!this.track) return;
            const session = this.session;
            const content = this.content;
            const kind = this.kind;
            this.isLoading = true;

            try {
                const params = new URLSearchParams({
                    artist: this.track.artist || '',
                    title: this.track.title || this.track.name || '',
                });
                if (this.track.album) params.append('album', this.track.album);
                if (this.track.duration) params.append('duration', Math.floor(this.track.duration));

                const res = await window.api.raw(`/lyrics/search?${params.toString()}`);
                if (!res.ok) throw new Error('Сбой при поиске текста');

                const data = await res.json();
                if (session !== this.session || this.isSaving || content !== this.content || kind !== this.kind) return;
                const text = data.lyrics || data.content;
                if (data.source && data.source !== 'none' && text) {
                    this.content = text;
                    if (!this.manualKind) this.kind = data.synced ? 'lrc' : 'txt';
                    this.source = this.formatSourceLabel(data.source);
                    Alpine.store('app').toast(`Текст найден: ${this.source}`, 'info');
                } else {
                    if (!this.content) this.source = '';
                    Alpine.store('app').toast('Текст не найден во внешних каталогах', 'info');
                }
            } catch (err) {
                if (session === this.session) Alpine.store('app').toast(`Ошибка поиска: ${err.message}`, 'error');
            } finally {
                if (session === this.session) this.isLoading = false;
            }
        },

        formatSourceLabel(source) {
            if (source.startsWith('lrclib')) return 'LRCLIB';
            if (source === 'genius') return 'Genius';
            return source;
        },

        setKind(kind) {
            this.kind = kind;
            this.manualKind = true;
        },

        autoDetectKind() {
            if (this.manualKind) return;
            this.kind = /\[\d{1,3}:\d{2}(?:\.\d{1,3})?\]/.test(this.content) ? 'lrc' : 'txt';
        },

        handleContentInput() {
            if (!this.source) this.source = 'Вручную';
            if (this.content) this.autoDetectKind();
        },

        async pasteFromClipboard() {
            const session = this.session;
            try {
                const text = await window.AppClipboard?.readText();
                if (session !== this.session) return;
                if (text) {
                    this.content = text;
                    this.source = 'Буфер обмена';
                    this.autoDetectKind();
                    return;
                }
            } catch (err) {
                if (session !== this.session) return;
                console.warn('Не удалось прочитать буфер обмена:', err);
            }
            this.$refs.lyricsContent.focus();
            Alpine.store('app').toast('Вставьте текст с помощью Ctrl+V или действия «Вставить» на телефоне', 'info');
        },

        clearContent() {
            this.content = '';
            this.source = '';
            this.$refs.lyricsContent.focus();
        },

        async handleFileUpload(event) {
            const file = event.target.files[0];
            if (!file) return;
            event.target.value = '';
            const session = this.session;
            try {
                const content = await file.text();
                if (session !== this.session || this.isSaving) return;
                this.content = content;
                if (!this.manualKind) this.kind = file.name.toLowerCase().endsWith('.lrc') ? 'lrc' : 'txt';
                this.source = file.name;
            } catch (err) {
                if (session === this.session) Alpine.store('app').toast('Не удалось прочитать файл текста', 'error');
            }
        },

        notifyLyricsChange(track, kind) {
            const app = Alpine.store('app');
            track.lyrics_status = kind;
            const target = app.tagEditorData?.tracks.find(item => item.path === track.path);
            if (target) target.lyrics_status = kind;

            window.dispatchEvent(new CustomEvent('lyrics-updated', { detail: { path: track.path, kind } }));
            window.dispatchEvent(new CustomEvent('refresh-audit', { detail: { force: true } }));
            window.dispatchEvent(new CustomEvent('refresh-file-manager'));
        },

        async saveLyrics() {
            if (!this.track || this.isSaving || !this.content.trim()) return;
            const { track, kind, content, session } = this;
            this.isSaving = true;

            try {
                const res = await window.api.raw('/lyrics', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ track_path: track.path, content, kind }),
                });
                if (!res.ok) {
                    const err = await res.json().catch(() => null);
                    throw new Error(err?.error || err?.message || 'Ошибка сохранения текста');
                }

                this.notifyLyricsChange(track, kind);
                Alpine.store('app').toast('Текст песни сохранён', 'success');
                if (session === this.session) this.close();
            } catch (err) {
                Alpine.store('app').toast(err.message, 'error');
            } finally {
                if (session === this.session) this.isSaving = false;
            }
        },

        async deleteLyrics() {
            if (!this.track || this.isSaving || this.savedKind === 'none') return;
            if (!confirm('Удалить файл текста песни?')) return;
            const { track, session } = this;
            this.isSaving = true;

            try {
                const res = await window.api.raw(`/lyrics?path=${encodeURIComponent(track.path)}`, { method: 'DELETE' });
                if (!res.ok) throw new Error('Не удалось удалить файл текста');

                this.notifyLyricsChange(track, 'none');
                Alpine.store('app').toast('Текст песни удалён', 'info');
                if (session === this.session) this.close();
            } catch (err) {
                Alpine.store('app').toast(err.message, 'error');
            } finally {
                if (session === this.session) this.isSaving = false;
            }
        },

        close() {
            Alpine.store('app').closeLyricsModal();
        },
    };
}
