const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const PREFIX = 'contabase:invoice-payment:v1';
const STORAGE_KEY = PREFIX + ':ws-1:user-1:invoice-1:invoice_partial_payment';

function settle() {
    return new Promise(function (resolve) {
        setImmediate(function () {
            setImmediate(resolve);
        });
    });
}

function createStorage(options = {}) {
    const map = new Map();
    const unavailable = options.unavailable === true;
    return {
        map,
        getItem(key) {
            if (unavailable) throw new Error('storage unavailable');
            return map.has(key) ? map.get(key) : null;
        },
        setItem(key, value) {
            if (unavailable) throw new Error('storage unavailable');
            map.set(key, String(value));
        },
        removeItem(key) {
            if (unavailable) throw new Error('storage unavailable');
            map.delete(key);
        },
    };
}

function createLocks() {
    const queues = new Map();
    const state = {
        requests: 0,
        active: 0,
        names: [],
    };
    return {
        state,
        request(name, options, callback) {
            state.requests++;
            state.names.push(name);
            const previous = queues.get(name) || Promise.resolve();
            const run = previous.then(function () {
                state.active++;
                return Promise.resolve().then(callback).then(function (result) {
                    state.active--;
                    return result;
                }, function (error) {
                    state.active--;
                    throw error;
                });
            });
            const tail = run.then(function () {}, function () {});
            queues.set(name, tail);
            tail.then(function () {
                if (queues.get(name) === tail) queues.delete(name);
            });
            return run;
        },
    };
}

function armedGate(baseLocks) {
    let armed = false;
    let used = false;
    let release = null;
    let gate = null;
    return {
        locks: {
            request(name, options, callback) {
                if (!armed) return baseLocks.request(name, options, callback);
                if (used) return baseLocks.request(name, options, callback);
                used = true;
                return baseLocks.request(name, options, function () {
                    return gate.then(function () {
                        return callback();
                    });
                });
            },
        },
        arm() {
            armed = true;
            used = false;
            gate = new Promise(function (resolve) { release = resolve; });
        },
        release() {
            if (release) release();
        },
    };
}

function createElement(attributes = {}) {
    const listeners = new Map();
    return {
        attrs: Object.assign({}, attributes),
        dataset: {},
        hidden: false,
        value: '',
        textContent: '',
        responseText: '',
        classList: {
            add() {},
            remove() {},
            toggle() {},
            contains() { return false; },
        },
        addEventListener(name, fn) {
            if (!listeners.has(name)) listeners.set(name, []);
            listeners.get(name).push(fn);
        },
        listeners(name) {
            return listeners.get(name) || [];
        },
        getAttribute(name) {
            return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null;
        },
        setAttribute(name, value) {
            this.attrs[name] = String(value);
        },
        removeAttribute(name) {
            delete this.attrs[name];
        },
        focus() {},
        setCustomValidity() {},
        checkValidity() { return true; },
        reportValidity() { return true; },
    };
}

function makeXhr() {
    return {
        status: 0,
        headers: {},
        responseURL: 'http://localhost/cartoes/faturas/pagar',
        getResponseHeader(name) {
            return Object.prototype.hasOwnProperty.call(this.headers, name) ? this.headers[name] : null;
        },
    };
}

