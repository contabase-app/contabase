(function () {
    'use strict';

    if (window.__contabaseConfiguracoesContasReady) return;
    window.__contabaseConfiguracoesContasReady = true;

    function currentDialog() {
        return document.querySelector('[data-account-drawer]');
    }

    function currentBody(dialog) {
        return dialog ? dialog.querySelector('[data-account-drawer-body]') : null;
    }

    function rememberCreateMarkup(body) {
        if (body && body.querySelector('#createAccountType')) {
            window.__contabaseContasCreateMarkup = body.innerHTML;
        }
    }

    function openDrawer(mode, heading, body, title) {
        if (mode === 'create' && !body.querySelector('#createAccountType') && window.__contabaseContasCreateMarkup) {
            body.innerHTML = window.__contabaseContasCreateMarkup;
        }
        if (title) title.textContent = heading || 'Conta';
        if (typeof dialogShow === 'function') dialogShow();
    }

    function dialogShow() {
        var dialog = currentDialog();
        if (!dialog) return;
        if (typeof dialog.showModal === 'function') dialog.showModal();
        else dialog.setAttribute('open', 'open');
    }

    function closeDialog() {
        var dialog = currentDialog();
        if (dialog && typeof dialog.close === 'function') dialog.close();
    }

    function focusFirstField(body) {
        if (!body) return;
        var field = body.querySelector('input:not([type="hidden"]), select, textarea');
        if (field) field.focus();
    }

    document.addEventListener('click', function (event) {
        var dialog = currentDialog();
        var body = currentBody(dialog);
        if (dialog) rememberCreateMarkup(body);

        var closer = event.target.closest('[data-account-drawer-close]');
        if (closer) {
            event.preventDefault();
            closeDialog();
            return;
        }
        if (dialog && event.target === dialog) {
            var rect = dialog.getBoundingClientRect();
            if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) {
                closeDialog();
            }
        }

        var opener = event.target.closest('[data-account-drawer-open]');
        if (opener && dialog && body) {
            openDrawer('create', 'Nova conta', body, dialog.querySelector('[data-account-drawer-title]'));
            return;
        }
        var edit = event.target.closest('[data-account-edit-url]');
        if (edit && dialog && body) {
            openDrawer('edit', edit.dataset.accountEditTitle || 'Editar conta', body, dialog.querySelector('[data-account-drawer-title]'));
            body.innerHTML = '<p class="cb-v2-help">Carregando…</p>';
            if (window.htmx && typeof window.htmx.ajax === 'function') {
                window.htmx.ajax('GET', edit.dataset.accountEditUrl, { target: body, swap: 'innerHTML' });
            }
            return;
        }

        document.querySelectorAll('details[data-config-row-menu][open]').forEach(function (menu) {
            if (!menu.contains(event.target)) menu.removeAttribute('open');
        });
    });

    document.addEventListener('keydown', function (event) {
        if (event.key !== 'Escape') return;
        document.querySelectorAll('details[data-config-row-menu][open]').forEach(function (menu) {
            menu.removeAttribute('open');
        });
    });

    document.body.addEventListener('htmx:afterSwap', function (event) {
        var dialog = currentDialog();
        var body = currentBody(dialog);
        if (!body) return;
        if (event.target !== body && !body.contains(event.target)) return;
        rememberCreateMarkup(body);
        if (window.lucide && typeof window.lucide.createIcons === 'function') {
            window.lucide.createIcons();
        }
        focusFirstField(body);
    });

    rememberCreateMarkup(currentBody(currentDialog()));
})();
