const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function load(dom) {
    vm.runInNewContext(fs.readFileSync(require.resolve('./investment-create.js'), 'utf8'), { document: dom });
}

function click(dom, target) {
    for (const fn of dom.listeners.get('click') || []) fn({ target: withMatches(target), clientX: 0, clientY: 0 });
}

function change(dom, target) {
    for (const fn of dom.listeners.get('change') || []) fn({ target: withMatches(target) });
}

function withMatches(target) {
    return Object.assign({ matches: () => false }, target);
}

function makeDom(overrides = {}) {
    const listeners = new Map();
    const dom = {
        readyState: 'complete',
        listeners,
        addEventListener(name, fn) { if (!listeners.has(name)) listeners.set(name, []); listeners.get(name).push(fn); },
        querySelectorAll(selector) {
            if (overrides.querySelectorAll) {
                const value = overrides.querySelectorAll(selector);
                if (value) return value;
            }
            return [];
        },
        querySelector() { return null; },
        getElementById(id) { return overrides.getElementById ? overrides.getElementById(id) : null; },
    };
    return dom;
}

function allocationBlock(checked) {
    const checkbox = { checked };
    const fields = { hidden: true };
    const receivedField = { hidden: true };
    const received = { value: '', disabled: true, required: false };
    let block;
    block = {
        classes: new Set(),
        checkbox, fields, receivedField, received,
        classList: { toggle(name, on) { if (on) block.classes.add(name); else block.classes.delete(name); } },
        querySelector(selector) {
            if (selector === '[data-withdrawal-purchase]') return checkbox;
            if (selector === '.investment-withdrawal-allocation-fields') return fields;
            if (selector === '[data-withdrawal-received-field]') return receivedField;
            if (selector === '[data-withdrawal-received]') return received;
            return null;
        },
    };
    return block;
}

function withdrawalFixture() {
    const first = allocationBlock(false);
    const second = allocationBlock(false);
    const notes = {
        single: { hidden: true },
        multiple: { hidden: true },
        selection: { hidden: true },
    };
    const form = {
        matches: selector => selector === '[data-investment-withdrawal-form]',
        querySelectorAll(selector) {
            if (selector === '[data-withdrawal-purchase]:checked') return [first, second].filter(block => block.checkbox.checked);
            if (selector === '[data-withdrawal-allocation]') return [first, second];
            return [];
        },
        querySelector(selector) {
            if (selector === '[data-withdrawal-single-note]') return notes.single;
            if (selector === '[data-withdrawal-multiple-note]') return notes.multiple;
            if (selector === '[data-withdrawal-selection-note]') return notes.selection;
            return null;
        },
    };
    const dom = makeDom({ querySelectorAll: selector => selector === 'form[data-investment-withdrawal-form]' ? [form] : null });
    load(dom);
    const event = { target: { closest: selector => selector === 'form[data-investment-withdrawal-form]' ? form : null } };
    return { dom, form, first, second, notes, event };
}

test('withdrawal allocation: one selection clears the received field and shows the single note', () => {
    const f = withdrawalFixture();
    f.first.checkbox.checked = true;
    change(f.dom, f.event.target);
    assert.equal(f.first.fields.hidden, false);
    assert.equal(f.first.receivedField.hidden, true);
    assert.equal(f.first.received.disabled, true);
    assert.equal(f.first.received.required, false);
    assert.equal(f.first.received.value, '');
    assert.equal(f.notes.single.hidden, false);
    assert.equal(f.notes.multiple.hidden, true);
    assert.equal(f.notes.selection.hidden, true);
});

test('withdrawal allocation: two selections require an explicit received amount per application', () => {
    const f = withdrawalFixture();
    f.first.checkbox.checked = true;
    f.second.checkbox.checked = true;
    change(f.dom, f.event.target);
    for (const block of [f.first, f.second]) {
        assert.equal(block.fields.hidden, false);
        assert.equal(block.receivedField.hidden, false);
        assert.equal(block.received.disabled, false);
        assert.equal(block.received.required, true);
    }
    assert.equal(f.notes.single.hidden, true);
    assert.equal(f.notes.multiple.hidden, false);
    assert.equal(f.notes.selection.hidden, true);
});

test('withdrawal allocation: clearing all selections returns to the selection note', () => {
    const f = withdrawalFixture();
    f.first.checkbox.checked = true;
    f.first.checkbox.checked = false;
    change(f.dom, f.event.target);
    assert.equal(f.first.fields.hidden, true);
    assert.equal(f.first.received.disabled, true);
    assert.equal(f.notes.single.hidden, true);
    assert.equal(f.notes.multiple.hidden, true);
    assert.equal(f.notes.selection.hidden, false);
});

test('flash dismissal removes the temporary evaluation feedback', () => {
    const feedback = { removed: false, remove() { this.removed = true; } };
    const dismiss = { closest: selector => selector === '[data-investment-flash]' ? feedback : null };
    const dom = makeDom();
    load(dom);
    click(dom, { closest: selector => selector === '[data-investment-dismiss-flash]' ? dismiss : null });
    assert.equal(feedback.removed, true);
});

test('investment group toggle collapses and expands its body without losing aria state', () => {
    const body = { hidden: false };
    const toggle = {
        expanded: 'true',
        getAttribute(name) {
            if (name === 'aria-controls') return 'investment-group-body-1';
            if (name === 'aria-expanded') return this.expanded;
            return null;
        },
        setAttribute(name, value) { if (name === 'aria-expanded') this.expanded = value; },
    };
    const dom = makeDom({ getElementById: id => id === 'investment-group-body-1' ? body : null });
    load(dom);
    click(dom, { closest: selector => selector === '[data-investment-group-toggle]' ? toggle : null });
    assert.equal(toggle.expanded, 'false');
    assert.equal(body.hidden, true);
    click(dom, { closest: selector => selector === '[data-investment-group-toggle]' ? toggle : null });
    assert.equal(toggle.expanded, 'true');
    assert.equal(body.hidden, false);
});