function createHarness(options = {}) {
    const storage = options.storage || createStorage();
    const locks = options.locks || createLocks();
    const noLocks = options.noLocks === true;
    const scope = Object.assign({
        workspace: 'ws-1',
        actor: 'user-1',
        invoice: 'invoice-1',
        operation: 'invoice_partial_payment',
        requiresKey: true,
        serverToken: '11111111-1111-4111-8111-111111111111',
    }, options);
    const bodyListeners = new Map();
    const documentListeners = new Map();
    const requests = [];

    const modal = createElement({
        id: 'invoice-partial-payment-modal',
        'data-pending-cents': '500000',
        'data-partial-payment-workspace': scope.workspace,
        'data-partial-payment-actor': scope.actor,
        'data-partial-payment-invoice': scope.invoice,
        'data-partial-payment-operation': scope.operation,
        'data-partial-payment-requires-key': scope.requiresKey ? 'true' : 'false',
    });
    modal.isConnected = true;

    const form = createElement({ id: 'partial-form' });
    const input = createElement({ name: 'request_id', type: 'hidden' });
    input.value = scope.serverToken;
    const invoiceInput = createElement({ name: 'invoice_id', type: 'hidden' });
    invoiceInput.value = scope.invoice;
    const amount = createElement({ name: 'payment_amount' });
    amount.value = '1000,00';
    const output = createElement({ 'data-partial-payment-remaining': '' });
    const error = createElement({ 'data-partial-payment-error': '' });
    error.hidden = true;
    const notice = createElement({ 'data-partial-payment-pending-notice': '' });
    notice.hidden = true;
    const reset = createElement({ 'data-partial-payment-reset': '' });
    reset.hidden = true;
    const submit = createElement({ type: 'submit' });

    input.closest = (selector) => (selector === 'form' ? form : null);
    amount.closest = (selector) => (selector === 'form' ? form : null);
    form.closest = (selector) => (selector === '#invoice-partial-payment-modal' ? modal : null);
    form.querySelector = (selector) => {
        if (selector === 'input[name="request_id"]') return input;
        if (selector === 'input[name="invoice_id"]') return invoiceInput;
        if (selector === 'button[type="submit"]') return submit;
        return null;
    };
    modal.querySelector = (selector) => {
        if (selector === '[data-partial-payment-form]' || selector === 'form') return form;
        if (selector === '[data-partial-payment-amount]') return amount;
        if (selector === '[data-partial-payment-remaining]') return output;
        if (selector === '[data-partial-payment-error]') return error;
        if (selector === '[data-partial-payment-pending-notice]') return notice;
        if (selector === '[data-partial-payment-reset]') return reset;
        return null;
    };

    const body = {
        addEventListener(name, fn) {
            if (!bodyListeners.has(name)) bodyListeners.set(name, []);
            bodyListeners.get(name).push(fn);
        },
    };
    const document = {
        readyState: 'complete',
        body,
        activeElement: null,
        addEventListener(name, fn) {
            if (!documentListeners.has(name)) documentListeners.set(name, []);
            documentListeners.get(name).push(fn);
        },
        getElementById(id) {
            return id === 'invoice-partial-payment-modal' ? modal : null;
        },
        querySelector(selector) {
            if (selector === '[data-invoice-payment-status]') return scope.invoiceSummary || null;
            return null;
        },
        querySelectorAll() { return []; },
    };
    const navigator = noLocks ? {} : { locks: locks };
    const window = {
        localStorage: storage,
        navigator: navigator,
        location: { href: 'http://localhost/faturas' },
        setTimeout(fn) { fn(); return 1; },
        addEventListener() {},
        _faturasEscBound: false,
    };

    function emitBody(name, detail) {
        const event = {
            detail,
            prevented: false,
            stopped: false,
            preventDefault() { this.prevented = true; },
            stopImmediatePropagation() { this.stopped = true; },
        };
        for (const fn of bodyListeners.get(name) || []) fn(event);
        return event;
    }

    function emitDocument(name, target) {
        const event = {
            target,
            prevented: false,
            stopped: false,
            preventDefault() { this.prevented = true; },
            stopImmediatePropagation() { this.stopped = true; },
        };
        for (const fn of documentListeners.get(name) || []) fn(event);
        return event;
    }

    function simulateHtmxFormSubmit(targetForm) {
        const parameters = {};
        const configEvent = emitBody('htmx:configRequest', {
            elt: targetForm,
            path: '/cartoes/faturas/pagar',
            parameters,
        });
        if (configEvent.prevented) return null;
        const xhr = makeXhr();
        const beforeEvent = emitBody('htmx:beforeRequest', { elt: targetForm, xhr });
        if (beforeEvent.prevented) return null;
        const request = { xhr, parameters, requestId: parameters.request_id };
        requests.push(request);
        return request;
    }

    function dispatchSubmit(targetForm) {
        const event = {
            target: targetForm,
            prevented: false,
            stopped: false,
            preventDefault() { this.prevented = true; },
            stopImmediatePropagation() { this.stopped = true; },
        };
        for (const fn of documentListeners.get('submit') || []) {
            fn(event);
            if (event.stopped) break;
        }
        if (!event.prevented && !event.stopped) {
            simulateHtmxFormSubmit(targetForm);
        }
        return event;
    }

    form.requestSubmit = function () {
        return dispatchSubmit(form);
    };
    form.dispatchEvent = function (event) {
        return dispatchSubmit(form);
    };

    const context = vm.createContext({
        window,
        document,
        navigator,
        localStorage: storage,
        console,
        setTimeout: window.setTimeout,
        Uint8Array,
        Math,
        Date,
        JSON,
        URL,
        Event: function (name, opts) { return { type: name, opts }; },
        encodeURIComponent,
    });
    vm.runInContext(fs.readFileSync(require.resolve('./faturas.js'), 'utf8'), context);

    function open() {
        window.openPartialPaymentModal();
    }

    function start(opts = {}) {
        open();
        if (opts.amount !== undefined) amount.value = opts.amount;
        return form.requestSubmit();
    }

    function takeRequest() {
        return requests.length ? requests.shift() : null;
    }

    async function startAndTake(opts = {}) {
        start(opts);
        await settle();
        return takeRequest();
    }

    async function respond(request, status, result, opts = {}) {
        request.xhr.status = status;
        request.xhr.headers = {};
        if (result) request.xhr.headers['X-Contabase-Payment-Result'] = result;
        if (opts.headers) Object.assign(request.xhr.headers, opts.headers);
        if (opts.responseURL !== undefined) request.xhr.responseURL = opts.responseURL;
        if (opts.responseText !== undefined) request.xhr.responseText = opts.responseText;
        const eventName = opts.eventName || 'htmx:afterRequest';
        emitBody(eventName, {
            xhr: request.xhr,
            successful: opts.successful === true || (status >= 200 && status < 300),
        });
        await settle();
    }

    async function emitTransportFailure(request, eventName = 'htmx:timeout', status = 0) {
        request.xhr.status = status;
        emitBody(eventName, { xhr: request.xhr });
        await settle();
    }

    async function clickReset() {
        for (const fn of reset.listeners('click')) fn();
        await settle();
    }

    function close() {
        window.closePartialPaymentModal();
    }

    return {
        window,
        document,
        storage,
        locks,
        modal,
        form,
        input,
        amount,
        output,
        error,
        notice,
        reset,
        requests,
        emitBody,
        emitDocument,
        open,
        close,
        start,
        takeRequest,
        startAndTake,
        respond,
        emitTransportFailure,
        clickReset,
        requestSubmit() { return form.requestSubmit(); },
    };
}

