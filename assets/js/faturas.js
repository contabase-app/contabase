// Faturas — Payment modals + month selector
// Extracted from templates/pages/faturas.html inline <script> blocks (Phase D.5.2)
// Globals required by event-handlers.js data-onclick dispatch:
//   closeSettlePaymentModal, closePartialPaymentModal, openPartialPaymentModal

(function () {
    'use strict';

    // --- Money utilities (extracted from original inline) ---

    function parseMoney(raw) {
        var s = String(raw || '').replace(/[^\d,.\-]/g, '').trim();
        if (!s) return 0;
        var comma = s.lastIndexOf(',');
        var dot = s.lastIndexOf('.');
        var sep = comma > dot ? comma : dot;
        var whole = sep >= 0 ? s.slice(0, sep).replace(/[^\d\-]/g, '') : s.replace(/[^\d\-]/g, '');
        var frac = sep >= 0 ? s.slice(sep + 1).replace(/\D/g, '').slice(0, 2) : '';
        while (frac.length < 2) frac += '0';
        var cents = parseInt(whole || '0', 10) * 100 + parseInt(frac || '0', 10);
        return isNaN(cents) ? 0 : cents;
    }

    function parseCentsValue(raw) {
        var digits = String(raw || '').replace(/\D/g, '');
        if (!digits) return 0;
        var cents = parseInt(digits, 10);
        return isNaN(cents) ? 0 : cents;
    }

    function formatMoney(cents) {
        if (cents < 0) cents = 0;
        return 'R$ ' + Math.floor(cents / 100).toLocaleString('pt-BR') + ',' + String(cents % 100).padStart(2, '0');
    }

    function partialFeedback(modal, input, message) {
        var errorEl = modal ? modal.querySelector('[data-partial-payment-error]') : null;
        var touched = input && input.dataset && input.dataset.partialTouched === '1';
        var visible = Boolean(message) && touched;
        if (errorEl) {
            errorEl.textContent = visible ? message : '';
            errorEl.hidden = !visible;
        }
        if (input && typeof input.setAttribute === 'function') {
            input.setAttribute('aria-invalid', (touched && message) ? 'true' : 'false');
        }
    }

    function updatePartialPaymentSummary(modal, input, output) {
        if (!modal || !input || !output) return;

        var pending = parseCentsValue(modal.getAttribute('data-pending-cents'));
        var payment = parseMoney(input.value);

        output.textContent = formatMoney(pending - payment);

        if (typeof input.setCustomValidity !== 'function') return;

        var message = '';
        if (!String(input.value || '').trim()) {
            message = 'Informe o valor do pagamento parcial.';
        } else if (payment <= 0) {
            message = 'Informe um valor maior que zero.';
        } else if (payment > pending) {
            message = 'Pagamento maior que o saldo pendente da fatura.';
        }
        input.setCustomValidity(message);
        partialFeedback(modal, input, message);
    }

    // --- Durable partial payment operation identity -------------------------
    // The backend remains the financial authority (deterministic IDs + payload
    // comparison). The browser only preserves the pending operation identity so
    // retries after timeout/reload reuse the same intent instead of creating a
    // new payment. Records contain only non-sensitive identifiers and state.

    var partialPendingPrefix = 'contabase:invoice-payment:v1';
    var partialUnknownMessage = 'O resultado deste pagamento ainda precisa ser confirmado. Tente novamente mantendo os mesmos dados; a mesma operação será reutilizada para evitar pagamento duplicado.';
    var partialBlockedMessage = 'Não foi possível proteger este pagamento contra duplicidade porque o armazenamento local ou a coordenação segura entre abas está indisponível. Ative o armazenamento local ou use um navegador compatível para continuar.';

    function partialModalFromNode(node) {
        if (!node) return null;
        if (typeof node.closest === 'function') {
            var modal = node.closest('#invoice-partial-payment-modal');
            if (modal) return modal;
        }
        if (node.id === 'invoice-partial-payment-modal') return node;
        return null;
    }

    function partialElements(modal) {
        if (!modal) return null;
        var form = modal.querySelector('[data-partial-payment-form]') || modal.querySelector('form');
        if (!form) return null;
        var input = form.querySelector('input[name="request_id"]');
        if (!input) return null;
        return {
            modal: modal,
            form: form,
            input: input,
            amount: modal.querySelector('[data-partial-payment-amount]'),
            output: modal.querySelector('[data-partial-payment-remaining]'),
            error: modal.querySelector('[data-partial-payment-error]'),
            notice: modal.querySelector('[data-partial-payment-pending-notice]'),
            reset: modal.querySelector('[data-partial-payment-reset]'),
            invoiceInput: form.querySelector('input[name="invoice_id"]')
        };
    }

    function partialStorage() {
        try {
            if (window && window.localStorage) return window.localStorage;
        } catch (error) { /* storage access blocked */ }
        try {
            if (typeof localStorage !== 'undefined') return localStorage;
        } catch (error) { /* storage access blocked */ }
        return null;
    }

    function partialStorageAvailable() {
        var storage = partialStorage();
        if (!storage || typeof storage.getItem !== 'function' || typeof storage.setItem !== 'function') return false;
        try {
            var key = 'contabase:storage-probe:v1';
            storage.setItem(key, '1');
            if (typeof storage.removeItem === 'function') storage.removeItem(key);
            return true;
        } catch (error) {
            return false;
        }
    }

    function partialLocks() {
        var nav = null;
        try {
            if (window && window.navigator) nav = window.navigator;
        } catch (error) { nav = null; }
        if (!nav) {
            try {
                if (typeof navigator !== 'undefined') nav = navigator;
            } catch (error) { nav = null; }
        }
        if (nav && nav.locks && typeof nav.locks.request === 'function') return nav.locks;
        return null;
    }

    function partialLockName(key) {
        return partialPendingPrefix + ':lock:' + key;
    }

    function partialCoordinationAvailable() {
        return !!partialLocks() && partialStorageAvailable();
    }

    function withPartialLock(key, task) {
        if (!key) return Promise.resolve({ lockAvailable: false, error: 'missing_key' });
        var locks = partialLocks();
        if (!locks) return Promise.resolve({ lockAvailable: false, error: 'locks_unavailable' });
        try {
            var request = locks.request(partialLockName(key), { mode: 'exclusive' }, function () {
                return Promise.resolve().then(task);
            });
            return Promise.resolve(request).then(function (result) {
                return { lockAvailable: true, result: result };
            }, function (error) {
                return { lockAvailable: false, error: error };
            });
        } catch (error) {
            return Promise.resolve({ lockAvailable: false, error: error });
        }
    }

    function partialStorageKeyFor(workspace, actor, invoice, operation) {
        workspace = String(workspace || '').trim();
        actor = String(actor || '').trim();
        invoice = String(invoice || '').trim();
        operation = String(operation || 'invoice_partial_payment').trim() || 'invoice_partial_payment';
        if (!workspace || !actor || !invoice) return '';
        return partialPendingPrefix + ':' + encodeURIComponent(workspace) + ':' + encodeURIComponent(actor) + ':' + encodeURIComponent(invoice) + ':' + encodeURIComponent(operation);
    }

    function partialStorageKey(modal) {
        if (!modal || typeof modal.getAttribute !== 'function') return '';
        var workspace = modal.getAttribute('data-partial-payment-workspace');
        var actor = modal.getAttribute('data-partial-payment-actor');
        var invoice = modal.getAttribute('data-partial-payment-invoice');
        var operation = modal.getAttribute('data-partial-payment-operation');
        if (!invoice) {
            var els = partialElements(modal);
            if (els && els.invoiceInput) invoice = els.invoiceInput.value;
        }
        return partialStorageKeyFor(workspace, actor, invoice, operation);
    }

    function reconcilePaidInvoicePendingOperation() {
        if (!document || typeof document.querySelector !== 'function') return Promise.resolve(false);
        var summary = document.querySelector('[data-invoice-payment-status]');
        if (!summary || typeof summary.getAttribute !== 'function') return Promise.resolve(false);
        if (String(summary.getAttribute('data-invoice-payment-status') || '').toUpperCase() !== 'PAID') return Promise.resolve(false);
        var key = partialStorageKeyFor(
            summary.getAttribute('data-invoice-payment-workspace'),
            summary.getAttribute('data-invoice-payment-actor'),
            summary.getAttribute('data-invoice-payment-invoice'),
            'invoice_partial_payment'
        );
        if (!key || !partialCoordinationAvailable()) return Promise.resolve(false);
        return withPartialLock(key, function () {
            var state = readPartialPendingRaw(key);
            if (!state.exists && !state.corrupt) return { cleared: false };
            if (!clearPartialPendingRaw(key)) return { cleared: false };
            var verify = readPartialPendingRaw(key);
            return { cleared: verify.exists === false && verify.corrupt === false };
        }).then(function (wrapped) {
            if (!wrapped.lockAvailable || !wrapped.result) return false;
            return wrapped.result.cleared === true;
        });
    }

    function partialRequiresKey(modal) {
        return !!(modal && typeof modal.getAttribute === 'function' && modal.getAttribute('data-partial-payment-requires-key') === 'true');
    }

    function readPartialPendingRaw(key) {
        var result = { exists: false, corrupt: false, record: null, unavailable: false };
        if (!key) return result;
        var storage = partialStorage();
        if (!storage || typeof storage.getItem !== 'function') {
            result.unavailable = true;
            return result;
        }
        var raw = null;
        try { raw = storage.getItem(key); } catch (error) {
            result.unavailable = true;
            return result;
        }
        if (raw === null || raw === undefined || raw === '') return result;
        result.exists = true;
        try {
            var parsed = JSON.parse(raw);
            if (parsed && typeof parsed.requestId === 'string' && parsed.requestId.trim() !== '') {
                result.record = parsed;
                return result;
            }
        } catch (error) { /* corrupted pending record */ }
        result.corrupt = true;
        return result;
    }

    function writePartialPendingRaw(key, record) {
        if (!key || !record || typeof record.requestId !== 'string' || !record.requestId.trim()) return false;
        var storage = partialStorage();
        if (!storage || typeof storage.setItem !== 'function') return false;
        try {
            storage.setItem(key, JSON.stringify({
                requestId: record.requestId,
                status: record.status || 'submitted',
                updatedAt: Date.now()
            }));
            return true;
        } catch (error) {
            return false;
        }
    }

    function clearPartialPendingRaw(key) {
        if (!key) return false;
        var storage = partialStorage();
        if (!storage || typeof storage.removeItem !== 'function') return false;
        try {
            storage.removeItem(key);
            return true;
        } catch (error) {
            return false;
        }
    }

    function newPartialRequestID() {
        try {
            if (window && window.crypto && typeof window.crypto.randomUUID === 'function') {
                return window.crypto.randomUUID();
            }
        } catch (error) { /* fallback below */ }
        var bytes = '';
        try {
            if (window && window.crypto && typeof window.crypto.getRandomValues === 'function' && typeof Uint8Array === 'function') {
                var values = new Uint8Array(16);
                window.crypto.getRandomValues(values);
                for (var i = 0; i < values.length; i++) bytes += ('0' + values[i].toString(16)).slice(-2);
            }
        } catch (error) { bytes = ''; }
        if (bytes.length !== 32) {
            bytes = '';
            for (var j = 0; j < 32; j++) bytes += Math.floor(Math.random() * 16).toString(16);
        }
        bytes = bytes.slice(0, 12) + '4' + bytes.slice(13, 16) + ((parseInt(bytes.charAt(16), 16) & 3) | 8).toString(16) + bytes.slice(17, 32);
        return bytes.slice(0, 8) + '-' + bytes.slice(8, 12) + '-' + bytes.slice(12, 16) + '-' + bytes.slice(16, 20) + '-' + bytes.slice(20, 32);
    }

    function partialConflictMessage(status) {
        if (status === 'conflict_payload') {
            return 'Já existe um pagamento registrado com esta identificação, mas com dados diferentes. Confira os lançamentos da fatura antes de iniciar um novo pagamento.';
        }
        if (status === 'conflict_reversed') {
            return 'O pagamento anterior com esta identificação foi revertido. Inicie um novo pagamento para registrar outra operação.';
        }
        return 'A fatura ou a operação mudou desde o envio. Confira os dados atuais antes de iniciar um novo pagamento.';
    }

    function showPartialNotice(modal, message, showReset) {
        if (!modal) return;
        var els = partialElements(modal);
        if (!els) return;
        if (els.notice) {
            els.notice.textContent = message || '';
            els.notice.hidden = !message;
        }
        if (els.reset) {
            els.reset.hidden = !showReset;
        }
    }

    function applySyncedPartialState(modal, state, requiresKey) {
        var els = partialElements(modal);
        if (!els) return false;
        if (state.unavailable) {
            if (requiresKey) {
                showPartialNotice(modal, partialBlockedMessage, false);
                return false;
            }
            if (!String(els.input.value || '').trim()) els.input.value = newPartialRequestID();
            showPartialNotice(modal, '', false);
            return true;
        }
        if (state.corrupt) {
            showPartialNotice(modal, 'Não foi possível recuperar com segurança a identificação do pagamento pendente. Use "Novo pagamento" para iniciar uma nova tentativa.', true);
            return false;
        }
        if (!state.record) {
            if (!String(els.input.value || '').trim()) els.input.value = newPartialRequestID();
            showPartialNotice(modal, '', false);
            return true;
        }
        els.input.value = state.record.requestId;
        var status = String(state.record.status || '');
        if (status.indexOf('conflict') === 0 || status === 'needs_resolution') {
            showPartialNotice(modal, partialConflictMessage(status), true);
            return false;
        }
        if (status === 'submitted' || status === 'unknown') {
            showPartialNotice(modal, partialUnknownMessage, false);
            return true;
        }
        showPartialNotice(modal, '', false);
        return true;
    }

    function syncPartialModalIdentity(modal) {
        var els = partialElements(modal);
        if (!els) return Promise.resolve(false);
        var seq = (modal.__contaPartialSyncSeq || 0) + 1;
        modal.__contaPartialSyncSeq = seq;
        var key = partialStorageKey(modal);
        var requiresKey = partialRequiresKey(modal);
        var apply = function (state) {
            if (seq !== modal.__contaPartialSyncSeq) return true;
            if (modal.__contaPartialClaiming || modal.__contaPartialResetInProgress || modal.__contaPartialAuthorized) return true;
            return applySyncedPartialState(modal, state, requiresKey);
        };
        if (requiresKey && (!key || !partialCoordinationAvailable())) {
            if (seq === modal.__contaPartialSyncSeq) showPartialNotice(modal, partialBlockedMessage, false);
            return Promise.resolve(false);
        }
        if (!key) {
            return Promise.resolve(apply({ exists: false, corrupt: false, record: null, unavailable: false }));
        }
        if (!partialLocks() || !partialStorageAvailable()) {
            if (requiresKey) {
                if (seq === modal.__contaPartialSyncSeq) showPartialNotice(modal, partialBlockedMessage, false);
                return Promise.resolve(false);
            }
            return Promise.resolve(apply(readPartialPendingRaw(key)));
        }
        return withPartialLock(key, function () {
            return readPartialPendingRaw(key);
        }).then(function (wrapped) {
            if (!wrapped.lockAvailable) {
                if (requiresKey) {
                    if (seq === modal.__contaPartialSyncSeq) showPartialNotice(modal, partialBlockedMessage, false);
                    return false;
                }
                return apply(readPartialPendingRaw(key));
            }
            return apply(wrapped.result || { exists: false, corrupt: false, record: null, unavailable: false });
        });
    }

    function legacyPartialFallback(modal, key, current, requiresKey) {
        if (requiresKey) return { ok: false, reason: 'unavailable', priorStatus: 'new' };
        var existing = null;
        if (key && partialStorageAvailable()) {
            var state = readPartialPendingRaw(key);
            if (state.corrupt) {
                return { ok: false, reason: 'corrupt', priorStatus: 'corrupt' };
            }
            if (state.unavailable) {
                existing = null;
            } else if (state.record) {
                existing = state.record;
            }
        }
        if (existing) {
            // A protected pending operation already exists; do not silently
            // replace it with a fresh identity without cross-tab coordination.
            return { ok: false, reason: 'coordination_unavailable_pending', priorStatus: existing.status || 'submitted' };
        }
        return { ok: true, requestId: current || newPartialRequestID(), priorStatus: 'new', key: key, legacy: true };
    }

    function claimPartialOperation(modal) {
        var els = partialElements(modal);
        if (!els) return Promise.resolve({ ok: true, requestId: '', priorStatus: 'new', legacy: true });
        var current = String(els.input.value || '').trim();
        var key = partialStorageKey(modal);
        var requiresKey = partialRequiresKey(modal);
        if (requiresKey && (!key || !partialStorageAvailable())) {
            return Promise.resolve({ ok: false, reason: 'unavailable', priorStatus: 'new' });
        }
        var locks = partialLocks();
        if (!locks) {
            return Promise.resolve(legacyPartialFallback(modal, key, current, requiresKey));
        }
        if (!key || !partialStorageAvailable()) {
            return Promise.resolve(legacyPartialFallback(modal, key, current, requiresKey));
        }
        return withPartialLock(key, function () {
            if (!partialStorageAvailable()) {
                return { ok: false, reason: 'unavailable', priorStatus: 'new' };
            }
            var state = readPartialPendingRaw(key);
            if (state.unavailable) {
                return { ok: false, reason: 'unavailable', priorStatus: 'new' };
            }
            if (state.corrupt) {
                return { ok: false, reason: 'corrupt', priorStatus: 'corrupt' };
            }
            var requestId = '';
            var priorStatus = 'new';
            if (state.record) {
                var status = String(state.record.status || '');
                if (status.indexOf('conflict') === 0 || status === 'needs_resolution') {
                    return { ok: false, reason: 'conflict', status: status, requestId: state.record.requestId, priorStatus: status };
                }
                requestId = state.record.requestId;
                priorStatus = status || 'submitted';
            } else {
                requestId = current || newPartialRequestID();
            }
            var nextStatus = priorStatus === 'unknown' ? 'unknown' : 'submitted';
            if (!writePartialPendingRaw(key, { requestId: requestId, status: nextStatus })) {
                if (requiresKey) return { ok: false, reason: 'unavailable', priorStatus: priorStatus };
                return { ok: true, requestId: requestId, priorStatus: priorStatus, key: key, legacy: true };
            }
            var verify = readPartialPendingRaw(key);
            if (verify.unavailable || verify.corrupt || !verify.record || verify.record.requestId !== requestId) {
                if (requiresKey) return { ok: false, reason: 'verify_failed', priorStatus: priorStatus };
                return { ok: true, requestId: requestId, priorStatus: priorStatus, key: key, legacy: true };
            }
            return { ok: true, requestId: requestId, priorStatus: priorStatus, key: key, legacy: false };
        }).then(function (wrapped) {
            if (!wrapped.lockAvailable) {
                return legacyPartialFallback(modal, key, current, requiresKey);
            }
            return wrapped.result || { ok: false, reason: 'unavailable', priorStatus: 'new' };
        });
    }

    function showPartialClaimFailure(modal, result) {
        var reason = result && result.reason ? result.reason : '';
        if (reason === 'conflict') {
            var els = partialElements(modal);
            if (els && result.requestId) els.input.value = result.requestId;
            showPartialNotice(modal, partialConflictMessage(result.status), true);
            return;
        }
        if (reason === 'corrupt') {
            showPartialNotice(modal, 'Não foi possível recuperar com segurança a identificação do pagamento pendente. Use "Novo pagamento" para iniciar uma nova tentativa.', true);
            return;
        }
        showPartialNotice(modal, partialBlockedMessage, false);
    }

    function resumePartialFormSubmission(form) {
        if (typeof form.requestSubmit === 'function') {
            form.requestSubmit();
            return;
        }
        if (typeof form.dispatchEvent === 'function' && typeof Event === 'function') {
            form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
        }
    }

    function startControlledPartialSubmission(modal) {
        if (!modal || modal.__contaPartialClaiming || modal.__contaPartialResetInProgress) return;
        modal.__contaPartialClaiming = true;
        claimPartialOperation(modal).then(function (result) {
            modal.__contaPartialClaiming = false;
            if (!result || !result.ok) {
                showPartialClaimFailure(modal, result || { reason: 'unavailable' });
                return;
            }
            var els = partialElements(modal);
            if (!els) return;
            els.input.value = result.requestId;
            modal.__contaPartialAuthorized = {
                form: els.form,
                requestId: result.requestId,
                priorStatus: result.priorStatus || 'new',
                key: result.key || partialStorageKey(modal),
                legacy: result.legacy === true,
                endpoint: '/cartoes/faturas/pagar'
            };
            if (result.legacy === false && result.priorStatus === 'unknown') {
                showPartialNotice(modal, partialUnknownMessage, false);
            } else if (result.legacy === false) {
                showPartialNotice(modal, '', false);
            }
            resumePartialFormSubmission(els.form);
        }, function () {
            modal.__contaPartialClaiming = false;
            showPartialClaimFailure(modal, { reason: 'unavailable' });
        });
    }

    function partialResponseEndpointMatches(xhr, meta) {
        var expected = meta && meta.endpoint ? String(meta.endpoint) : '/cartoes/faturas/pagar';
        if (!xhr || typeof xhr.responseURL !== 'string' || !xhr.responseURL) return true;
        try {
            if (typeof URL === 'function') {
                var base = (window && window.location && window.location.href) ? window.location.href : 'http://localhost/';
                var parsed = new URL(xhr.responseURL, base);
                return parsed.pathname === expected;
            }
        } catch (error) {
            return false;
        }
        var raw = String(xhr.responseURL || '').replace(/^https?:\/\/[^/]+/i, '').split('?')[0].split('#')[0];
        return raw === expected;
    }

    function determinePartialResponseOutcome(meta, statusCode, result, endpointMatches) {
        if (!endpointMatches) return { kind: 'unknown' };
        if (result === 'confirmed' && statusCode >= 200 && statusCode < 300) {
            return { kind: 'confirmed' };
        }
        if (result === 'conflict_payload' || result === 'conflict_reversed' || result === 'conflict_state') {
            return { kind: 'conflict', status: result };
        }
        if (statusCode === 409) {
            return { kind: 'conflict', status: 'needs_resolution' };
        }
        if (result === 'rejected') {
            if (String(meta.priorStatus || 'new') === 'new') return { kind: 'rejected_cleared' };
            return { kind: 'unknown' };
        }
        return { kind: 'unknown' };
    }

    function currentPartialResponseModal(meta) {
        var modal = meta.modal && meta.modal.isConnected !== false ? meta.modal : document.getElementById('invoice-partial-payment-modal');
        if (modal && !partialModalFromNode(modal)) modal = document.getElementById('invoice-partial-payment-modal');
        return modal;
    }

    function applyPartialResponseOutcome(meta, outcome) {
        if (!outcome) return;
        var modal = currentPartialResponseModal(meta);
        var els = modal ? partialElements(modal) : null;
        if (!els) return;
        var inputValue = String(els.input.value || '').trim();
        if (outcome.outcome === 'confirmed' || outcome.outcome === 'rejected_cleared') {
            if (inputValue === meta.requestId || !inputValue) {
                els.input.value = newPartialRequestID();
                if (modal) showPartialNotice(modal, '', false);
            }
            return;
        }
        if (outcome.outcome === 'conflict' && outcome.applied) {
            els.input.value = meta.requestId;
            if (modal) showPartialNotice(modal, partialConflictMessage(outcome.status), true);
            return;
        }
        if (outcome.outcome === 'unknown' && outcome.applied) {
            els.input.value = meta.requestId;
            if (modal) showPartialNotice(modal, partialUnknownMessage, false);
        }
    }

    function applyLegacyPartialResponseOutcome(meta, outcome) {
        if (!outcome || !meta.legacy) return;
        var modal = currentPartialResponseModal(meta);
        var els = modal ? partialElements(modal) : null;
        if (!els) return;
        var inputValue = String(els.input.value || '').trim();
        if (inputValue !== String(meta.requestId || '')) return;
        if (outcome.kind === 'confirmed' || outcome.kind === 'rejected_cleared') {
            els.input.value = newPartialRequestID();
            if (modal) showPartialNotice(modal, '', false);
            return;
        }
        if (outcome.kind === 'conflict') {
            if (modal) showPartialNotice(modal, partialConflictMessage(outcome.status), true);
            return;
        }
        if (outcome.kind === 'unknown' && modal) {
            showPartialNotice(modal, partialUnknownMessage, false);
        }
    }

    function resetPartialOperation(modal) {
        var els = partialElements(modal);
        if (!els) return Promise.resolve(false);
        if (modal.__contaPartialResetInProgress) return Promise.resolve(false);
        modal.__contaPartialResetInProgress = true;
        var key = partialStorageKey(modal);
        var requiresKey = partialRequiresKey(modal);
        var finish = function () {
            modal.__contaPartialResetInProgress = false;
            var current = partialElements(modal);
            if (!current) return false;
            current.input.value = newPartialRequestID();
            modal.__contaPartialPriorStatus = '';
            modal.__contaPartialAuthorized = null;
            showPartialNotice(modal, '', false);
            if (current.error) {
                current.error.textContent = '';
                current.error.hidden = true;
            }
            if (current.amount && typeof current.amount.focus === 'function') {
                try { current.amount.focus(); } catch (error) { /* ignore focus failure */ }
            }
            return true;
        };
        var failReset = function () {
            modal.__contaPartialResetInProgress = false;
            if (requiresKey) {
                showPartialNotice(modal, partialBlockedMessage, true);
                return false;
            }
            return finish();
        };
        if (!partialCoordinationAvailable()) {
            return Promise.resolve(failReset());
        }
        if (!key) return Promise.resolve(failReset());
        return withPartialLock(key, function () {
            var state = readPartialPendingRaw(key);
            if (!state.exists && !state.corrupt) return { ok: true };
            if (!clearPartialPendingRaw(key)) return { ok: false };
            var verify = readPartialPendingRaw(key);
            return { ok: !verify.exists && !verify.corrupt };
        }).then(function (wrapped) {
            if (!wrapped.lockAvailable || !wrapped.result || !wrapped.result.ok) {
                return failReset();
            }
            return finish();
        }, function () {
            return failReset();
        });
    }

    function handlePartialResponse(xhr) {
        if (!xhr || !xhr.__contaPartialPayment || xhr.__contaPartialHandled) return Promise.resolve();
        xhr.__contaPartialHandled = true;
        var meta = xhr.__contaPartialPayment;
        var statusCode = 0;
        try { statusCode = Number(xhr.status || 0); } catch (error) { statusCode = 0; }
        var result = '';
        try {
            if (typeof xhr.getResponseHeader === 'function') {
                result = String(xhr.getResponseHeader('X-Contabase-Payment-Result') || '').trim();
            }
        } catch (error) { result = ''; }
        var endpointMatches = partialResponseEndpointMatches(xhr, meta);
        var outcome = determinePartialResponseOutcome(meta, statusCode, result, endpointMatches);
        if (meta.legacy) {
            applyLegacyPartialResponseOutcome(meta, outcome);
            return Promise.resolve();
        }
        var key = meta.key || '';
        if (!key) return Promise.resolve();
        if (!partialCoordinationAvailable()) {
            var modal = currentPartialResponseModal(meta);
            var els = modal ? partialElements(modal) : null;
            if (els && String(els.input.value || '').trim() === meta.requestId) {
                if (modal) showPartialNotice(modal, partialUnknownMessage, false);
            }
            return Promise.resolve();
        }
        return withPartialLock(key, function () {
            if (!partialStorageAvailable()) return { applied: false, outcome: 'unavailable' };
            var state = readPartialPendingRaw(key);
            if (state.unavailable || state.corrupt) return { applied: false, outcome: 'stale' };
            if (!state.record) return { applied: false, outcome: 'stale_missing' };
            if (state.record.requestId !== meta.requestId) return { applied: false, outcome: 'stale_identity' };
            if (outcome.kind === 'confirmed') {
                if (!clearPartialPendingRaw(key)) return { applied: false, outcome: 'unavailable' };
                var verifyCleared = readPartialPendingRaw(key);
                if (verifyCleared.exists || verifyCleared.corrupt) return { applied: false, outcome: 'unavailable' };
                return { applied: true, outcome: 'confirmed' };
            }
            if (outcome.kind === 'conflict') {
                if (!writePartialPendingRaw(key, { requestId: meta.requestId, status: outcome.status })) {
                    return { applied: false, outcome: 'unavailable' };
                }
                var verifyConflict = readPartialPendingRaw(key);
                if (!verifyConflict.record || verifyConflict.record.requestId !== meta.requestId) {
                    return { applied: false, outcome: 'unavailable' };
                }
                return { applied: true, outcome: 'conflict', status: outcome.status };
            }
            if (outcome.kind === 'rejected_cleared') {
                if (!clearPartialPendingRaw(key)) return { applied: false, outcome: 'unavailable' };
                var verifyRejected = readPartialPendingRaw(key);
                if (verifyRejected.exists || verifyRejected.corrupt) return { applied: false, outcome: 'unavailable' };
                return { applied: true, outcome: 'rejected_cleared' };
            }
            if (!writePartialPendingRaw(key, { requestId: meta.requestId, status: 'unknown' })) {
                return { applied: false, outcome: 'unavailable' };
            }
            var verifyUnknown = readPartialPendingRaw(key);
            if (!verifyUnknown.record || verifyUnknown.record.requestId !== meta.requestId) {
                return { applied: false, outcome: 'unavailable' };
            }
            return { applied: true, outcome: 'unknown' };
        }).then(function (wrapped) {
            if (!wrapped.lockAvailable || !wrapped.result) {
                var modalUnavailable = currentPartialResponseModal(meta);
                var elsUnavailable = modalUnavailable ? partialElements(modalUnavailable) : null;
                if (elsUnavailable && String(elsUnavailable.input.value || '').trim() === meta.requestId && modalUnavailable) {
                    showPartialNotice(modalUnavailable, partialUnknownMessage, false);
                }
                return;
            }
            applyPartialResponseOutcome(meta, wrapped.result);
        }, function () {
            var modalError = currentPartialResponseModal(meta);
            var elsError = modalError ? partialElements(modalError) : null;
            if (elsError && String(elsError.input.value || '').trim() === meta.requestId && modalError) {
                showPartialNotice(modalError, partialUnknownMessage, false);
            }
        });
    }

    function partialXhrFromEvent(event) {
        return event && event.detail && event.detail.xhr ? event.detail.xhr : null;
    }

    document.addEventListener('submit', function (event) {
        var modal = partialModalFromNode(event && event.target);
        if (!modal) return;
        var els = partialElements(modal);
        if (!els) return;
        if (els.amount && els.output) updatePartialPaymentSummary(modal, els.amount, els.output);
        if (typeof els.form.checkValidity === 'function' && !els.form.checkValidity()) return;
        var auth = modal.__contaPartialAuthorized;
        if (auth && auth.form === els.form && !modal.__contaPartialClaiming && !modal.__contaPartialResetInProgress) {
            return;
        }
        event.preventDefault();
        event.stopImmediatePropagation();
        if (modal.__contaPartialClaiming || modal.__contaPartialResetInProgress) return;
        startControlledPartialSubmission(modal);
    }, true);

    document.body.addEventListener('htmx:configRequest', function (event) {
        var detail = event && event.detail ? event.detail : {};
        var modal = partialModalFromNode(detail.elt);
        if (!modal) return;
        var path = String(detail.path || (detail.requestConfig && detail.requestConfig.path) || '').split('?')[0];
        if (path && path !== '/cartoes/faturas/pagar') return;
        var els = partialElements(modal);
        if (!els) return;
        var auth = modal.__contaPartialAuthorized;
        if (!auth || auth.form !== els.form || !auth.requestId) {
            event.preventDefault();
            if (!modal.__contaPartialClaiming && !modal.__contaPartialResetInProgress) {
                startControlledPartialSubmission(modal);
            }
            return;
        }
        els.input.value = auth.requestId;
        if (detail.parameters) detail.parameters.request_id = auth.requestId;
    });

    document.body.addEventListener('htmx:beforeRequest', function (event) {
        var detail = event && event.detail ? event.detail : {};
        var modal = partialModalFromNode(detail.elt);
        if (!modal) return;
        var els = partialElements(modal);
        if (!els) return;
        var auth = modal.__contaPartialAuthorized;
        if (!auth || auth.form !== els.form || !auth.requestId) {
            event.preventDefault();
            if (!modal.__contaPartialClaiming && !modal.__contaPartialResetInProgress) {
                startControlledPartialSubmission(modal);
            }
            return;
        }
        var meta = {
            modal: modal,
            key: auth.key || partialStorageKey(modal),
            requestId: auth.requestId,
            priorStatus: auth.priorStatus || 'new',
            legacy: auth.legacy === true,
            endpoint: auth.endpoint || '/cartoes/faturas/pagar'
        };
        if (detail.xhr) {
            detail.xhr.__contaPartialPayment = meta;
        }
        modal.__contaPartialAuthorized = null;
    });

    ['htmx:afterRequest', 'htmx:responseError', 'htmx:timeout', 'htmx:sendError'].forEach(function (eventName) {
        document.body.addEventListener(eventName, function (event) {
            handlePartialResponse(partialXhrFromEvent(event));
        });
    });

    if (typeof window.addEventListener === 'function') {
        window.addEventListener('storage', function (event) {
            var key = event && event.key ? String(event.key) : '';
            if (!key || key.indexOf(partialPendingPrefix + ':') !== 0) return;
            var modal = document.getElementById('invoice-partial-payment-modal');
            if (modal) syncPartialModalIdentity(modal);
        });
    }

    // --- Modal focus management (local to Faturas payment dialogs) ---------
    // overlay-stack.js owns history/back/ESC; these dialogs have no shared focus
    // manager, so this keeps keyboard focus inside the open dialog and returns
    // it to the trigger on close. Listeners are bound once per element.

    var settleReturnFocus = null;
    var partialReturnFocus = null;

    function dialogFocusables(root) {
        if (!root || typeof root.querySelectorAll !== 'function') return [];
        return Array.prototype.slice.call(root.querySelectorAll(
            'a[href], button:not([disabled]), select:not([disabled]), input:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )).filter(function (el) {
            return el.offsetWidth > 0 || el.offsetHeight > 0 || el === document.activeElement;
        });
    }

    function trapDialogFocus(event) {
        if (event.key !== 'Tab') return;
        var root = event.currentTarget;
        var items = dialogFocusables(root);
        if (!items.length) return;
        var first = items[0];
        var last = items[items.length - 1];
        if (event.shiftKey && document.activeElement === first) {
            event.preventDefault();
            last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault();
            first.focus();
        }
    }

    function focusDialog(root, selector) {
        window.setTimeout(function () {
            var target = selector && root ? root.querySelector(selector) : null;
            if (target && typeof target.focus === 'function') target.focus();
        }, 0);
    }

    function restoreDialogFocus(element) {
        if (element && element.isConnected && typeof element.focus === 'function') {
            element.focus();
        }
    }

    // --- Global functions (called by data-onclick via event-handlers.js) ---

    window.closeSettlePaymentModal = function () {
        var settleModal = document.getElementById('invoice-settle-payment-modal');
        if (settleModal) {
            settleModal.classList.add('hidden');
            settleModal.classList.remove('flex');
        }
        restoreDialogFocus(settleReturnFocus);
        settleReturnFocus = null;
        if (typeof window.overlayDidClose === 'function') window.overlayDidClose();
    };

    window.closePartialPaymentModal = function () {
        var modal = document.getElementById('invoice-partial-payment-modal');
        if (modal) {
            modal.classList.add('hidden');
            modal.classList.remove('flex');
        }
        restoreDialogFocus(partialReturnFocus);
        partialReturnFocus = null;
        if (typeof window.overlayDidClose === 'function') window.overlayDidClose();
    };

    window.openPartialPaymentModal = function () {
        var modal = document.getElementById('invoice-partial-payment-modal');
        if (modal) {
            syncPartialModalIdentity(modal);
            partialReturnFocus = document.activeElement;
            modal.classList.remove('hidden');
            modal.classList.add('flex');
            if (typeof window.overlayDidOpen === 'function') window.overlayDidOpen('partial-payment');
            focusDialog(modal, '[data-partial-payment-amount]');
        }
    };

    // --- Installment invoice move scope -------------------------------------
    // Parcelamentos usam parent_id/installment_number. A escolha explícita evita
    // confundir a série com recorrência e mantém uma única requisição por ação.
    var invoiceMovePending = null;

    function parseInvoiceMoveValues(raw) {
        if (!raw) return {};
        try {
            var parsed = JSON.parse(raw);
            return parsed && typeof parsed === 'object' ? parsed : null;
        } catch (error) {
            console.error('Invalid invoice move values', error);
            return null;
        }
    }

    function setInvoiceMoveScopeLabel(label) {
        var labelEl = document.querySelector('[data-invoice-move-scope-label]');
        if (!labelEl) return;
        labelEl.textContent = label ? 'Parcela ' + label + '. ' : '';
    }

    function hideInvoiceMoveScopeModal() {
        var modal = document.getElementById('invoice-move-scope-modal');
        if (modal) {
            modal.classList.add('hidden');
            modal.classList.remove('flex');
        }
        if (typeof window.overlayDidClose === 'function') window.overlayDidClose();
    }

    window.openInvoiceMoveScope = function (url, values, label, targetID) {
        var modal = document.getElementById('invoice-move-scope-modal');
        if (!modal || !url || !values) return;
        invoiceMovePending = { url: url, values: values, target: targetID ? '#' + targetID : '' };
        modal.querySelectorAll('input[name="invoice_move_scope"]').forEach(function (input) {
            input.checked = input.value === 'single';
        });
        setInvoiceMoveScopeLabel(label || '');
        modal.classList.remove('hidden');
        modal.classList.add('flex');
        if (typeof window.overlayDidOpen === 'function') window.overlayDidOpen('invoice-move-scope');
        focusDialog(modal, 'input[name="invoice_move_scope"]:checked');
    };

    window.openInvoiceMoveScopeFromButton = function (event) {
        var button = event && event.target && event.target.closest
            ? event.target.closest('[data-invoice-move-url]')
            : null;
        if (!button) return;
        var values = parseInvoiceMoveValues(button.getAttribute('data-invoice-move-values'));
        if (!values) return;
        var row = button.closest('.invoice-transaction-row');
        window.openInvoiceMoveScope(
            button.getAttribute('data-invoice-move-url'),
            values,
            button.getAttribute('data-invoice-move-label'),
            row ? row.id : ''
        );
    };

    window.openInvoiceMoveScopeFromRow = function (row) {
        if (!row) return;
        var values = parseInvoiceMoveValues(row.dataset.swipeRightVals);
        if (!values) return;
        window.openInvoiceMoveScope(
            row.dataset.swipeRightUrl,
            values,
            row.dataset.installmentLabel,
            row.id
        );
    };

    window.cancelInvoiceMoveScope = function () {
        invoiceMovePending = null;
        hideInvoiceMoveScopeModal();
    };

    window.submitInvoiceMoveScope = function () {
        if (!invoiceMovePending) return;
        var modal = document.getElementById('invoice-move-scope-modal');
        var selected = modal ? modal.querySelector('input[name="invoice_move_scope"]:checked') : null;
        var scope = selected && selected.value === 'future' ? 'future' : 'single';
        var pending = invoiceMovePending;
        invoiceMovePending = null;
        hideInvoiceMoveScopeModal();
        if (!window.htmx || typeof window.htmx.ajax !== 'function') return;
        var values = Object.assign({}, pending.values, { move_scope: scope });
        var options = { swap: 'none', values: values };
        if (pending.target) options.target = pending.target;
        window.htmx.ajax('POST', pending.url, options);
    };

    // --- ESC key handler (registered once globally) ---

    if (!window._faturasEscBound) {
        window._faturasEscBound = true;
        document.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape') return;
            var partialModal = document.getElementById('invoice-partial-payment-modal');
            if (partialModal && !partialModal.classList.contains('hidden')) {
                e.stopImmediatePropagation();
                window.closePartialPaymentModal();
                return;
            }
            var settleModal = document.getElementById('invoice-settle-payment-modal');
            if (settleModal && !settleModal.classList.contains('hidden')) {
                e.stopImmediatePropagation();
                window.closeSettlePaymentModal();
                return;
            }
        });
    }

    // --- Settle modal helpers ---

    function updateSettleSummary(selectEl, balanceEl) {
        if (!selectEl || !balanceEl) return;
        var option = selectEl.options[selectEl.selectedIndex];
        balanceEl.textContent = option ? option.getAttribute('data-balance-after') || '-' : '-';
    }

    // --- Payment modals binding (idempotent, HTMX-safe) ---

    function bindPaymentModals() {
        reconcilePaidInvoicePendingOperation();
        var settleModal = document.getElementById('invoice-settle-payment-modal');
        var partialModal = document.getElementById('invoice-partial-payment-modal');

        if (!settleModal && !partialModal) return; // page without payment actions

        // Settle modal
        if (settleModal) {
            if (!settleModal.dataset.faturasFocusBound) {
                settleModal.dataset.faturasFocusBound = '1';
                settleModal.addEventListener('keydown', trapDialogFocus);
            }
            var settleSelect = settleModal.querySelector('[data-settle-payment-account]');
            var settleBalanceAfter = settleModal.querySelector('[data-settle-balance-after]');

            if (settleSelect && !settleSelect.dataset.faturasSettleBound) {
                settleSelect.dataset.faturasSettleBound = '1';
                settleSelect.addEventListener('change', function () {
                    updateSettleSummary(settleSelect, settleBalanceAfter);
                });
            }
            if (settleSelect && settleBalanceAfter) {
                updateSettleSummary(settleSelect, settleBalanceAfter);
            }

            var settleButton = document.querySelector('[data-open-settle-payment]');
            if (settleButton && !settleButton.dataset.faturasSettleBtnBound) {
                settleButton.dataset.faturasSettleBtnBound = '1';
                settleButton.addEventListener('click', function () {
                    var sel = settleModal.querySelector('[data-settle-payment-account]');
                    var bal = settleModal.querySelector('[data-settle-balance-after]');
                    if (!sel || !sel.value) return;
                    if (sel && bal) updateSettleSummary(sel, bal);
                    settleReturnFocus = document.activeElement;
                    settleModal.classList.remove('hidden');
                    settleModal.classList.add('flex');
                    if (typeof window.overlayDidOpen === 'function') window.overlayDidOpen('settle-payment');
                    focusDialog(settleModal, '[data-settle-payment-account]');
                });
            }
        }

        // Partial payment modal
        if (partialModal) {
            if (!partialModal.dataset.faturasFocusBound) {
                partialModal.dataset.faturasFocusBound = '1';
                partialModal.addEventListener('keydown', trapDialogFocus);
            }
            var input = partialModal.querySelector('[data-partial-payment-amount]');
            var output = partialModal.querySelector('[data-partial-payment-remaining]');
            var form = input ? input.closest('form') : null;

            if (input && output && !input.dataset.faturasPartialBound) {
                input.dataset.faturasPartialBound = '1';
                input.addEventListener('input', function () {
                    input.dataset.partialTouched = '1';
                    setTimeout(function () {
                        updatePartialPaymentSummary(partialModal, input, output);
                    }, 0);
                });
            }
            if (form && input && output && !form.dataset.faturasPartialBound) {
                form.dataset.faturasPartialBound = '1';
                form.addEventListener('submit', function (e) {
                    input.dataset.partialTouched = '1';
                    updatePartialPaymentSummary(partialModal, input, output);
                    if (typeof form.checkValidity === 'function' && !form.checkValidity()) {
                        e.preventDefault();
                        e.stopPropagation();
                        if (typeof input.reportValidity === 'function') input.reportValidity();
                    }
                });
            }
            if (form && input && output && !form.dataset.faturasInvalidBound) {
                form.dataset.faturasInvalidBound = '1';
                // Native constraint validation blocks the submit event; reflect the
                // same message inline without changing the validation rules.
                form.addEventListener('invalid', function () {
                    input.dataset.partialTouched = '1';
                    updatePartialPaymentSummary(partialModal, input, output);
                }, true);
            }
            var resetButton = partialModal.querySelector('[data-partial-payment-reset]');
            if (resetButton && !resetButton.dataset.faturasPartialResetBound) {
                resetButton.dataset.faturasPartialResetBound = '1';
                resetButton.addEventListener('click', function () {
                    resetPartialOperation(partialModal);
                });
            }
            if (input && output) {
                updatePartialPaymentSummary(partialModal, input, output);
            }
            syncPartialModalIdentity(partialModal);
        }
    }

    // --- Initialization ---

    function init() {
        // Payment modals (may need re-binding after HTMX swaps)
        bindPaymentModals();
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', init);
    } else {
        init();
    }

    // Re-bind payment modals after HTMX swaps that include faturas content
    document.body.addEventListener('htmx:afterSwap', function (e) {
        var target = e.detail && e.detail.target;
        if (!target) return;
        // The swap target is #main-content for full-page swaps, #faturas-content for
        // OOB swaps, or #faturas-index-detail when the hub loads another card.
        if (target.id === 'main-content' || target.id === 'faturas-content' || target.id === 'faturas-index-detail' || target.id === 'faturas-index-state' ||
            target.closest('#faturas-content') || target.closest('#faturas-index-detail')) {
            // Use setTimeout to let Lucide icons and DOM settle before binding
            setTimeout(bindPaymentModals, 10);
        }
    });

    // OOB replacements emit their own lifecycle event. Invoice mutations replace
    // #invoice-summary, including the payment buttons and modals, so direct
    // listeners from the previous fragment must be rebound after that swap.
    document.body.addEventListener('htmx:oobAfterSwap', function (e) {
        var target = (e.detail && e.detail.target) || e.target;
        if (!target) return;
        if (target.id === 'invoice-summary' || target.querySelector('#invoice-summary')) {
            setTimeout(bindPaymentModals, 10);
        }
    });
})();
