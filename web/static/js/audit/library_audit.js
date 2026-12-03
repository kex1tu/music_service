/**
 * Главный контроллер аудита медиатеки (Library Audit UI).
 * Отвечает за дашборд метрик целостности и загрузку списков дефектов:
 * - треки без текстов песен
 * - релизы без обложек
 * - дубликаты аудиофайлов
 * - неполные альбомы
 * - некорректные пути
 * - неанглийские жанры
 *
 * Подключает специализированные модули:
 * - AuditLyrics (пакетный сбор текстов)
 * - AuditCatalogMatcher (сверка альбомов с Deezer и докачка)
 * - AuditFixes (реорганизация, пути, жанры, дубликаты)
 */

function libraryAuditComponent() {
    return {
        activeSubTab: 'summary',
        previousReport: '',
        auditReports: [
            { id: 'duplicates', title: 'Дубликаты песен', hint: 'Группы копий для проверки',
                count: audit => audit.duplicatesData.groups.length,
                description: 'Файлы с совпадающими тегами в одном релизе. Автоочистка удаляет только побайтные копии с совместимыми сопутствующими файлами.' },
            { id: 'incomplete', title: 'Неполные релизы', hint: 'Релизы для сверки треклиста',
                count: audit => audit.incompleteAlbums.filter(album => album.completeness !== 'complete').length,
                description: 'Сверьте релиз с каталогом и добавьте в очередь отсутствующие позиции.' },
            { id: 'covers', title: 'Нет обложек', hint: 'Релизы без обложки',
                count: audit => audit.missingCovers.length > 100 ? '100+' : audit.missingCovers.length,
                description: 'Найдите обложку в каталоге и сохраните её в папке релиза и тегах.' },
            { id: 'lyrics', title: 'Нет текстов', hint: 'Треки без текста песни',
                count: audit => audit.summary?.missing_lyrics_count ?? audit.missingLyrics.length,
                description: 'Найдите текст и сохраните его рядом с аудиофайлом.' },
            { id: 'paths', title: 'Некорректные пути', hint: 'Файлы вне шаблона и конфликты исполнителей',
                count: audit => audit.invalidPaths.length + audit.artistConflicts.length,
                description: 'Проверьте текущий путь и предложенное имя перед перемещением файла.' },
            { id: 'genres', title: 'Жанры', hint: 'Теги жанров для нормализации',
                count: audit => audit.nonEnGenres.length,
                description: 'Сравните текущий жанр с предложенным названием или откройте редактор тегов.' },
            { id: 'tags', title: 'Проблемы тегов', hint: 'Треки с дефектами метаданных',
                count: audit => audit.summary?.tag_issues_count,
                description: 'Просмотрите найденные дефекты, предлагаемые правки и отличия от каталога.' },
            { id: 'censorship', title: 'Проверка цензуры', hint: 'Запуски, фрагменты и ручные решения',
                description: 'Проверка ищет признаки заглушек, запикиваний и замен слов. Оцените подозрительные места на слух.' },
        ],
        isLoading: false,
        forceRefreshPending: false,
        reportErrors: {},
        reportRequests: {},
        isReorganizing: false,
        isRetaggingGenres: false,
        isFixingPaths: false,
        isFixingDuplicates: false,
        isNormalizingNavidrome: false,
        summary: null,
        missingLyrics: [],
        missingCovers: [],
        duplicatesData: { groups: [], total_duplicate_files: 0 },
        incompleteAlbums: [],
        invalidPaths: [],
        artistConflicts: [],
        nonEnGenres: [],
        expandedAlbums: {},
        catalogMatchLoading: {},
        downloadingTracks: {},
        lyricsProgress: {
            is_running: false,
            total: 0,
            current: 0,
            found: 0,
            failed: 0,
            current_track: '',
        },
        lyricsPollInterval: null,

        // Подмешиваем функционал специализированных модулей
        ...(window.AuditLyrics || {}),
        ...(window.AuditCovers || {}),
        ...(window.AuditCatalogMatcher || {}),
        ...(window.AuditFixes || {}),
        ...(window.AuditTagAudit || {}),

        init() {
            if (this.$store.app.activeTab === 'audit') this.loadAll();
            if (this.checkLyricsProgress) {
                this.checkLyricsProgress();
            }
            if (this.checkCoversProgress) {
                this.checkCoversProgress();
            }

            window.addEventListener('confirm-reorganize-library', () => {
                if (this.reorganizeLibrary) this.reorganizeLibrary();
            });

            window.addEventListener('match-album-audit', (e) => {
                const path = e?.detail?.path;
                if (path) {
                    this.showAuditSection('incomplete');
                    this.$nextTick(async () => {
                        const alb = this.incompleteAlbums.find((a) => a.path === path) || {
                            path,
                            album: path.split('/').pop() || path,
                        };
                        this.expandedAlbums[path] = true;
                        if (this.matchCatalog) await this.matchCatalog(alb);
                    });
                }
            });

            window.addEventListener('refresh-audit', (e) => {
                const force = e?.detail?.force || false;
                this.loadAll(force);
                if (this.checkLyricsProgress) this.checkLyricsProgress();
                if (this.checkCoversProgress) this.checkCoversProgress();
            });

            if (this.$watch) {
                this.$watch('$store.app.activeTab', (tab) => {
                    if (tab === 'audit') {
                        this.loadAll();
                        if (this.checkLyricsProgress) this.checkLyricsProgress();
                        if (this.checkCoversProgress) this.checkCoversProgress();
                    }
                });
            }
        },

        get activeReport() {
            return this.auditReports.find(report => report.id === this.activeSubTab);
        },

        showAuditSection(id) {
            if (id === this.activeSubTab) return;
            if (id === 'summary') this.previousReport = this.activeSubTab;
            this.activeSubTab = id;
            this.$nextTick(() => {
                const target = id === 'summary'
                    ? this.$root.querySelector(`[data-audit-report="${this.previousReport}"]`) || this.$refs.auditSummaryHeading
                    : this.$refs.auditDetailHeading;
                target.focus({ preventScroll: true });
                if (id === 'summary') target.scrollIntoView({ block: 'nearest' });
                else this.$root.scrollIntoView({ block: 'start' });
            });
        },

        reportCount(report) {
            const id = report.id;
            if (id === 'censorship') return '›';
            if (this.reportErrors[id] || (id === 'paths' && this.reportErrors.conflicts)) return 'Ошибка';
            if (!this.reportRequests[id]?.loaded) return '—';
            return report.count(this) ?? '—';
        },

        async loadAll(force = false) {
            if (this.isLoading) {
                this.forceRefreshPending ||= force;
                return;
            }
            this.isLoading = true;
            try {
                do {
                    this.forceRefreshPending = false;
                    if (force) await this.loadReport('refresh', '/files/audit/refresh', () => {}, { method: 'POST' });
                    await Promise.all([
                        this.loadSummary(),
                        this.loadMissingLyrics(),
                        this.loadMissingCovers(),
                        this.loadDuplicates(),
                        this.loadIncompleteAlbums(),
                        this.loadInvalidPaths(),
                        this.loadArtistConflicts(),
                        this.loadNonEnGenres(),
                        this.loadTagIssues(),
                    ]);
                    force = this.forceRefreshPending;
                } while (force);
            } finally {
                this.isLoading = false;
            }
        },

        async loadReport(id, url, apply, options) {
            this.reportRequests[id] ||= { sequence: 0, loaded: false, loading: false };
            const request = this.reportRequests[id];
            const sequence = ++request.sequence;
            request.loading = true;
            try {
                const response = await window.api.raw(url, options);
                if (!response.ok) throw new Error(`HTTP ${response.status}`);
                const data = await response.json();
                if (sequence !== request.sequence) return;
                apply(data);
                request.loaded = true;
                this.reportErrors[id] = false;
            } catch (error) {
                if (sequence !== request.sequence) return;
                this.reportErrors[id] = true;
                console.error('Ошибка загрузки аудита:', id, error);
            } finally {
                if (sequence === request.sequence) request.loading = false;
            }
        },

        loadSummary() {
            return this.loadReport('summary', `/files/audit/summary?_t=${Date.now()}`, data => { this.summary = data; });
        },

        loadMissingLyrics() {
            return this.loadReport('lyrics', `/files/audit/missing-lyrics?_t=${Date.now()}`, data => { this.missingLyrics = data; });
        },

        loadMissingCovers() {
            return this.loadReport('covers', `/files/audit/missing-covers?limit=101&_t=${Date.now()}`, data => { this.missingCovers = data; });
        },

        loadDuplicates() {
            return this.loadReport('duplicates', `/files/audit/duplicates?_t=${Date.now()}`, data => { this.duplicatesData = data; });
        },

        loadInvalidPaths() {
            return this.loadReport('paths', `/files/audit/invalid-paths?_t=${Date.now()}`, data => { this.invalidPaths = data; });
        },

        loadArtistConflicts() {
            return this.loadReport('conflicts', '/files/audit/artist-conflicts', data => { this.artistConflicts = data; });
        },

        async resolveArtistConflict(conflict, artistID) {
            try {
                const response = await window.api.raw('/files/audit/artist-conflicts/resolve', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ path: conflict.path, album_artist: conflict.album_artist, artist_id: artistID }),
                });
                if (!response.ok) throw new Error('Не удалось применить выбор');
                await this.loadArtistConflicts();
                await this.loadSummary();
            } catch (error) {
                Alpine.store('app').toast(error.message, 'error');
            }
        },

        loadNonEnGenres() {
            return this.loadReport('genres', `/files/audit/non-en-genres?_t=${Date.now()}`, data => { this.nonEnGenres = data; });
        },
    };
}