function pendingEntries(storage) {
    return Array.from(storage.map.entries()).filter(([key]) => key.startsWith(PREFIX + ':') && !key.includes(':lock:'));
}

async function createReadyHarness(options) {
    const harness = createHarness(options);
    await settle();
    return harness;
}

test('P2-02a: transport success without explicit financial confirmation preserves the pending identity', async () => {
    const cases = [
        { name: 'HTTP 200 without header', status: 200, result: '', opts: { successful: true } },
        { name: 'HTTP 204 without header', status: 204, result: '', opts: { successful: true } },
        { name: 'HTTP 200 login HTML', status: 200, result: '', opts: { successful: true, responseURL: 'http://localhost/login', responseText: '<form>login</form>' } },
        { name: 'HTTP 200 unexpected HTML', status: 200, result: '', opts: { successful: true, responseURL: 'http://localhost/cartoes/faturas/pagar', responseText: '<html>unexpected</html>' } },
        { name: 'HTMX successful without header', status: 200, result: '', opts: { successful: true } },
        { name: 'confirmed header from wrong endpoint', status: 200, result: 'confirmed', opts: { responseURL: 'http://localhost/login' } },
    ];
    for (const tc of cases) {
        await test(tc.name, async () => {
            const ui = await createReadyHarness();
            const request = await ui.startAndTake();
            assert.ok(request, 'request should be sent after coordinated claim');
            await ui.respond(request, tc.status, tc.result, tc.opts);
            const entries = pendingEntries(ui.storage);
            assert.equal(entries.length, 1, 'pending identity must remain after non-confirmed transport result');
            assert.equal(JSON.parse(entries[0][1]).requestId, request.requestId);
            assert.equal(ui.input.value, request.requestId);
            assert.equal(ui.notice.hidden, false);
            assert.match(ui.notice.textContent, /precisa ser confirmado/);
        });
    }
});

