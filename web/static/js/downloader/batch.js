/**
 * Модуль пакетного ввода и парсинга ссылок для Downloader.
 */
window.DownloaderBatch = {
    async pasteBatchUrls(downloader) {
        try {
            const text = window.AppClipboard ? await window.AppClipboard.readText() : null;
            if (text) {
                if (downloader.batchUrlsText && downloader.batchUrlsText.trim()) {
                    downloader.batchUrlsText += '\n' + text;
                } else {
                    downloader.batchUrlsText = text;
                }
                downloader.batchError = '';
            }
        } catch (err) {
            downloader.batchError = 'Не удалось прочитать буфер. Вставьте ссылки в поле.';
        }
    },

    getParsedBatchUrls(downloader) {
        const raw = (downloader.batchUrlsText || '').trim();
        if (!raw) return [];

        const lines = raw.split(/[\r\n]+/);
        const urls = [];
        for (const line of lines) {
            const trimmed = line.trim();
            if (!trimmed) continue;

            const tokens = trimmed.split(/[\s,]+/);
            if (
                tokens.length > 1 &&
                tokens.every((t) => /^https?:\/\//i.test(t) || /^magnet:/i.test(t) || t.includes('.'))
            ) {
                urls.push(...tokens);
            } else {
                urls.push(trimmed);
            }
        }
        return urls.filter((u) => u.length > 0);
    },

    async submitBatchDownloads(downloader) {
        const rawUrls = this.getParsedBatchUrls(downloader);
        if (!rawUrls.length) {
            downloader.batchError = 'Добавьте хотя бы одну ссылку.';
            return;
        }

        const urls = rawUrls.map((u) =>
            !/^https?:\/\//i.test(u) && !/^magnet:/i.test(u) && u.includes('.') ? 'https://' + u : u
        );

        downloader.isSubmitting = true;
        downloader.batchError = '';
        try {
            const response = await window.api.raw('/downloads/batch', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    urls: urls,
                    source: downloader.source,
                }),
            });

            if (!response.ok) {
                const err = await response.json().catch(() => ({}));
                throw new Error(err.message || err.error || 'Ошибка пакетной загрузки');
            }

            const batchData = await response.json();
            downloader.batchUrlsText = '';
            Alpine.store('app').toast(`Поставлено в очередь задач: ${batchData.total_queued}`, 'success');
            if (Alpine.store('app').queue) {
                Alpine.store('app').queue.isOpen = true;
                Alpine.store('app').queue.wakeUpPolling();
            }
        } catch (err) {
            downloader.batchError = err.message || 'Не удалось добавить ссылки в очередь.';
        } finally {
            downloader.isSubmitting = false;
        }
    }
};
