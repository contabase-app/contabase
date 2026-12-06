const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

// Minimal DOM double for the account drawer/menu interactions. The module is
// intentionally event-driven, so the test captures the registered listeners
// and dispatches realistic event targets without a browser.
function setup() {
    const listeners = new Map();
    const bodyListeners = new Map();
    const menu = { open: true, contains: () => false, removeAttribute(name) { if (name === 'open') this.open = false; } };
    const field = { focused: false, focus() { this.focused = true; } };
    const dialog = {
        open: false,
        showModal() { this.open = true; },
        close() { this.open = false; },
        closest() { return null; },
        getBoundingClientRect() { return { left: 0, top: 0, right: 500, bottom: 500 }; },
        querySelector(selector) {
            if (selector === '[data-account-drawer-body]') return body;
            if (selector === '[data-account-drawer-title]') return title;
            return null;
        },
    };
    const title = { textContent: '' };
    const body = {
        innerHTML: '<div id="createAccountType"></div>',
        contains(node) { return node === field; },
        querySelector(selector) {
            if (selector === '#createAccountType') return {};
            if (selector === 'input:not([type="hidden"]), select, textarea') return field;
            return null;
        },
    };
    const document = {
        body: { addEventListener(name, fn) { if (!bodyListeners.has(name)) bodyListeners.set(name, []); bodyListeners.get(name).push(fn); } },
        addEventListener(name, fn) { if (!listeners.has(name)) listeners.set(name, []); listeners.get(name).push(fn); },
        querySelector(selector) { return selector === '[data-account-drawer]' ? dialog : null; },
        querySelectorAll(selector) { return selector === 'details[data-config-row-menu][open]' ? [menu] : []; },
    };
    const htmx = { calls: [], ajax(method, url, options) { this.calls.push({ method, url, options }); } };
    const lucide = { calls: 0, createIcons() { this.calls += 1; } };
    const window = { htmx, lucide };
    vm.runInNewContext(fs.readFileSync(require.resolve('./configuracoes-contas.js'), 'utf8'), { window, document });

    function click(target) {
        for (const fn of listeners.get('click') || []) fn({ target, clientX: 10, clientY: 10, preventDefault() {} });
    }
    function clickRaw(event) {
        for (const fn of listeners.get('click') || []) fn(event);
    }
    function keydown(key) {
        for (const fn of listeners.get('keydown') || []) fn({ key });
    }
    function afterSwap(target) {
        for (const fn of bodyListeners.get('htmx:afterSwap') || []) fn({ target });
    }
    return { dialog, body, title, menu, field, htmx, lucide, click, clickRaw, keydown, afterSwap, listeners, bodyListeners };
}

function target(map) {
    return { closest(selector) { return map[selector] || null; } };
}

test('create and edit open the account drawer and wire HTMX', () => {
    const r = setup();
    const opener = { dataset: {} };
    r.click(target({ '[data-account-drawer-open]': opener }));
    assert.equal(r.dialog.open, true);
    assert.equal(r.title.textContent, 'Nova conta');

    const edit = { dataset: { accountEditUrl: '/configuracoes/contas/acc-1/editar', accountEditTitle: 'Editar Banco' } };
    r.click(target({ '[data-account-edit-url]': edit }));
    assert.equal(r.title.textContent, 'Editar Banco');
    assert.equal(r.body.innerHTML, '<p class="cb-v2-help">Carregando…</p>');
    assert.equal(r.htmx.calls.length, 1);
    assert.deepEqual({ method: r.htmx.calls[0].method, url: r.htmx.calls[0].url, swap: r.htmx.calls[0].options.swap }, { method: 'GET', url: edit.dataset.accountEditUrl, swap: 'innerHTML' });
});

test('close, outside click, Escape and afterSwap keep focus and menus correct', () => {
    const r = setup();
    r.click(target({ '[data-account-drawer-close]': {} }));
    assert.equal(r.dialog.open, false);

    r.menu.open = true;
    r.click(target({}));
    assert.equal(r.menu.open, false, 'click outside closes the open row menu');

    r.menu.open = true;
    r.keydown('Escape');
    assert.equal(r.menu.open, false, 'Escape closes the open row menu');

    r.afterSwap(r.body);
    assert.equal(r.field.focused, true, 'afterSwap focuses the first field');
    assert.equal(r.lucide.calls, 1, 'afterSwap refreshes icons');
});

test('backdrop click outside the dialog closes it, inside does not', () => {
    const r = setup();
    r.dialog.open = true;
    r.clickRaw({ target: r.dialog, clientX: 600, clientY: 600 });
    assert.equal(r.dialog.open, false);
    r.dialog.open = true;
    r.clickRaw({ target: r.dialog, clientX: 100, clientY: 100 });
    assert.equal(r.dialog.open, true);
});