test('explicit confirmed result from the expected endpoint closes the operation and allows a new intent', async () => {
    const storage = createStorage();
    const ui = await createReadyHarness({ storage });
    const first = await ui.startAndTake();
    assert.ok(first);
    await ui.respond(first, 200, 'confirmed');
    assert.equal(pendingEntries(storage).length, 0);
    assert.notEqual(ui.input.value, first.requestId);

    const second = await ui.startAndTake();
    assert.ok(second);
    assert.notEqual(second.requestId, first.requestId);
    assert.equal(pendingEntries(storage).length, 1);
    assert.equal(JSON.parse(pendingEntries(storage)[0][1]).requestId, second.requestId);
});

test('timeout and network failure preserve the identity and reload reuses it; new intent gets a new identity', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const first = await createReadyHarness({ storage, locks, serverToken: '11111111-1111-4111-8111-111111111111' });
    const sent = await first.startAndTake();
    assert.ok(sent);
    assert.equal(sent.requestId, '11111111-1111-4111-8111-111111111111');
    await first.emitTransportFailure(sent, 'htmx:timeout');
    let entries = pendingEntries(storage);
    assert.equal(entries.length, 1);
    assert.equal(JSON.parse(entries[0][1]).status, 'unknown');
    assert.equal(first.notice.hidden, false);

    // Reload renders a new server token, but the stored pending identity wins.
    const reloaded = await createReadyHarness({ storage, locks, serverToken: '22222222-2222-4222-8222-222222222222' });
    assert.equal(reloaded.input.value, '11111111-1111-4111-8111-111111111111');
    assert.equal(reloaded.notice.hidden, false);
    const retry = await reloaded.startAndTake();
    assert.ok(retry);
    assert.equal(retry.requestId, sent.requestId);
    await reloaded.respond(retry, 200, 'confirmed');
    assert.equal(pendingEntries(storage).length, 0);
    assert.notEqual(reloaded.input.value, sent.requestId);

    const next = await reloaded.startAndTake();
    assert.ok(next);
    assert.notEqual(next.requestId, sent.requestId);
    assert.equal(pendingEntries(storage).length, 1);
});

