/**
 * Компонент глобального поиска по медиатеке (Header Global Search).
 * Обрабатывает горячую клавишу Ctrl+K, поиск артистов/альбомов/треков
 * и переход к каталогу в файловом менеджере.
 */
function headerSearchComponent() {
    return {
        searchQuery: '',
        isOpen: false,
        isLoading: false,
        searchGeneration: 0,
        results: { artists: [], albums: [], tracks: [] },

        get hasSearchResults() {
            const { artists, albums, tracks } = this.results;
            return Boolean(artists?.length || albums?.length || tracks?.length);
        },

        async performSearch() {
            const generation = ++this.searchGeneration;
            const q = this.searchQuery.trim();
            if (!q) {
                this.isOpen = false;
                this.isLoading = false;
                this.results = { artists: [], albums: [], tracks: [] };
                return;
            }
            this.isLoading = true;
            try {
                const res = await window.api.raw('/files/search?query=' + encodeURIComponent(q));
                if (res.ok) {
                    const results = await res.json();
                    if (generation !== this.searchGeneration || q !== this.searchQuery.trim()) return;
                    this.results = results;
                    this.isOpen = true;
                }
            } catch (e) {
                console.error('Ошибка глобального поиска:', e);
            } finally {
                if (generation === this.searchGeneration) this.isLoading = false;
            }
        },

        getTrackDir(path) {
            if (!path || typeof path !== 'string') return '';
            const idx = path.lastIndexOf('/');
            return idx !== -1 ? path.substring(0, idx) : '';
        },

        navigateToDir(path) {
            this.isOpen = false;
            Alpine.store('app').activeTab = 'files';
            window.dispatchEvent(new CustomEvent('puddletag-load-path', { detail: path || '' }));
        }
    };
}
