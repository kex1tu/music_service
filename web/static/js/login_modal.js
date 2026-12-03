/**
 * Компонент модального окна авторизации (Login Modal).
 */
function loginModalComponent() {
    return {
        loginUser: '',
        password: '',
        isLoggingIn: false,
        error: null,

        syncDialog(isOpen) {
            const dialog = this.$el;
            if (isOpen && !dialog.open) {
                dialog.showModal();
            } else if (!isOpen && dialog.open) {
                dialog.close();
            }
        },

        keepFocus(event) {
            const fields = this.$el.querySelectorAll('button, input');
            const first = fields[0];
            const last = fields[fields.length - 1];
            if (event.shiftKey && event.target === first) {
                event.preventDefault();
                last.focus();
            } else if (!event.shiftKey && event.target === last) {
                event.preventDefault();
                first.focus();
            }
        },

        close() {
            Alpine.store('app').closeLoginModal();
        },

        async doLogin() {
            if (this.isLoggingIn) return;
            this.isLoggingIn = true;
            this.error = null;
            try {
                const res = await window.api.raw('/login', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ login: this.loginUser, password: this.password })
                });
                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.message || 'Неверный логин или пароль');
                }
                this.close();
                Alpine.store('app').user = this.loginUser;
                Alpine.store('app').toast('Авторизация успешна', 'success');
                this.$nextTick(() => document.getElementById('account-logout')?.focus());
                if (Alpine.store('app').queue) {
                    await Alpine.store('app').queue.fetchQueue();
                    Alpine.store('app').queue.scheduleNextPoll();
                }
                if (typeof Alpine.store('app').runPendingTagEditorHandoff === 'function') {
                    await Alpine.store('app').runPendingTagEditorHandoff();
                }
                window.dispatchEvent(new CustomEvent('refresh-file-manager'));
            } catch (e) {
                this.error = e.message;
            } finally {
                this.isLoggingIn = false;
            }
        }
    };
}
