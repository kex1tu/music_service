/**
 * Модуль фонового пакетного сбора текстов песен (Audit Lyrics Batch).
 */
window.AuditLyrics = {
    isStartingLyrics: false,

    async startBatchLyricsFetch() {
        if (this.isStartingLyrics || this.lyricsProgress.is_running) return;
        this.isStartingLyrics = true;
        try {
            const res = await window.api.raw('/files/audit/missing-lyrics/fetch-all', { method: 'POST' });
            if (!res.ok) throw new Error(`HTTP ${res.status}`);
            this.lyricsProgress = await res.json();
            if (this.lyricsProgress.is_running) {
                Alpine.store('app').toast('Запущен пакетный поиск текстов песен', 'info');
                this.startLyricsPolling();
            }
        } catch (e) {
            Alpine.store('app').toast('Ошибка запуска автопоиска текстов', 'error');
        } finally {
            this.isStartingLyrics = false;
        }
    },

    async checkLyricsProgress() {
        try {
            const res = await window.api.raw('/files/audit/missing-lyrics/progress');
            if (res.ok) {
                const data = await res.json();
                this.lyricsProgress = data;
                if (data.is_running && !this.lyricsPollInterval) {
                    this.startLyricsPolling();
                }
            }
        } catch (e) {
            console.error('Ошибка проверки прогресса текстов:', e);
        }
    },

    startLyricsPolling() {
        if (this.lyricsPollInterval) clearInterval(this.lyricsPollInterval);
        this.lyricsPollInterval = setInterval(async () => {
            try {
                const res = await window.api.raw('/files/audit/missing-lyrics/progress');
                if (res.ok) {
                    const data = await res.json();
                    this.lyricsProgress = data;
                    if (!data.is_running) {
                        clearInterval(this.lyricsPollInterval);
                        this.lyricsPollInterval = null;
                        Alpine.store('app').toast(
                            `Поиск текстов завершен: найдено ${data.found}, не найдено ${data.failed}`,
                            'success'
                        );
                        if (this.loadSummary) await this.loadSummary();
                        if (this.loadMissingLyrics) await this.loadMissingLyrics();
                    }
                }
            } catch (e) {
                console.error('Ошибка опроса прогресса текстов:', e);
            }
        }, 1000);
    },

    openLyricsForTrack(track) {
        Alpine.store('app').openLyricsModal(track);
    }
};