test('priority reload scenario: lost response keeps R$ 1.000 operation replay-safe and allows a later new intent', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const ui = await createReadyHarness({ storage, locks, serverToken: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa' });
    ui.amount.value = '1000,00';
    const sent = await ui.startAndTake({ amount: '1000,00' });
    assert.ok(sent);
    // Server confirmed the operation, but the success response was lost.
    await ui.emitTransportFailure(sent, 'htmx:abort');
    const reloaded = await createReadyHarness({ storage, locks, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
    const retry = await reloaded.startAndTake({ amount: '1000,00' });
    assert.ok(retry);
    assert.equal(retry.requestId, sent.requestId, 'reload retry must reuse original identity');
    await reloaded.respond(retry, 200, 'confirmed');
    assert.equal(pendingEntries(storage).length, 0);
    const fresh = await reloaded.startAndTake({ amount: '1000,00' });
    assert.ok(fresh);
    assert.notEqual(fresh.requestId, sent.requestId);
    assert.equal(pendingEntries(storage).length, 1);
});

test('deterministic rejection clears a fresh intent but never abandons a prior unknown operation', async () => {
    const storage = createStorage();
    const ui = await createReadyHarness({ storage });
    const first = await ui.startAndTake();
    assert.ok(first);
    await ui.respond(first, 422, 'rejected');
    assert.equal(pendingEntries(storage).length, 0);
    assert.notEqual(ui.input.value, first.requestId);

    const second = await ui.startAndTake();
    assert.ok(second);
    assert.notEqual(second.requestId, first.requestId);
    await ui.emitTransportFailure(second, 'htmx:timeout');
    assert.equal(JSON.parse(pendingEntries(storage)[0][1]).status, 'unknown');
    const retry = await ui.startAndTake();
    assert.ok(retry);
    assert.equal(retry.requestId, second.requestId);
    await ui.respond(retry, 422, 'rejected');
    assert.equal(pendingEntries(storage).length, 1);
    assert.equal(JSON.parse(pendingEntries(storage)[0][1]).status, 'unknown');
    assert.equal(ui.input.value, second.requestId);
});

test('conflicts keep the identity and require an explicit new-payment decision without reload', async () => {
    for (const tc of [
        { status: 409, result: 'conflict_payload', message: /dados diferentes/ },
        { status: 409, result: 'conflict_reversed', message: /revertido/ },
        { status: 409, result: 'conflict_state', message: /mudou desde o envio/ },
        { status: 409, result: '', message: /mudou desde o envio/ },
    ]) {
        await test(`conflict ${tc.result || 'generic'}`, async () => {
            const storage = createStorage();
            const locks = createLocks();
            const ui = await createReadyHarness({ storage, locks });
            const sent = await ui.startAndTake();
            assert.ok(sent);
            const beforeConflict = locks.state.requests;
            await ui.respond(sent, tc.status, tc.result);
            assert.ok(locks.state.requests > beforeConflict, 'conflict mutation must acquire the lock');
            assert.equal(pendingEntries(storage).length, 1);
            assert.equal(ui.input.value, sent.requestId);
            assert.equal(ui.reset.hidden, false);
            assert.match(ui.notice.textContent, tc.message);

            const blocked = await ui.startAndTake();
            assert.equal(blocked, null);
            assert.equal(pendingEntries(storage).length, 1);
            assert.equal(ui.input.value, sent.requestId);

            const beforeReset = locks.state.requests;
            await ui.clickReset();
            assert.ok(locks.state.requests > beforeReset, 'reset mutation must acquire the lock');
            assert.equal(pendingEntries(storage).length, 0);
            assert.equal(ui.reset.hidden, true);
            assert.notEqual(ui.input.value, sent.requestId);
            const next = await ui.startAndTake();
            assert.ok(next);
            assert.notEqual(next.requestId, sent.requestId);
        });
    }
});

test('Scenario A: concurrent tab claims are serialized by Web Locks and share one identity', async () => {
    const storage = createStorage();
    const baseLocks = createLocks();
    const gate = armedGate(baseLocks);
    const tabA = await createReadyHarness({ storage, locks: gate.locks, serverToken: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa' });
    const tabB = await createReadyHarness({ storage, locks: gate.locks, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
    tabA.open();
    tabB.open();
    await settle();

    gate.arm();
    tabA.requestSubmit();
    tabB.requestSubmit();
    await settle();
    assert.equal(tabA.requests.length, 0, 'no request may be sent before coordinated claim completes');
    assert.equal(tabB.requests.length, 0, 'no request may be sent before coordinated claim completes');
    assert.equal(pendingEntries(storage).length, 0, 'no identity may be written before the locked claim runs');

    gate.release();
    await settle();
    await settle();
    assert.equal(baseLocks.state.active, 0, 'claim lock must be released before network requests');
    const reqA = tabA.takeRequest();
    const reqB = tabB.takeRequest();
    assert.ok(reqA);
    assert.ok(reqB);
    assert.equal(reqA.requestId, 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    assert.equal(reqB.requestId, reqA.requestId);
    const entries = pendingEntries(storage);
    assert.equal(entries.length, 1);
    assert.equal(JSON.parse(entries[0][1]).requestId, reqA.requestId);
    assert.ok(baseLocks.state.names.some((name) => name === PREFIX + ':lock:' + STORAGE_KEY));
});

test('pending identities remain segregated by workspace, actor, invoice and operation type', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const a = await createReadyHarness({ storage, locks, serverToken: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa' });
    const sentA = await a.startAndTake();
    assert.ok(sentA);

    for (const scope of [
        { workspace: 'ws-2', actor: 'user-1', invoice: 'invoice-1' },
        { workspace: 'ws-1', actor: 'user-2', invoice: 'invoice-1' },
        { workspace: 'ws-1', actor: 'user-1', invoice: 'invoice-2' },
        { workspace: 'ws-1', actor: 'user-1', invoice: 'invoice-1', operation: 'other_operation' },
    ]) {
        const other = await createReadyHarness({ storage, locks, ...scope, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
        assert.equal(other.input.value, 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
        const sent = await other.startAndTake();
        assert.ok(sent);
        assert.equal(sent.requestId, 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
        assert.equal(JSON.parse(pendingEntries(storage).find(([key]) => key.includes(':ws-1:user-1:invoice-1:invoice_partial_payment'))[1]).requestId, sentA.requestId);
    }
    assert.equal(pendingEntries(storage).length, 5);
});

test('sequential multiple tabs adopt the existing pending identity instead of overwriting it', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const tabA = await createReadyHarness({ storage, locks, serverToken: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa' });
    const tabB = await createReadyHarness({ storage, locks, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
    const sentA = await tabA.startAndTake();
    assert.ok(sentA);
    const sentB = await tabB.startAndTake();
    assert.ok(sentB);
    assert.equal(sentB.requestId, sentA.requestId);
    assert.equal(tabB.input.value, sentA.requestId);
    assert.equal(pendingEntries(storage).length, 1);
});

async function prepareDelayedResponseFixture() {
    const storage = createStorage();
    const locks = createLocks();
    const tabA = await createReadyHarness({ storage, locks, serverToken: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa' });
    const tabB = await createReadyHarness({ storage, locks, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
    const reqA = await tabA.startAndTake();
    assert.ok(reqA);
    const reqA2 = await tabB.startAndTake();
    assert.ok(reqA2);
    assert.equal(reqA2.requestId, reqA.requestId);
    // Tab B receives explicit confirmation for operation A and starts B.
    await tabB.respond(reqA2, 200, 'confirmed');
    assert.equal(pendingEntries(storage).length, 0);
    const reqB = await tabB.startAndTake();
    assert.ok(reqB);
    assert.notEqual(reqB.requestId, reqA.requestId);
    assert.equal(JSON.parse(pendingEntries(storage)[0][1]).requestId, reqB.requestId);
    const inputBefore = tabB.input.value;
    assert.equal(inputBefore, reqB.requestId);
    return { storage, tabA, tabB, reqA, reqB, inputBefore };
}

test('Scenario B: delayed success response from operation A cannot clear operation B', async () => {
    const fixture = await prepareDelayedResponseFixture();
    await fixture.tabA.respond(fixture.reqA, 200, 'confirmed');
    const entries = pendingEntries(fixture.storage);
    assert.equal(entries.length, 1);
    assert.equal(JSON.parse(entries[0][1]).requestId, fixture.reqB.requestId);
    assert.equal(JSON.parse(entries[0][1]).status, 'submitted');
    assert.equal(fixture.tabB.input.value, fixture.inputBefore);
    assert.equal(fixture.tabA.input.value, fixture.reqA.requestId);
});

test('Scenario C: delayed timeout, network error, 409 and indeterminate result from A cannot overwrite B', async () => {
    const cases = [
        { name: 'timeout', run: (tabA, reqA) => tabA.emitTransportFailure(reqA, 'htmx:timeout') },
        { name: 'network error', run: (tabA, reqA) => tabA.emitTransportFailure(reqA, 'htmx:sendError') },
        { name: 'HTTP 409', run: (tabA, reqA) => tabA.respond(reqA, 409, 'conflict_payload') },
        { name: 'indeterminate result', run: (tabA, reqA) => tabA.respond(reqA, 500, 'indeterminate') },
    ];
    for (const tc of cases) {
        await test(tc.name, async () => {
            const fixture = await prepareDelayedResponseFixture();
            await tc.run(fixture.tabA, fixture.reqA);
            const entries = pendingEntries(fixture.storage);
            assert.equal(entries.length, 1);
            assert.equal(JSON.parse(entries[0][1]).requestId, fixture.reqB.requestId);
            assert.equal(JSON.parse(entries[0][1]).status, 'submitted');
            assert.equal(fixture.tabB.input.value, fixture.inputBefore);
            assert.equal(fixture.tabA.input.value, fixture.reqA.requestId);
        });
    }
});

test('Scenario D: absence of Web Locks blocks USER partial payment while preserving ADMIN/MANAGER legacy flow', async () => {
    const storage = createStorage();
    const userUI = await createReadyHarness({ storage, noLocks: true });
    assert.equal(userUI.notice.hidden, false);
    assert.match(userUI.notice.textContent, /coordenação segura|armazenamento local/);
    const sent = await userUI.startAndTake();
    assert.equal(sent, null);
    assert.equal(userUI.requests.length, 0);
    assert.equal(pendingEntries(storage).length, 0);

    const direct = userUI.emitBody('htmx:configRequest', {
        elt: userUI.form,
        path: '/cartoes/faturas/pagar',
        parameters: {},
    });
    assert.equal(direct.prevented, true);
    await settle();
    assert.equal(userUI.requests.length, 0);

    const manager = await createReadyHarness({
        storage,
        noLocks: true,
        requiresKey: false,
        serverToken: 'dddddddd-dddd-4ddd-8ddd-dddddddddddd',
    });
    const managerSent = await manager.startAndTake();
    assert.ok(managerSent);
    assert.equal(managerSent.requestId, 'dddddddd-dddd-4ddd-8ddd-dddddddddddd');
    await manager.respond(managerSent, 200, 'confirmed');
    assert.equal(pendingEntries(storage).length, 0);

    // A protected pending identity already stored must not be silently replaced
    // when coordination is unavailable.
    const pendingStorage = createStorage();
    pendingStorage.map.set(STORAGE_KEY, JSON.stringify({
        requestId: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee',
        status: 'submitted',
        updatedAt: 1,
    }));
    const blockedManager = await createReadyHarness({
        storage: pendingStorage,
        noLocks: true,
        requiresKey: false,
        serverToken: 'ffffffff-ffff-4fff-8fff-ffffffffffff',
    });
    assert.equal(blockedManager.input.value, 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee');
    const blockedManagerRequest = await blockedManager.startAndTake();
    assert.equal(blockedManagerRequest, null);
    assert.equal(JSON.parse(pendingStorage.map.get(STORAGE_KEY)).requestId, 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee');
});

test('local storage unavailable fails closed for USER partial payments and preserves MANAGER compatibility', async () => {
    const unavailable = createStorage({ unavailable: true });
    const userUI = await createReadyHarness({ storage: unavailable, requiresKey: true });
    assert.equal(userUI.notice.hidden, false);
    assert.match(userUI.notice.textContent, /armazenamento local/);
    const blocked = await userUI.startAndTake();
    assert.equal(blocked, null);
    assert.equal(userUI.requests.length, 0);

    const direct = userUI.emitBody('htmx:configRequest', {
        elt: userUI.form,
        path: '/cartoes/faturas/pagar',
        parameters: {},
    });
    assert.equal(direct.prevented, true);
    await settle();
    assert.equal(userUI.requests.length, 0);

    const managerUI = await createReadyHarness({
        storage: unavailable,
        requiresKey: false,
        serverToken: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
    });
    const managerSent = await managerUI.startAndTake();
    assert.ok(managerSent);
    assert.equal(managerSent.requestId, 'cccccccc-cccc-4ccc-8ccc-cccccccccccc');
});

test('a reload that renders the invoice as PAID closes the pending operation using the coordinated lock', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const first = await createReadyHarness({ storage, locks });
    const sent = await first.startAndTake();
    assert.ok(sent);
    await first.respond(sent, 500, 'indeterminate');
    assert.equal(pendingEntries(storage).length, 1);

    const summary = createElement({
        'data-invoice-payment-workspace': 'ws-1',
        'data-invoice-payment-actor': 'user-1',
        'data-invoice-payment-invoice': 'invoice-1',
        'data-invoice-payment-status': 'PAID',
    });
    const beforeLocks = locks.state.requests;
    await createReadyHarness({ storage, locks, invoiceSummary: summary });
    assert.ok(locks.state.requests > beforeLocks);
    assert.equal(pendingEntries(storage).length, 0);

    const openSummary = createElement({
        'data-invoice-payment-workspace': 'ws-1',
        'data-invoice-payment-actor': 'user-1',
        'data-invoice-payment-invoice': 'invoice-1',
        'data-invoice-payment-status': 'OPEN',
    });
    const second = await createReadyHarness({ storage, locks, serverToken: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' });
    const pending = await second.startAndTake();
    assert.ok(pending);
    await second.emitTransportFailure(pending, 'htmx:timeout');
    await createReadyHarness({ storage, locks, invoiceSummary: openSummary, serverToken: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc' });
    assert.equal(pendingEntries(storage).length, 1);
});

test('Scenario F: HTMX integration waits for the claim, avoids duplicate submission and rebinds OOB/reopen identity', async () => {
    const storage = createStorage();
    const locks = createLocks();
    const ui = await createReadyHarness({ storage, locks });
    const beforeLocks = locks.state.requests;
    ui.form.requestSubmit();
    ui.form.requestSubmit(); // double submit while the asynchronous claim is pending
    assert.equal(ui.requests.length, 0, 'HTMX must not send before the claim finishes');
    await settle();
    assert.ok(locks.state.requests > beforeLocks);
    assert.equal(ui.requests.length, 1, 'double submit must produce one coordinated request');
    const sent = ui.takeRequest();
    assert.ok(sent);

    ui.close();
    await ui.emitTransportFailure(sent, 'htmx:timeout');
    const entries = pendingEntries(storage);
    assert.equal(entries.length, 1);
    assert.equal(JSON.parse(entries[0][1]).requestId, sent.requestId);

    ui.open();
    await settle();
    assert.equal(ui.input.value, sent.requestId);
    assert.equal(ui.notice.hidden, false);

    // Simulate an OOB re-render that delivered a fresh server token.
    ui.input.value = '99999999-9999-4999-8999-999999999999';
    const target = { id: 'invoice-summary', querySelector() { return null; } };
    ui.emitBody('htmx:oobAfterSwap', { target });
    await settle();
    assert.equal(ui.input.value, sent.requestId);
});
