// Form Lancamento — extracted helpers, error handler, visual toggles, and contact combobox
// Phases D.5.3.2–D.5.3.5
// Registered once globally; survives HTMX swaps idempotently.

(function() {
    var ns = window.ContaBaseFormLancamento = window.ContaBaseFormLancamento || {};

    function findInRoot(root, selector) {
        if (!root || root === document) return document.querySelector(selector);
        if (root.matches && root.matches(selector)) return root;
        return root.querySelector ? root.querySelector(selector) : document.querySelector(selector);
    }

    function isCardOriginType(value) {
        var normalized = (value || '').toString().trim().toUpperCase();
        return normalized === 'CARTAO' || normalized === 'CARTÃO' || normalized === 'CREDIT_CARD';
    }

    // --- Pure monetary helpers ---

    ns.parseMoneyCents = function(value) {
        var digits = (value || '').toString().replace(/\D/g, '');
        if (!digits) return 0;
        var cents = parseInt(digits, 10);
        return Number.isFinite(cents) ? cents : 0;
    };

    // --- Form error handler (idempotent) ---

    if (!window.__lancamentoFormErrorHandlerRegistered) {
        window.__lancamentoFormErrorHandlerRegistered = true;

        window.__lancamentoFormErrorHandler = function(event) {
            var form = document.getElementById('lancamento-form');
            if (!form) return;

            document.querySelectorAll('.field-error').forEach(function(el) {
                el.classList.add('hidden');
                el.innerText = '';
            });
            document.querySelectorAll('.has-error').forEach(function(el) {
                el.classList.remove('!border-rose-500/50', '!bg-rose-500/10', 'has-error');
            });
            ['valor', 'descricaoLancamento', 'categoriaPicker', 'contato-input'].forEach(function(id) {
                var el = document.getElementById(id);
                if (el) el.removeAttribute('aria-invalid');
            });
            var categoryButton = document.querySelector('#categoriaPicker button');
            if (categoryButton) categoryButton.removeAttribute('aria-invalid');

            var field = event.detail && event.detail.field;
            var message = event.detail && event.detail.message;
            if (!field) return;

            var scrollBody = form.closest ? form.closest('[data-form-scroll]') : null;
            if (scrollBody) scrollBody.scrollTop = 0;

            var errEl = document.getElementById(field + '-error');
            if (errEl) {
                errEl.classList.remove('hidden');
                errEl.innerText = decodeURIComponent(message || '');
            }

            var inputEl = document.getElementById(field + '-input');
            if (inputEl) {
                inputEl.classList.add('has-error', '!border-rose-500/50', '!bg-rose-500/10');
                inputEl.setAttribute('aria-invalid', 'true');
            }
            var directInput = document.getElementById(field);
            if (directInput && directInput.tagName !== 'DIV') {
                directInput.setAttribute('aria-invalid', 'true');
            }
            if (field === 'categoria' && categoryButton) {
                categoryButton.setAttribute('aria-invalid', 'true');
            }
            var focusTarget = directInput && directInput.tagName !== 'DIV' ? directInput : (field === 'categoria' ? categoryButton : null);
            if (focusTarget && typeof focusTarget.focus === 'function') {
                window.setTimeout(function() {
                    focusTarget.focus({ preventScroll: true });
                }, 0);
            }
        };

        window.addEventListener('form-error', window.__lancamentoFormErrorHandler);
        window.addEventListener('formError', window.__lancamentoFormErrorHandler);
    }

    // --- Visual toggles (Phase D.5.3.3) ---

    function toggleAdditionalDetails(body, toggle, icon, forceOpen) {
        if (!body) return;
        var open = typeof forceOpen === 'boolean' ? forceOpen : body.classList.contains('hidden');
        body.classList.toggle('hidden', !open);
        if (toggle) toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
        if (icon) icon.classList.toggle('rotate-180', open);
    }

    function initDetailsToggle(root) {
        var toggle = findInRoot(root, '#detalhesAdicionaisToggle');
        if (!toggle || toggle.dataset.detailsEnhanced === 'true') return;
        toggle.dataset.detailsEnhanced = 'true';

        var body = findInRoot(root, '#detalhesAdicionaisBody');
        var icon = findInRoot(root, '#detalhesAdicionaisIcon');

        toggle.addEventListener('click', function() {
            toggleAdditionalDetails(body, toggle, icon);
        });
    }

    // --- Contact combobox (Phase D.5.3.5) ---

    function normalizeComboboxText(value) {
        return (value || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
    }

    function getSelectedLabel(input) {
        return input.dataset.selectedLabel || '';
    }

    function setSelectedLabel(input, label) {
        input.dataset.selectedLabel = label;
    }

    function closeContactList(contactList, contactInput) {
        if (!contactList) return;
        contactList.classList.add('hidden');
        if (contactInput) contactInput.setAttribute('aria-expanded', 'false');
    }

    function openContactList(contactList, contactInput) {
        if (!contactList) return;
        contactList.classList.remove('hidden');
        if (contactInput) contactInput.setAttribute('aria-expanded', 'true');
    }

    function filterContactOptions(contactInput, contactOptions, contactEmpty, createOption, createLabel) {
        if (!contactInput) return;
        var rawQuery = contactInput.value.trim();
        var query = normalizeComboboxText(rawQuery);

        // Derive options from live DOM so newly appended buttons (e.g. from
        // inline contact creation) participate in matching.
        var optionsContainer = document.getElementById('contato-options');
        var liveOptions = optionsContainer ? Array.prototype.slice.call(optionsContainer.querySelectorAll('.js-contact-option')) : contactOptions;

        var visibleCount = 0;
        liveOptions.forEach(function(option) {
            var docRaw = option.querySelector('.js-contact-document') ? option.querySelector('.js-contact-document').textContent : '';
            var phoneRaw = option.querySelector('.js-contact-phone') ? option.querySelector('.js-contact-phone').textContent : '';
            var searchText = [
                option.querySelector('.js-contact-name') ? option.querySelector('.js-contact-name').textContent : '',
                docRaw,
                phoneRaw,
                docRaw.replace(/\D/g, ''),
                phoneRaw.replace(/\D/g, ''),
                option.textContent || ''
            ].join(' ');
            var visible = !query || normalizeComboboxText(searchText).includes(query);
            option.classList.toggle('hidden', !visible);
            if (visible) visibleCount += 1;
        });
        if (contactEmpty) contactEmpty.classList.toggle('hidden', visibleCount > 0 || rawQuery === '');
        if (createOption) {
            var showCreate = rawQuery !== '' && visibleCount === 0;
            createOption.classList.toggle('hidden', !showCreate);
            createOption.classList.toggle('flex', showCreate);
            if (showCreate && createLabel) {
                createLabel.textContent = 'Criar contato "' + rawQuery + '"';
                createOption.setAttribute('hx-vals', '{"name":"' + rawQuery.replace(/"/g, '\\"') + '"}');
            }
        }
    }

    function contactDisplayLabel(option) {
        if (!option) return '';
        var name = option.querySelector('.js-contact-name') ? option.querySelector('.js-contact-name').textContent.trim() : '';
        var documentValue = option.querySelector('.js-contact-document') ? option.querySelector('.js-contact-document').textContent.trim() : '';
        return name + (documentValue ? ' \u00b7 ' + documentValue : '');
    }

    function selectContactOption(option, contactInput, contactHidden, contactOptions, contactList, contactEmpty) {
        if (!contactInput || !contactHidden) return;
        if (!option || !option.value) {
            contactHidden.value = '';
            contactInput.value = '';
            setSelectedLabel(contactInput, '');
        } else {
            var label = contactDisplayLabel(option);
            setSelectedLabel(contactInput, label);
            contactHidden.value = option.value;
            contactInput.value = label;
        }
        filterContactOptions(contactInput, contactOptions, contactEmpty, document.getElementById('contatoCreateOption'), document.getElementById('contatoCreateLabel'));
        setContactValidity(contactInput, contactErrorEl(), true);
        closeContactList(contactList, contactInput);
    }

    function contactErrorEl() {
        return document.getElementById('contato-error');
    }

    function isContactSelectionValid(contactInput, contactHidden) {
        if (!contactInput || !contactHidden) return true;
        var typedValue = contactInput.value.trim();
        if (typedValue === '' || typedValue === 'Sem contato') {
            contactInput.value = '';
            contactHidden.value = '';
            setSelectedLabel(contactInput, '');
            return true;
        }
        return contactHidden.value.trim() !== '';
    }

    function setContactValidity(contactInput, errorEl, valid) {
        if (!contactInput) return;
        contactInput.classList.toggle('has-error', !valid);
        contactInput.classList.toggle('!border-rose-500/50', !valid);
        contactInput.classList.toggle('!bg-rose-500/10', !valid);
        contactInput.setAttribute('aria-invalid', valid ? 'false' : 'true');
        if (errorEl) {
            errorEl.textContent = valid ? '' : 'Selecione um contato da lista ou deixe o campo vazio.';
            errorEl.classList.toggle('hidden', valid);
            errorEl.classList.toggle('block', !valid);
        }
    }

    ns.validateContactSelection = function() {
        var contactInput = document.getElementById('contato-input');
        var contactHidden = document.querySelector('input[name="contact_id"]');
        var valid = isContactSelectionValid(contactInput, contactHidden);
        var errorEl = contactErrorEl();
        setContactValidity(contactInput, errorEl, valid);
        if (!valid) {
            var contactList = document.getElementById('contato-options');
            if (contactList) {
                contactList.classList.remove('hidden');
            }
            if (contactInput) contactInput.setAttribute('aria-expanded', 'true');
            if (contactInput) contactInput.focus({ preventScroll: true });
        }
        return valid;
    };

    var contactComboboxInitSet = new WeakSet();

    function initContactCombobox(root) {
        var contactRoot = findInRoot(root, '#contatoCombobox');
        if (!contactRoot) return;
        var contactInput = findInRoot(root, '#contato-input');
        var contactHidden = findInRoot(root, 'input[name="contact_id"]');
        var contactList = findInRoot(root, '#contato-options');
        if (!contactInput || !contactList) return;

        if (contactComboboxInitSet.has(contactRoot)) return;
        contactComboboxInitSet.add(contactRoot);

        var contactOptions = Array.prototype.slice.call(contactRoot.querySelectorAll('.js-contact-option'));
        var contactEmpty = findInRoot(root, '#contato-empty');
        var contactCreateOption = findInRoot(root, '#contatoCreateOption');
        var contactCreateLabel = findInRoot(root, '#contatoCreateLabel');

        // Restore selected label from data attribute (survives HTMX swaps)
        if (contactHidden && contactHidden.value && !getSelectedLabel(contactInput)) {
            setSelectedLabel(contactInput, contactInput.value);
        }

        contactInput.addEventListener('focus', function() {
            filterContactOptions(contactInput, contactOptions, contactEmpty, contactCreateOption, contactCreateLabel);
            openContactList(contactList, contactInput);
        });

        contactInput.addEventListener('input', function(event) {
            if (event.isTrusted && contactHidden && contactInput.value !== getSelectedLabel(contactInput)) {
                contactHidden.value = '';
                setSelectedLabel(contactInput, '');
            }
            filterContactOptions(contactInput, contactOptions, contactEmpty, contactCreateOption, contactCreateLabel);
            openContactList(contactList, contactInput);
        });

        contactInput.addEventListener('keydown', function(event) {
            if (event.key === 'Escape') {
                event.stopPropagation();
                closeContactList(contactList, contactInput);
            }
        });

        contactRoot.addEventListener('focusout', function(event) {
            if (!contactRoot.contains(event.relatedTarget)) closeContactList(contactList, contactInput);
        });

        contactRoot.querySelectorAll('.sheet-popover-option').forEach(function(option) {
            option.addEventListener('click', function() {
                selectContactOption(option, contactInput, contactHidden, contactOptions, contactList, contactEmpty);
            });
        });

        // Click-away handler (idempotent per contactRoot lifecycle)
        if (!contactRoot.dataset.contactClickAwaySetup) {
            contactRoot.dataset.contactClickAwaySetup = 'true';
            var clickAwayHandler = function(event) {
                if (!contactRoot.contains(event.target)) {
                    closeContactList(contactList, contactInput);
                }
            };
            document.addEventListener('click', clickAwayHandler);
        }

        filterContactOptions(contactInput, contactOptions, contactEmpty, contactCreateOption, contactCreateLabel);
        setContactValidity(contactInput, contactErrorEl(), true);
        closeContactList(contactList, contactInput);
    }

    // --- Icon & Category Helpers (Phase D.5.3.8.1) ---

    var colorClasses = {
        amber: ['bg-amber-500/10', 'text-amber-400'],
        emerald: ['bg-emerald-500/10', 'text-emerald-400'],
        indigo: ['bg-indigo-500/10', 'text-indigo-400'],
        lime: ['bg-lime-500/10', 'text-lime-400'],
        red: ['bg-red-500/10', 'text-red-400'],
        rose: ['bg-rose-500/10', 'text-rose-400'],
        sky: ['bg-sky-500/10', 'text-sky-400'],
        violet: ['bg-violet-500/10', 'text-violet-400'],
    };

    ns.expectedCategoryType = function(type) {
        return type === 'receita' ? 'INCOME' : 'EXPENSE';
    };

    ns.filterCategoryOptions = function(type) {
        var expected = ns.expectedCategoryType(type);
        document.querySelectorAll('.category-option').forEach(function(option) {
            option.classList.toggle('hidden', option.dataset.categoryType !== expected);
        });
    };

    ns.updateIcon = function(wrapper, icon, iconName, color) {
        Object.values(colorClasses).flat().forEach(function(c) { wrapper.classList.remove(c); icon.classList.remove(c); });
        if (typeof window.clearRuntimeColor === 'function') {
            window.clearRuntimeColor(wrapper);
            window.clearRuntimeColor(icon);
        }
        var cls = colorClasses[color] || colorClasses.indigo;
        wrapper.classList.add(cls[0]);
        icon.classList.add(cls[1]);
        icon.setAttribute('data-lucide', iconName);
        if (typeof window.refreshIcons === 'function') window.refreshIcons();
    };

    ns.updateAccountIcon = function(wrapper, icon, iconText, iconImage, iconName, colorHex, providerMark, providerLogoURL) {
        Object.values(colorClasses).flat().forEach(function(c) { wrapper.classList.remove(c); icon.classList.remove(c); });
        if (typeof window.applyRuntimeColor === 'function') {
            window.applyRuntimeColor(wrapper, colorHex, '#6B7280');
            window.applyRuntimeColor(icon, colorHex, '#6B7280');
            window.applyRuntimeColor(iconText, colorHex, '#6B7280');
        }
        if (iconImage) {
            iconImage.classList.add('hidden');
            iconImage.removeAttribute('src');
        }
        if (providerLogoURL && providerLogoURL.trim() !== '' && iconImage) {
            iconImage.src = providerLogoURL;
            iconImage.classList.remove('hidden');
            if (iconText) {
                iconText.classList.add('hidden');
                iconText.textContent = providerMark || '';
            }
            if (icon) icon.classList.add('hidden');
            return;
        }
        if (providerMark && providerMark.trim() !== '') {
            if (iconText) {
                iconText.textContent = providerMark;
                iconText.className = 'font-bold uppercase tracking-wider select-none emblem-text cb-runtime-color-text emblem-len-' + providerMark.length;
                iconText.classList.remove('hidden');
            }
            icon.classList.add('hidden');
        } else {
            if (iconText) {
                iconText.classList.add('hidden');
                iconText.textContent = '';
            }
            icon.classList.remove('hidden');
            icon.setAttribute('data-lucide', iconName || 'wallet');
            if (typeof window.refreshIcons === 'function') window.refreshIcons();
        }
    };

    // --- Category selection bridge (Phase D.5.3.8.2) ---

    ns.applyCategorySelection = function(payload, callbacks) {
        var cb = callbacks || {};

        var categoryIdInput = document.getElementById('categoriaId');
        var categoryTypeInput = document.getElementById('categoriaType');
        var categoryNameEl = document.getElementById('categoriaNome');
        var categoryIconEl = document.getElementById('categoriaIcon');
        var categoryIconWrapEl = document.getElementById('categoriaIconWrap');

        if (!categoryIdInput || !categoryNameEl || !categoryIconEl || !categoryIconWrapEl) return;

        categoryIdInput.value = payload.id;
        categoryIdInput.dataset.limitMax = payload.limitMax || '0';
        categoryIdInput.dataset.limitSpent = payload.limitSpent || '0';

        if (payload.type !== undefined) {
            if (categoryTypeInput) categoryTypeInput.value = payload.type;
        }

        categoryNameEl.textContent = payload.name || '';

        if (cb.visualMode === 'local-option') {
            ns.updateIcon(categoryIconWrapEl, categoryIconEl, payload.icon, payload.color);
        } else {
            categoryIconEl.setAttribute('data-lucide', payload.icon);
            if (typeof window.applyRuntimeColor === 'function') {
                window.applyRuntimeColor(categoryIconEl, payload.color);
                window.applyRuntimeColor(categoryIconWrapEl, payload.color);
            }
            if (typeof cb.onRefreshIcons === 'function') cb.onRefreshIcons();
        }

        if (typeof cb.onCategoryInputSync === 'function') cb.onCategoryInputSync();

        ns.updateCategoryInfoWarnings();

        if (typeof cb.onCloseModal === 'function') cb.onCloseModal();
    };

    // --- Contact selection bridge (inline create from transaction form) ---

    ns.applyContactSelection = function(payload) {
        if (!payload || !payload.id) return;
        var contactInput = document.getElementById('contato-input');
        var contactHidden = document.querySelector('input[name="contact_id"]');
        var contactList = document.getElementById('contato-options');
        if (!contactInput || !contactHidden) return;

        var label = payload.name || '';
        if (payload.customClientId) label += ' \u00b7 ID ' + payload.customClientId;
        if (payload.document) label += ' \u00b7 ' + payload.document;

        contactHidden.value = payload.id;
        contactInput.value = label;
        setSelectedLabel(contactInput, label);

        var contactOptions = contactList ? Array.prototype.slice.call(contactList.querySelectorAll('.js-contact-option')) : [];
        var existing = contactOptions.filter(function(opt) { return opt.getAttribute('value') === payload.id; })[0];
        if (!existing && contactList) {
            var btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'sheet-popover-option js-contact-option flex w-full items-center rounded-lg px-2.5 py-2 text-left text-xs';
            btn.setAttribute('value', payload.id);
            btn.addEventListener('click', function() {
                selectContactOption(btn, contactInput, contactHidden, contactOptions, contactList, document.getElementById('contato-empty'));
            });
            var nameSpan = document.createElement('span');
            nameSpan.className = 'js-contact-name';
            nameSpan.textContent = payload.name || '';
            btn.appendChild(nameSpan);
            var typeSpan = document.createElement('span');
            typeSpan.className = 'text-[var(--cb-text-muted)]';
            typeSpan.textContent = '\u00a0\u00b7 ' + (payload.typeLabel || '');
            btn.appendChild(typeSpan);
            var docSpan = document.createElement('span');
            docSpan.className = 'js-contact-document hidden';
            docSpan.textContent = payload.document || '';
            btn.appendChild(docSpan);
            var phoneSpan = document.createElement('span');
            phoneSpan.className = 'js-contact-phone hidden';
            phoneSpan.textContent = '';
            btn.appendChild(phoneSpan);
            var cidSpan = document.createElement('span');
            cidSpan.className = 'js-contact-custom-client hidden';
            cidSpan.textContent = payload.customClientId || '';
            btn.appendChild(cidSpan);
            contactList.appendChild(btn);
        }

        setContactValidity(contactInput, contactErrorEl(), true);
        filterContactOptions(contactInput, [], document.getElementById('contato-empty'), document.getElementById('contatoCreateOption'), document.getElementById('contatoCreateLabel'));
        closeContactList(contactList, contactInput);
    };

    // --- Origin selection bridge (Phase D.5.3.8.3.a) ---

    // A transfer must move money between two different accounts. When the
    // destination still mirrors the origin (server pre-selects the first
    // account on both pickers), it is a placeholder, not a real choice:
    // reset it so the destination requires an explicit selection.
    ns.resetDestinationPlaceholder = function() {
        var destId = document.getElementById('destinoContaId');
        var destName = document.getElementById('destinoNome');
        var destIconWrap = document.getElementById('destinoIconWrap');
        var destIcon = document.getElementById('destinoIcon');
        var destIconText = document.getElementById('destinoIconText');
        var destIconImage = document.getElementById('destinoIconImage');

        if (destId) destId.value = '';
        if (destName) destName.textContent = 'Conta de destino';
        ns.updateAccountIcon(destIconWrap, destIcon, destIconText, destIconImage, 'wallet', '', '', '');
    };

    ns.currentFormType = function() {
        var tipoInput = document.getElementById('tipoLancamento');
        return tipoInput ? tipoInput.value : '';
    };

    ns.destinationMirrorsOrigin = function() {
        var origemId = document.getElementById('origemContaId');
        var destinoId = document.getElementById('destinoContaId');
        var origin = origemId ? origemId.value : '';
        var destination = destinoId ? destinoId.value : '';
        return Boolean(origin) && destination === origin;
    };

    ns.validateTransferAccounts = function() {
        if (ns.currentFormType() !== 'transferencia') return true;
        var origemId = document.getElementById('origemContaId');
        var destinoId = document.getElementById('destinoContaId');
        var destination = destinoId ? destinoId.value : '';
        var message = '';
        if (!destination) {
            message = 'Selecione a conta de destino da transferência.';
        } else if (ns.destinationMirrorsOrigin()) {
            message = 'A conta de origem e a conta de destino devem ser diferentes para concluir a transferência.';
        }
        if (!message) return true;
        var errorBox = document.getElementById('lancamento-form-error');
        if (errorBox) {
            errorBox.textContent = message;
            errorBox.classList.remove('hidden');
        }
        var form = document.getElementById('lancamento-form');
        var scrollBody = form && form.closest ? form.closest('[data-form-scroll]') : null;
        if (scrollBody) scrollBody.scrollTop = 0;
        return false;
    };

    ns.applyOriginSelection = function(payload, callbacks) {
        var cb = callbacks || {};

        if (payload.mode === 'destination') {
            var destId = document.getElementById('destinoContaId');
            var destName = document.getElementById('destinoNome');
            var destIconWrap = document.getElementById('destinoIconWrap');
            var destIcon = document.getElementById('destinoIcon');
            var destIconText = document.getElementById('destinoIconText');
            var destIconImage = document.getElementById('destinoIconImage');

            if (destId) destId.value = payload.id;
            if (destName) destName.textContent = payload.name;
            ns.updateAccountIcon(destIconWrap, destIcon, destIconText, destIconImage, payload.icon, payload.color, payload.providerMark, payload.providerLogoURL);

            if (typeof cb.onCloseModal === 'function') cb.onCloseModal();
            return;
        }

        var originIdEl = document.getElementById('origemContaId');
        var originTypeEl = document.getElementById('origemTipo');
        var originNameEl = document.getElementById('origemNome');
        var originLabelEl = document.getElementById('origemLabel');
        var originIconWrap = document.getElementById('origemIconWrap');
        var originIcon = document.getElementById('origemIcon');
        var originIconText = document.getElementById('origemIconText');
        var originIconImage = document.getElementById('origemIconImage');

        if (originIdEl) originIdEl.value = payload.id;
        if (originTypeEl) originTypeEl.value = payload.kind;
        if (originNameEl) originNameEl.textContent = payload.name;
        if (originLabelEl && payload.originLabel) originLabelEl.textContent = payload.originLabel;

        ns.updateAccountIcon(originIconWrap, originIcon, originIconText, originIconImage, payload.icon, payload.color, payload.providerMark, payload.providerLogoURL);

        if (ns.currentFormType() === 'transferencia' && ns.destinationMirrorsOrigin()) {
            ns.resetDestinationPlaceholder();
        }

        if (typeof cb.onCardStateCaptured === 'function') cb.onCardStateCaptured(payload.closingDay, payload.dueDay);

        if (payload.kind === 'cartao') {
            if (typeof cb.onCardSelected === 'function') cb.onCardSelected();
        } else {
            if (typeof cb.onAccountSelected === 'function') cb.onAccountSelected();
        }

        if (typeof cb.onInvoiceNoticeUpdate === 'function') cb.onInvoiceNoticeUpdate();

        if (typeof cb.onCloseModal === 'function') cb.onCloseModal();
    };

    // --- Transaction type bridge (Phase D.5.3.8.3.c) ---

    ns.applyTransactionType = function(payload, callbacks) {
        var cb = callbacks || {};

        var tipoInput = document.getElementById('tipoLancamento');
        var tabs = document.querySelectorAll('[data-type]');
        var originLabelEl = document.getElementById('origemLabel');
        var categoryPickerEl = document.getElementById('categoriaPicker');
        var destinationPickerEl = document.getElementById('destinoPicker');
        var cardsModalGroupEl = document.getElementById('cartoesModalGroup');
        var transferHintEl = document.getElementById('transferDirectionHint');
        var sheetTitleEl = document.getElementById('lancamento-sheet-title');

        var type = payload.type;

        if (tipoInput) tipoInput.value = type;

        window.dispatchEvent(new CustomEvent('tx-type-changed', { detail: { type: type } }));

        var activeClass = {
            despesa: 'is-active-despesa',
            receita: 'is-active-receita',
            transferencia: 'is-active-transferencia'
        };
        tabs.forEach(function(t) {
            t.classList.remove('is-active-despesa', 'is-active-receita', 'is-active-transferencia');
            if (t.dataset.type === type) t.classList.add(activeClass[type]);
            t.setAttribute('aria-pressed', t.dataset.type === type ? 'true' : 'false');
        });

        if (sheetTitleEl && sheetTitleEl.getAttribute('data-sheet-title-mode') === 'create') {
            var titles = {
                despesa: 'Nova despesa',
                receita: 'Nova receita',
                transferencia: 'Nova transferência'
            };
            sheetTitleEl.textContent = titles[type] || 'Nova movimentação';
        }

        var isTransfer = type === 'transferencia';
        var isIncome = type === 'receita';

        if (originLabelEl) {
            originLabelEl.textContent = payload.currentOriginType === 'cartao'
                ? 'Cartão de crédito'
                : isTransfer ? 'Conta de origem' : isIncome ? 'Conta de entrada' : 'Conta de origem';
        }

        if (categoryPickerEl) categoryPickerEl.classList.toggle('hidden', isTransfer);
        if (destinationPickerEl) {
            destinationPickerEl.classList.toggle('hidden', !isTransfer);
            destinationPickerEl.classList.toggle('flex', isTransfer);
        }
        if (transferHintEl) transferHintEl.classList.toggle('hidden', !isTransfer);
        if (cardsModalGroupEl) cardsModalGroupEl.classList.toggle('hidden', isTransfer || isIncome);

        if (isTransfer && ns.destinationMirrorsOrigin()) {
            ns.resetDestinationPlaceholder();
        }

        if (typeof cb.onUpdateTypeLabels === 'function') cb.onUpdateTypeLabels(type);
        if (ns.syncDateLabel) ns.syncDateLabel();
    };

    ns.syncDateLabel = function() {
        var form = document.getElementById('lancamento-form');
        var label = document.getElementById('dataLancamentoLabel');
        if (!form || !label) return;

        var isBusiness = form.dataset.isBusiness === 'true';
        var type = ns.currentFormType ? ns.currentFormType() : '';
        var statusInput = document.getElementById('statusPagamentoHidden');
        var status = statusInput ? statusInput.value : 'paid';
        var originInput = document.getElementById('origemTipo');
        var originType = originInput ? originInput.value : '';
        var explicitDueDiffers = form.dataset.explicitDueDiffers === 'true';
        var text;

        if (isBusiness) {
            text = 'Data de competência';
        } else if (ns.isEditPaymentActive()) {
            text = 'Data de pagamento';
        } else if (type === 'transferencia') {
            text = 'Data da transferência';
        } else if (explicitDueDiffers) {
            text = 'Data do lançamento';
        } else if (type === 'receita') {
            text = status === 'pending' ? 'Data de recebimento prevista' : 'Data do lançamento';
        } else if (type === 'despesa') {
            if (isCardOriginType(originType)) {
                text = 'Data da compra';
            } else if (status === 'pending') {
                text = 'Data de vencimento';
            } else {
                text = 'Data do lançamento';
            }
        } else {
            text = 'Data do lançamento';
        }
        label.textContent = text;
    };

    // --- Payment status bridge (Phase D.5.3.9.b.1) ---

    function formatCivilDateLabel(value) {
        var parts = (value || '').split('-');
        if (parts.length !== 3) return value || '';
        return parts[2] + '/' + parts[1] + '/' + parts[0];
    }

    function paymentToday(timeZone, renderDate) {
        if (!timeZone) return renderDate;
        try {
            var parts = new Intl.DateTimeFormat('en', {
                timeZone: timeZone, year: 'numeric', month: '2-digit', day: '2-digit'
            }).formatToParts(new Date());
            var date = {};
            parts.forEach(function(part) { date[part.type] = part.value; });
            return date.year + '-' + date.month + '-' + date.day;
        } catch (err) {
            if (!(err instanceof RangeError)) throw err;
            return renderDate;
        }
    }

    function canSetEditPaymentDate(typeInput, originTypeInput) {
        return typeInput && (typeInput.value === 'receita' || typeInput.value === 'despesa') &&
            !isCardOriginType(originTypeInput && originTypeInput.value);
    }

    // Single visible date field: while pending, the existing date component
    // shows the due date; confirming the payment reuses that same field,
    // relabels it as the payment date and keeps the original due date in an
    // internal dataset so the backend contracts stay untouched.
    function editPaymentDateField(form) {
        if (form && form.dataset.isBusiness === 'true') {
            return document.getElementById('dueDateInput');
        }
        return document.getElementById('dataLancamento');
    }

    ns.isEditPaymentActive = function() {
        var paymentInput = document.getElementById('editPaymentDate');
        return Boolean(paymentInput && paymentInput.dataset.active === 'true');
    };

    function deactivateEditPayment(paymentInput, field) {
        paymentInput.dataset.active = 'false';
        paymentInput.value = '';
        if (field) {
            if (field.dataset.editOriginalDate) {
                field.value = field.dataset.editOriginalDate;
                delete field.dataset.editOriginalDate;
            }
            field.required = false;
        }
        if (ns.syncDateLabel) ns.syncDateLabel();
        var dueLabel = document.getElementById('dueDateInputLabel');
        if (dueLabel) dueLabel.textContent = 'Data de vencimento';
        var dueSection = document.getElementById('dueDateSection');
        var statusInput = document.getElementById('statusPagamentoHidden');
        if (dueSection && statusInput) {
            var hideDue = statusInput.value !== 'pending';
            dueSection.classList.toggle('hidden', hideDue);
            dueSection.setAttribute('aria-hidden', hideDue ? 'true' : 'false');
        }
    }

    ns.reconcileEditPaymentState = function() {
        var paymentInput = document.getElementById('editPaymentDate');
        if (!paymentInput) return false;
        var form = document.getElementById('lancamento-form');
        var field = editPaymentDateField(form);
        if (!field) return false;
        var statusInput = document.getElementById('statusPagamentoHidden');
        var typeInput = document.getElementById('tipoLancamento');
        var originTypeInput = document.getElementById('origemTipo');
        var active = paymentInput.dataset.active === 'true';
        if (active && (!canSetEditPaymentDate(typeInput, originTypeInput) || !statusInput || statusInput.value !== 'paid')) {
            deactivateEditPayment(paymentInput, field);
            active = false;
        }
        if (active) paymentInput.value = field.value;
        return active;
    };

    ns.activateEditPayment = function() {
        var paymentInput = document.getElementById('editPaymentDate');
        if (!paymentInput) return;
        var typeInput = document.getElementById('tipoLancamento');
        var originTypeInput = document.getElementById('origemTipo');
        if (!canSetEditPaymentDate(typeInput, originTypeInput)) return;
        var form = document.getElementById('lancamento-form');
        var field = editPaymentDateField(form);
        if (!field) return;
        if (!field.dataset.editOriginalDate) field.dataset.editOriginalDate = field.value;
        var dateInput = document.getElementById('dataLancamento');
        var todayCivil = dateInput ? dateInput.dataset.todayCivil || '' : '';
        field.value = paymentToday(paymentInput.dataset.paymentTimezone, todayCivil);
        field.required = true;
        paymentInput.dataset.active = 'true';
        paymentInput.value = field.value;
    };

    // The single date field carries the payment date while the confirmation
    // mode is active. The original due/competence value is restored into the
    // request right before htmx sends it, keeping the backend contract
    // (data/due_date unchanged + payment_date) without ever duplicating the
    // visible date in the UI.
    ns.applyEditPaymentSwap = function(event) {
        var form = event && event.target;
        if (!form || form.id !== 'lancamento-form') return;
        var params = event.detail && event.detail.parameters;
        if (!params || typeof params.set !== 'function') return;
        if (!ns.reconcileEditPaymentState()) return;
        var field = editPaymentDateField(form);
        if (!field || !field.dataset.editOriginalDate) return;
        params.set('payment_date', field.value);
        if (form.dataset.isBusiness === 'true') {
            params.set('due_date', field.dataset.editOriginalDate);
        } else {
            params.set('data', field.dataset.editOriginalDate);
        }
    };

    ns.updatePaymentScheduleNotice = function() {
        var notice = document.getElementById('paymentScheduleNotice');
        if (!notice) return;

        var form = document.getElementById('lancamento-form');
        var dateInput = document.getElementById('dataLancamento');
        var statusInput = document.getElementById('statusPagamentoHidden');
        var typeInput = document.getElementById('tipoLancamento');
        var originIDInput = document.getElementById('origemContaId');
        var originTypeInput = document.getElementById('origemTipo');
        var paymentInput = document.getElementById('editPaymentDate');
        var paymentActive = Boolean(paymentInput) && ns.reconcileEditPaymentState();
        var paymentField = paymentActive ? editPaymentDateField(form) : null;
        var dateValue = paymentField ? paymentField.value : (dateInput ? dateInput.value : '');
        var todayCivil = dateInput ? dateInput.dataset.todayCivil || '' : '';
        var eligible = canSetEditPaymentDate(typeInput, originTypeInput);
        var paymentIntentChanged = true;

        if (form && form.dataset.isEdit === 'true' && !paymentActive) {
            paymentIntentChanged = form.dataset.initialStatus !== 'paid' ||
                form.dataset.initialDate !== dateValue ||
                form.dataset.initialType !== (typeInput ? typeInput.value : '') ||
                form.dataset.initialOriginId !== (originIDInput ? originIDInput.value : '');
        }

        if (paymentActive) {
            todayCivil = paymentToday(paymentInput.dataset.paymentTimezone, todayCivil);
            paymentIntentChanged = true;
        }

        var shouldShow = Boolean(
            dateValue && todayCivil && dateValue > todayCivil &&
            statusInput && statusInput.value === 'paid' &&
            eligible && paymentIntentChanged
        );

        notice.classList.toggle('hidden', !shouldShow);
        notice.classList.toggle('flex', shouldShow);
        if (shouldShow) {
            var text = document.getElementById('paymentScheduleNoticeText');
            if (text) {
                text.textContent = 'Como a data é futura, este lançamento continuará pendente e será confirmado automaticamente em ' + formatCivilDateLabel(dateValue) + '.';
            }
        }
    };

    ns.syncPaymentStatusUI = function() {
        var hidden = document.getElementById('statusPagamentoHidden');
        if (!hidden) return;
        var isPaid = hidden.value !== 'pending';
        var paymentActive = ns.reconcileEditPaymentState();

        var btn = document.getElementById('statusPagamentoBtn');
        if (btn) {
            btn.classList.toggle('is-paid', isPaid);
            btn.classList.toggle('is-pending', !isPaid);
            btn.setAttribute('title', isPaid ? 'Pago \u2014 toque para marcar como pendente' : 'Pendente \u2014 toque para marcar como pago');
            btn.setAttribute('aria-label', isPaid ? 'Pago \u2014 toque para marcar como pendente' : 'Pendente \u2014 toque para marcar como pago');
            btn.setAttribute('aria-pressed', isPaid ? 'true' : 'false');
        }

        var paidIcon = document.getElementById('statusPagamentoPaidIcon');
        if (paidIcon) paidIcon.classList.toggle('hidden', !isPaid);
        var pendingIcon = document.getElementById('statusPagamentoPendingIcon');
        if (pendingIcon) pendingIcon.classList.toggle('hidden', isPaid);

        var statusLabel = document.getElementById('statusPagamentoLabel');
        if (statusLabel) statusLabel.textContent = isPaid ? 'Pago' : 'Pendente';

        var dueSection = document.getElementById('dueDateSection');
        if (dueSection) {
            var hideDue = isPaid && !paymentActive;
            dueSection.classList.toggle('hidden', hideDue);
            dueSection.setAttribute('aria-hidden', hideDue ? 'true' : 'false');
        }
        var dueLabel = document.getElementById('dueDateInputLabel');
        if (dueLabel) {
            dueLabel.textContent = paymentActive ? 'Data de pagamento' : 'Data de vencimento';
        }

        if (ns.syncDateLabel) ns.syncDateLabel();
        ns.updatePaymentScheduleNotice();
    };

    ns.applyPaymentStatus = function(isPaid) {
        var hidden = document.getElementById('statusPagamentoHidden');
        if (!hidden) return;
        hidden.value = isPaid ? 'paid' : 'pending';
        ns.syncPaymentStatusUI();
    };

    ns.initPaymentStatusControls = function(root) {
        var btn = findInRoot(root, '#statusPagamentoBtn');
        var dateInput = findInRoot(root, '#dataLancamento');
        if (btn && btn.dataset.paymentStatusEnhanced !== 'true') {
            btn.dataset.paymentStatusEnhanced = 'true';
            btn.addEventListener('click', function() {
                var hidden = findInRoot(root, '#statusPagamentoHidden');
                var markPaid = hidden && hidden.value === 'pending';
                if (markPaid) ns.activateEditPayment();
                ns.applyPaymentStatus(markPaid);
            });
        }

        if (dateInput && dateInput.dataset.paymentDateEnhanced !== 'true') {
            dateInput.dataset.paymentDateEnhanced = 'true';
            dateInput.addEventListener('change', function(e) {
                if (e.isTrusted) {
                    var hidden = findInRoot(root, '#statusPagamentoHidden');
                    if (hidden && hidden.value !== 'pending') {
                        ns.applyPaymentStatus(true);
                    }
                }
            });
        }

        var paymentInput = findInRoot(root, '#editPaymentDate');
        if (paymentInput) {
            var form = findInRoot(root, '#lancamento-form');
            var field = form && form.dataset.isBusiness === 'true'
                ? findInRoot(root, '#dueDateInput')
                : dateInput;
            if (field && field.dataset.editPaymentSyncEnhanced !== 'true') {
                field.dataset.editPaymentSyncEnhanced = 'true';
                field.addEventListener('input', function() {
                    if (ns.reconcileEditPaymentState()) ns.updatePaymentScheduleNotice();
                });
            }
        }
    };

    // --- Installment/Recurrence visuals (Phase D.5.3.6) ---

    ns.updateInstallmentsSummary = function() {
        var toggle = document.getElementById('parcelada');
        var summary = document.getElementById('parcelasResumo');
        var select = document.getElementById('parcelas');
        var valueInput = document.getElementById('valor');
        if (!toggle || !summary || !select) return;
        if (!toggle.checked) {
            summary.textContent = 'Ative para escolher de 2x at\u00e9 12x';
            summary.className = 'sheet-option__hint';
            return;
        }
        var amountCents = ns.parseMoneyCents(valueInput ? valueInput.value : '');
        var n = Number(select.value);
        var preview = window.ContaBaseInstallmentPreview;
        var text = preview && typeof preview.describe === 'function'
            ? preview.describe(amountCents, n)
            : '';
        if (text) {
            summary.textContent = text;
            summary.className = 'sheet-option__hint is-filled';
        } else {
            summary.textContent = 'Informe um valor para calcular as parcelas';
            summary.className = 'sheet-option__hint';
        }
    };

    ns.updateTypeLabels = function(type) {
        var label = type === 'receita' ? 'receita' : type === 'transferencia' ? 'transfer\u00eancia' : 'despesa';
        var installmentsTitle = document.getElementById('parcelamentoTitulo');
        var fixedTitle = document.getElementById('fixoTitulo');
        if (installmentsTitle) installmentsTitle.textContent = 'Esta ' + label + ' \u00e9 parcelada?';
        if (fixedTitle) fixedTitle.textContent = label.charAt(0).toUpperCase() + label.slice(1) + ' fixa';
    };

    var installmentInitSet = new WeakSet();

    function initInstallmentRecurrenceVisuals(root) {
        var formEl = findInRoot(root, '#lancamento-form');
        if (!formEl || installmentInitSet.has(formEl)) return;
        installmentInitSet.add(formEl);

        var installmentsToggle = findInRoot(formEl, '#parcelada');
        var installmentsBox = findInRoot(formEl, '#parcelasBox');
        var installmentsSelect = findInRoot(formEl, '#parcelas');
        var fixedToggle = findInRoot(formEl, '#lancamentoFixo');
        var recurrenceBox = findInRoot(formEl, '#recorrenciaBox');
        var totalOccurrencesBox = findInRoot(formEl, '#totalOccurrencesBox');

        if (installmentsToggle) {
            installmentsToggle.addEventListener('change', function() {
                if (!installmentsBox) return;
                installmentsBox.classList.toggle('hidden', !installmentsToggle.checked);
                if (installmentsToggle.checked) {
                    if (installmentsSelect && parseInt(installmentsSelect.value, 10) < 2) {
                        installmentsSelect.value = '2';
                    }
                    if (fixedToggle) fixedToggle.checked = false;
                    if (recurrenceBox) recurrenceBox.classList.add('hidden');
                    if (totalOccurrencesBox) totalOccurrencesBox.classList.add('hidden');
                }
                ns.updateInstallmentsSummary();
            });
        }

        if (installmentsSelect) {
            installmentsSelect.addEventListener('change', ns.updateInstallmentsSummary);
        }

        if (fixedToggle) {
            fixedToggle.addEventListener('change', function() {
                if (fixedToggle.checked) {
                    if (installmentsToggle) installmentsToggle.checked = false;
                    if (installmentsBox) installmentsBox.classList.add('hidden');
                }
                if (recurrenceBox) recurrenceBox.classList.toggle('hidden', !fixedToggle.checked);
                if (totalOccurrencesBox) totalOccurrencesBox.classList.toggle('hidden', !fixedToggle.checked);
            });
        }

        // Initial visibility
        if (recurrenceBox) recurrenceBox.classList.toggle('hidden', !(fixedToggle && fixedToggle.checked));
        if (totalOccurrencesBox) totalOccurrencesBox.classList.toggle('hidden', !(fixedToggle && fixedToggle.checked));
        if (installmentsBox) installmentsBox.classList.toggle('hidden', !(installmentsToggle && installmentsToggle.checked));
    }

    // --- Visual Modals (Phase D.5.3.9.e.1) ---

    var formModalReturnFocus = null;

    ns.openModal = function(type, root) {
        var modalBackdrop = findInRoot(root, '#formModalBackdrop');
        var originModal = findInRoot(root, '#origemModal');
        var categoryModal = findInRoot(root, '#categoriaModal');
        var activePanel = type === 'origin' ? originModal : categoryModal;

        if (modalBackdrop) modalBackdrop.classList.remove('hidden');
        if (originModal) originModal.classList.toggle('hidden', type !== 'origin');
        if (categoryModal) categoryModal.classList.toggle('hidden', type !== 'category');
        if (!formModalReturnFocus) formModalReturnFocus = ns.rememberActiveElement();
        if (typeof window.overlayDidOpen === 'function') window.overlayDidOpen('form-lancamento:' + type);
        if (activePanel) {
            window.setTimeout(function() {
                var items = dialogFocusables(activePanel);
                if (items.length) items[0].focus({ preventScroll: true });
            }, 0);
        }
    };

    ns.closeModal = function(root) {
        var modalBackdrop = findInRoot(root, '#formModalBackdrop');
        var originModal = findInRoot(root, '#origemModal');
        var categoryModal = findInRoot(root, '#categoriaModal');

        if (modalBackdrop) modalBackdrop.classList.add('hidden');
        if (originModal) originModal.classList.add('hidden');
        if (categoryModal) categoryModal.classList.add('hidden');
        if (formModalReturnFocus) {
            ns.restoreFocus(formModalReturnFocus);
            formModalReturnFocus = null;
        }
        if (typeof window.overlayDidClose === 'function') window.overlayDidClose();
    };

    if (!window.__lancamentoFormModalCloseRegistered) {
        window.__lancamentoFormModalCloseRegistered = true;
        window.closeLancamentoFormModal = function() {
            ns.closeModal();
        };
    }

    ns.visibleModalPanel = function(root) {
        var originModal = findInRoot(root, '#origemModal');
        var categoryModal = findInRoot(root, '#categoriaModal');
        if (originModal && !originModal.classList.contains('hidden')) return originModal.querySelector('div');
        if (categoryModal && !categoryModal.classList.contains('hidden')) return categoryModal.querySelector('div');
        return null;
    };

    var modalInitSet = new WeakSet();

    ns.initFormModals = function(root) {
        var formEl = findInRoot(root, '#lancamento-form');
        if (!formEl || modalInitSet.has(formEl)) return;
        modalInitSet.add(formEl);

        var modalBackdrop = findInRoot(root, '#formModalBackdrop');
        if (modalBackdrop && modalBackdrop.dataset.backdropEnhanced !== 'true') {
            modalBackdrop.dataset.backdropEnhanced = 'true';
            modalBackdrop.addEventListener('click', function(e) {
                var panel = ns.visibleModalPanel(root);
                if (!panel || !panel.contains(e.target)) ns.closeModal(root);
            });
        }

        var closeButtons = root.querySelectorAll ? root.querySelectorAll('[data-close-modal]') : [];
        closeButtons.forEach(function(b) {
            if (b.dataset.modalCloseEnhanced !== 'true') {
                b.dataset.modalCloseEnhanced = 'true';
                b.addEventListener('click', function() { ns.closeModal(root); });
            }
        });
    };

    if (!window.__lancamentoFormEscapeRegistered) {
        window.__lancamentoFormEscapeRegistered = true;
        document.addEventListener('keydown', function(e) {
            if (e.key === 'Escape') {
                var modalBackdrop = document.getElementById('formModalBackdrop');
                if (modalBackdrop && !modalBackdrop.classList.contains('hidden')) {
                    e.stopImmediatePropagation();
                    ns.closeModal();
                }
            }
        });
    }

    // --- Category Info Warnings (Limit + Reserve) ---

    ns.updateCategoryInfoWarnings = function() {
        var categoryIdInput = document.getElementById('categoriaId');
        if (!categoryIdInput) return;

        var limitInfo = document.getElementById('categoryLimitInfo');
        var limitInfoText = document.getElementById('limitInfoText');
        var limitOverdraftWarn = document.getElementById('limitOverdraftWarn');
        var valueInput = document.getElementById('valor');

        var limitMax = parseInt(categoryIdInput.dataset.limitMax || '0', 10);
        var limitSpent = parseInt(categoryIdInput.dataset.limitSpent || '0', 10);

        // Limit info
        if (limitMax > 0 && limitInfo && limitInfoText) {
            var categoryName = (document.getElementById('categoriaNome') || {}).textContent || '';
            var remaining = limitMax - limitSpent;
            if (remaining < 0) remaining = 0;
            limitInfoText.textContent = ' ' + categoryName + ' · R$ ' + ns.formatCurrencyCents(limitSpent) + ' de R$ ' + ns.formatCurrencyCents(limitMax) + ' usados este mês.';

            var amountCents = 0;
            if (valueInput) amountCents = ns.parseMoneyCents(valueInput.value);
            if (amountCents > 0 && (limitSpent + amountCents) > limitMax && limitOverdraftWarn) {
                limitOverdraftWarn.classList.remove('hidden');
            } else if (limitOverdraftWarn) {
                limitOverdraftWarn.classList.add('hidden');
            }
            limitInfo.classList.remove('hidden');
        } else if (limitInfo) {
            limitInfo.classList.add('hidden');
        }

    };

    ns.formatCurrencyCents = function(cents) {
        var reais = Math.floor(Math.abs(cents) / 100);
        var frac = Math.abs(cents) % 100;
        var s = reais.toLocaleString('pt-BR') + ',' + (frac < 10 ? '0' : '') + frac;
        return cents < 0 ? '-' + s : s;
    };

    // --- Series Modal Visual Helpers (Phase D.5.3.9.e.3) ---

    ns.rememberActiveElement = function(root) {
        var active = document.activeElement;
        return active && typeof active.focus === 'function' ? active : null;
    };

    ns.restoreFocus = function(target, root) {
        if (!target || !document.contains(target) || typeof target.focus !== 'function') return;
        window.setTimeout(function() {
            target.focus({ preventScroll: true });
        }, 0);
    };

    // --- Local dialog focus scope (F7) -------------------------------------
    // overlay-stack.js keeps owning history/back/ESC and the scroll lock. This
    // helper only contains Tab inside the transaction sheet and its own nested
    // dialogs, mirroring the local pattern used by the Faturas payment modals.

    function dialogFocusables(root) {
        if (!root || typeof root.querySelectorAll !== 'function') return [];
        return Array.prototype.slice.call(root.querySelectorAll(
            'a[href], button:not([disabled]), select:not([disabled]), input:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )).filter(function(el) {
            return el.offsetWidth > 0 || el.offsetHeight > 0 || el === document.activeElement;
        });
    }

    function bindDialogFocus(root) {
        if (!root || root.dataset.dialogFocusBound === 'true') return;
        root.dataset.dialogFocusBound = 'true';
        root.addEventListener('keydown', function(event) {
            if (event.key !== 'Tab' || event.defaultPrevented) return;
            var items = dialogFocusables(root);
            if (!items.length) return;
            var first = items[0];
            var last = items[items.length - 1];
            // Nested dialogs stop the event so the parent sheet does not also
            // apply its own boundary.
            event.stopPropagation();
            if (event.shiftKey && (document.activeElement === first || !root.contains(document.activeElement))) {
                event.preventDefault();
                last.focus();
            } else if (!event.shiftKey && document.activeElement === last) {
                event.preventDefault();
                first.focus();
            }
        });
    }

    var sheetReturnFocus = null;

    if (!window.__lancamentoSheetTriggerCapture) {
        window.__lancamentoSheetTriggerCapture = true;
        document.addEventListener('click', function(event) {
            var target = event.target;
            var trigger = target && target.closest
                ? target.closest('[hx-target="#bottom-sheet-container"][hx-get]')
                : null;
            if (!trigger) return;
            var url = trigger.getAttribute('hx-get') || '';
            var path = url.split('?')[0];
            if (path !== '/transacoes/nova' && !/^\/transacoes\/[^/]+$/.test(path)) return;
            var active = document.activeElement;
            if (active && active !== document.body) sheetReturnFocus = active;
        }, true);
    }

    if (!window.__lancamentoSheetCloseWrapped && typeof window.closeBottomSheet === 'function') {
        window.__lancamentoSheetCloseWrapped = true;
        var originalCloseBottomSheet = window.closeBottomSheet;
        window.closeBottomSheet = function() {
            var hadLancamento = !!document.querySelector('#bottom-sheet-container .sheet-lancamento-dialog');
            var returnFocus = sheetReturnFocus;
            originalCloseBottomSheet.apply(this, arguments);
            if (hadLancamento) {
                sheetReturnFocus = null;
                ns.restoreFocus(returnFocus);
            }
        };
    }

    ns.focusSeriesModal = function(modal, inputName, root) {
        if (!modal) return;
        window.setTimeout(function() {
            var checked = findInRoot(modal, 'input[name="' + inputName + '"]:checked');
            var fallback = findInRoot(modal, 'button');
            var target = checked || fallback;
            if (target && typeof target.focus === 'function') {
                target.focus({ preventScroll: true });
            }
        }, 0);
    };

    ns.showSeriesModal = function(modal, source, inputName, root) {
        if (!modal || !modal.classList.contains('hidden')) return;
        modal.classList.remove('hidden');
        if (typeof window.overlayDidOpen === 'function') window.overlayDidOpen(source);
        ns.focusSeriesModal(modal, inputName, root);
    };

    ns.hideSeriesModal = function(modal, focusTarget, root) {
        if (!modal || modal.classList.contains('hidden')) return;
        modal.classList.add('hidden');
        if (typeof window.overlayDidClose === 'function') window.overlayDidClose();
        ns.restoreFocus(focusTarget, root);
    };

    var formWiringInitSet = new WeakSet();
    var monthFormatter = new Intl.DateTimeFormat('pt-BR', { month: 'long', year: 'numeric' });
    var faturaSelectorWeakSet = window.__contabaseFaturaSelectorEnhanced || (window.__contabaseFaturaSelectorEnhanced = new WeakSet());

    ns.initFormWiring = function(root) {
        var formEl = findInRoot(root, '#lancamento-form');
        if (!formEl) return;
        if (formWiringInitSet.has(formEl)) return;
        formWiringInitSet.add(formEl);

        var sheetEl = formEl.closest ? formEl.closest('.sheet-lancamento-dialog') : null;
        if (sheetEl) bindDialogFocus(sheetEl);
        var modalBackdropEl = findInRoot(root, '#formModalBackdrop');
        if (modalBackdropEl) bindDialogFocus(modalBackdropEl);

        var valueInput = findInRoot(root, '#valor');
        var descriptionInput = findInRoot(root, '#descricaoLancamento');
        var dateInput = findInRoot(root, '#dataLancamento');
        var qsa = root.querySelectorAll ? root : document;
        var tabs = qsa.querySelectorAll('[data-type]');
        var transactionType = findInRoot(root, '#tipoLancamento');
        var originId = findInRoot(root, '#origemContaId');
        var originType = findInRoot(root, '#origemTipo');
        var originLabel = findInRoot(root, '#origemLabel');
        var originName = findInRoot(root, '#origemNome');
        var originIconWrap = findInRoot(root, '#origemIconWrap');
        var originIcon = findInRoot(root, '#origemIcon');
        var categoryId = findInRoot(root, '#categoriaId');
        var categoryType = findInRoot(root, '#categoriaType');
        var categoryPicker = findInRoot(root, '#categoriaPicker');
        var categoryName = findInRoot(root, '#categoriaNome');
        var categoryIconWrap = findInRoot(root, '#categoriaIconWrap');
        var categoryIcon = findInRoot(root, '#categoriaIcon');
        var invoiceNotice = findInRoot(root, '#faturaAviso');
        var destinationId = findInRoot(root, '#destinoContaId');
        var destinationPicker = findInRoot(root, '#destinoPicker');
        var destinationName = findInRoot(root, '#destinoNome');
        var destinationIconWrap = findInRoot(root, '#destinoIconWrap');
        var destinationIcon = findInRoot(root, '#destinoIcon');
        var modalBackdrop = findInRoot(root, '#formModalBackdrop');
        var originModal = findInRoot(root, '#origemModal');
        var originModalTitle = findInRoot(root, '#origemModalTitle');
        var cardsModalGroup = findInRoot(root, '#cartoesModalGroup');
        var categoryModal = findInRoot(root, '#categoriaModal');
        var statusBtn = findInRoot(root, '#statusPagamentoBtn');
        var originMode = 'origin';
        var selectedCardClosingDay = null;
        var selectedCardDueDay = null;
        var invoiceNoticeRequestSeq = 0;

		formEl.addEventListener('htmx:responseError', function(event) {
			var xhr = event && event.detail && event.detail.xhr;
			var errorBox = document.getElementById('lancamento-form-error');
			if (!xhr || !errorBox) return;
			var message = (xhr.responseText || 'Não foi possível concluir a ação.').trim();
			errorBox.textContent = message;
			errorBox.classList.remove('hidden');
			var scrollBody = formEl.closest ? formEl.closest('[data-form-scroll]') : null;
			if (scrollBody) scrollBody.scrollTop = 0;
		});

		formEl.addEventListener('htmx:afterOnLoad', function() {
			var errorBox = document.getElementById('lancamento-form-error');
			if (!errorBox || errorBox.classList.contains('hidden')) return;
			var scrollBody = formEl.closest ? formEl.closest('[data-form-scroll]') : null;
			if (scrollBody) scrollBody.scrollTop = 0;
		});

        function syncPaymentStatusUI() {
            if (ns.syncPaymentStatusUI) ns.syncPaymentStatusUI();
        }

        function setPaymentStatus(isPaid) {
            if (ns.applyPaymentStatus) ns.applyPaymentStatus(isPaid);
        }

        (function setToday() {
            if (!dateInput || dateInput.value) return;
            var today = new Date();
            var y = today.getFullYear();
            var m = String(today.getMonth() + 1).padStart(2, '0');
            var d = String(today.getDate()).padStart(2, '0');
            dateInput.value = y + '-' + m + '-' + d;
        })();

        if (valueInput && valueInput.dataset.moneyMaskEnhanced !== 'true') {
            valueInput.dataset.moneyMaskEnhanced = 'true';
            valueInput.addEventListener('input', function(event) {
                if (typeof window.maskMoneyRealTime === 'function') {
                    event.target.value = window.maskMoneyRealTime(event.target.value);
                }
            });
        }

        function getInvoiceText(closingDay, dueDay) {
            var selectedDate = dateInput && dateInput.value ? new Date(dateInput.value + 'T12:00:00') : new Date();
            var closingDate = new Date(selectedDate);
            if (selectedDate.getDate() >= Number(closingDay)) closingDate.setMonth(closingDate.getMonth() + 1);
            var dueDate = new Date(closingDate);
            if (Number(dueDay) < Number(closingDay)) dueDate.setMonth(dueDate.getMonth() + 1);
            var month = monthFormatter.format(dueDate).replace(' de ', '/');
            return 'Fatura prevista: ' + month + '. Fecha dia ' + closingDay + ' e vence dia ' + dueDay + '.';
        }

        function currentFaturaOffset() {
            var input = document.getElementById('faturaOffset');
            return input && input.value === 'next' ? 'next' : 'auto';
        }

        function updateInvoiceNotice() {
            if (originType && originType.value === 'cartao' && selectedCardClosingDay && selectedCardDueDay) {
                var fallbackText = getInvoiceText(selectedCardClosingDay, selectedCardDueDay);
                var requestSeq = ++invoiceNoticeRequestSeq;
                if (invoiceNotice) {
                    invoiceNotice.textContent = fallbackText;
                    invoiceNotice.classList.remove('hidden');
                }
                var quickState = document.getElementById('faturaQuickState');
                var currentCard = originId && originId.value ? originId.value : '';
                if (quickState) {
                    if (quickState.dataset.cardId !== currentCard) {
                        quickState.dataset.cardId = currentCard;
                        delete quickState.dataset.loaded;
                        // Clear stale options and hide quick actions immediately on card change.
                        window.__contabaseFaturaOptionsData = null;
                        var actions = document.getElementById('faturaQuickActions');
                        if (actions) actions.classList.add('hidden');
                        var prevBtn = document.getElementById('faturaPrevBtn');
                        if (prevBtn) { prevBtn.classList.add('hidden'); prevBtn.dataset.invoiceId = ''; }
                        var nextBtn = document.getElementById('faturaNextBtn');
                        if (nextBtn) { nextBtn.classList.add('hidden'); nextBtn.dataset.invoiceId = ''; }
                    }
                }
                if (quickState && !quickState.dataset.loaded) {
                    loadInvoiceOptions();
                }
                if (originId && originId.value) {
                    var params = new URLSearchParams();
                    params.set('data', dateInput ? dateInput.value || '' : '');
                    params.set('fatura_offset', currentFaturaOffset());
                    fetch('/cartoes/fatura-destino/' + encodeURIComponent(originId.value) + '?' + params.toString(), {
                        headers: { 'Accept': 'application/json', 'HX-Request': 'true' }
                    })
                        .then(function(response) {
                            if (!response.ok) throw new Error('invoice destination failed');
                            return response.json();
                        })
                        .then(function(payload) {
                            if (requestSeq !== invoiceNoticeRequestSeq) return;
                            if (payload && payload.notice && invoiceNotice) {
                                invoiceNotice.textContent = payload.notice;
                            }
                            if (payload && payload.reference) {
                                setFaturaAutoReference(payload.reference, payload.invoice_id);
                            }
                        })
                        .catch(function() {
                            if (requestSeq === invoiceNoticeRequestSeq && invoiceNotice) {
                                invoiceNotice.textContent = fallbackText;
                            }
                        });
                }
            } else {
                invoiceNoticeRequestSeq++;
                if (invoiceNotice) invoiceNotice.classList.add('hidden');
                hideInvoiceSelector();
            }
        }

        function syncFaturaOffset(val) {
            var input = document.getElementById('faturaOffset');
            if (input) input.value = val;
        }

		function syncInvoiceAssignmentMode(val) {
			var input = document.getElementById('invoiceAssignmentMode');
			if (input) input.value = val;
		}

        function setFaturaAutoReference(reference, invoiceID) {
            window.__contabaseFaturaAutoReference = reference || '';
            window.__contabaseFaturaAutoID = invoiceID || '';
        }

        function applyManualInvoice(invoiceID, label, isSensitive, status, manualEligible) {
            var select = document.getElementById('faturaSelect');
            var sensitive = document.getElementById('faturaSensitiveAviso');
			var paidWarning = document.getElementById('faturaPaidAviso');
            var quickState = document.getElementById('faturaQuickState');
            var resetBtn = document.getElementById('faturaResetAuto');
            var prevBtn = document.getElementById('faturaPrevBtn');
            var nextBtn = document.getElementById('faturaNextBtn');
            var advancedBox = document.getElementById('faturaAdvancedBox');

			if (manualEligible === false || status === 'PAID') {
				if (paidWarning) paidWarning.classList.remove('hidden');
				if (sensitive) sensitive.classList.add('hidden');
				return false;
			}

			if (select) select.value = invoiceID || '';
			syncFaturaOffset('manual');
			syncInvoiceAssignmentMode('manual');

            if (quickState) {
                var muted = quickState.querySelector('.text-\\[var\\(--cb-text-muted\\)\\]');
                var main = quickState.querySelector('.font-medium');
                if (muted) muted.textContent = invoiceID ? 'Selecionada' : 'Automático';
                if (main) main.textContent = invoiceID ? (label || 'Fatura selecionada') : 'fatura do ciclo';
            }

            if (resetBtn) resetBtn.classList.toggle('hidden', !invoiceID);
            if (prevBtn) prevBtn.classList.remove('is-selected');
            if (nextBtn) nextBtn.classList.remove('is-selected');
			if (sensitive) sensitive.classList.toggle('hidden', status !== 'CLOSED');
			if (paidWarning) paidWarning.classList.add('hidden');
            if (advancedBox) advancedBox.classList.add('hidden');

            collapseFaturaAdvanced();
            showQuickActions();
			return true;
        }

        function resetFaturaToAuto(explicitReset) {
            var select = document.getElementById('faturaSelect');
            var quickState = document.getElementById('faturaQuickState');
            var resetBtn = document.getElementById('faturaResetAuto');
            var prevBtn = document.getElementById('faturaPrevBtn');
            var nextBtn = document.getElementById('faturaNextBtn');
            var sensitive = document.getElementById('faturaSensitiveAviso');
			var paidWarning = document.getElementById('faturaPaidAviso');
            var advancedBox = document.getElementById('faturaAdvancedBox');

			if (select) select.value = '';
			syncFaturaOffset('auto');
			if (explicitReset !== false) syncInvoiceAssignmentMode('auto');

            if (quickState) {
                var muted = quickState.querySelector('.text-\\[var\\(--cb-text-muted\\)\\]');
                var main = quickState.querySelector('.font-medium');
                if (muted) muted.textContent = 'Automático';
                if (main) main.textContent = 'fatura do ciclo';
            }

            if (resetBtn) resetBtn.classList.add('hidden');
			if (sensitive) sensitive.classList.add('hidden');
			if (paidWarning) paidWarning.classList.add('hidden');
            if (advancedBox) advancedBox.classList.add('hidden');
            if (prevBtn) prevBtn.classList.remove('is-selected');
            if (nextBtn) nextBtn.classList.remove('is-selected');
            collapseFaturaAdvanced();

            showQuickActions();
        }

        function collapseFaturaAdvanced() {
            var box = document.getElementById('faturaAdvancedBox');
            if (box) box.classList.add('hidden');
        }

        function showQuickActions() {
            var actions = document.getElementById('faturaQuickActions');
            var invoices = window.__contabaseFaturaOptionsData;
            var autoReference = window.__contabaseFaturaAutoReference;
            if (!actions || !invoices || !invoices.length) {
                if (actions) actions.classList.add('hidden');
                return;
            }

            // Validate that options data belongs to the current card.
            var quickState = document.getElementById('faturaQuickState');
            var currentCard = originId && originId.value ? originId.value : '';
            if (quickState && quickState.dataset.cardId !== currentCard) {
                actions.classList.add('hidden');
                return;
            }

            var currentIdx = -1;
            if (autoReference) {
                for (var i = 0; i < invoices.length; i++) {
                    if (invoices[i].Reference === autoReference) {
                        currentIdx = i;
                        break;
                    }
                }
            }
            if (currentIdx === -1 && invoices.length > 0) {
                currentIdx = 0;
            }

            var prevBtn = document.getElementById('faturaPrevBtn');
            var nextBtn = document.getElementById('faturaNextBtn');
            var prevLabel = document.getElementById('faturaPrevLabel');
            var nextLabel = document.getElementById('faturaNextLabel');
            var hasVisible = false;

            if (currentIdx > 0 && invoices[currentIdx - 1] && invoices[currentIdx - 1].ID) {
                hasVisible = true;
                if (prevBtn) {
                    prevBtn.classList.remove('hidden', 'is-selected');
                    prevBtn.dataset.invoiceId = invoices[currentIdx - 1].ID;
                    prevBtn.dataset.sensitive = invoices[currentIdx - 1].IsSensitive ? 'true' : 'false';
                }
                if (prevLabel) prevLabel.textContent = 'Mover ' + invoices[currentIdx - 1].ReferenceLabel;
            } else if (prevBtn) {
                prevBtn.classList.add('hidden');
                prevBtn.classList.remove('is-selected');
                prevBtn.dataset.invoiceId = '';
                prevBtn.dataset.sensitive = 'false';
            }

            if (currentIdx >= 0 && currentIdx < invoices.length - 1 && invoices[currentIdx + 1] && invoices[currentIdx + 1].ID) {
                hasVisible = true;
                if (nextBtn) {
                    nextBtn.classList.remove('hidden', 'is-selected');
                    nextBtn.dataset.invoiceId = invoices[currentIdx + 1].ID;
                    nextBtn.dataset.sensitive = invoices[currentIdx + 1].IsSensitive ? 'true' : 'false';
                }
                if (nextLabel) nextLabel.textContent = 'Mover ' + invoices[currentIdx + 1].ReferenceLabel;
            } else if (nextBtn) {
                nextBtn.classList.add('hidden');
                nextBtn.classList.remove('is-selected');
                nextBtn.dataset.invoiceId = '';
                nextBtn.dataset.sensitive = 'false';
            }

            if (actions) {
                if (hasVisible) {
                    actions.classList.remove('hidden');
                } else {
                    actions.classList.add('hidden');
                }
            }
        }

        function initFaturaSelector() {
            var selector = document.getElementById('faturaSelector');
            if (!selector) return;
            var offsetInput = document.getElementById('faturaOffset');
            if (!offsetInput) return;
            if (faturaSelectorWeakSet.has(selector)) return;
            faturaSelectorWeakSet.add(selector);

            var prevBtn = document.getElementById('faturaPrevBtn');
            var nextBtn = document.getElementById('faturaNextBtn');
            var toggleAdv = document.getElementById('faturaToggleAdvanced');
            var resetBtn = document.getElementById('faturaResetAuto');
            var advancedBox = document.getElementById('faturaAdvancedBox');
            var select = document.getElementById('faturaSelect');
            var sensitive = document.getElementById('faturaSensitiveAviso');

            if (prevBtn) {
                prevBtn.addEventListener('click', function() {
                    var invId = this.dataset.invoiceId;
                    if (!invId) {
                        console.warn('[ContaBase] Quick action prev: invoice_id vazio ou ausente. Ação ignorada.');
                        return;
                    }
                    var isSens = this.dataset.sensitive === 'true';
                    var label = '';
                    var invoices = window.__contabaseFaturaOptionsData;
                    if (invoices) {
                        var found = invoices.filter(function(o) { return o.ID === invId; })[0];
                        if (found) label = found.ReferenceLabel;
                    }
					var foundStatus = found ? found.Status : '';
					var foundEligible = found ? found.ManualEligible !== false : true;
					applyManualInvoice(invId, label, isSens, foundStatus, foundEligible);
                });
            }

            if (nextBtn) {
                nextBtn.addEventListener('click', function() {
                    var invId = this.dataset.invoiceId;
                    if (!invId) {
                        console.warn('[ContaBase] Quick action next: invoice_id vazio ou ausente. Ação ignorada.');
                        return;
                    }
                    var isSens = this.dataset.sensitive === 'true';
                    var label = '';
                    var invoices = window.__contabaseFaturaOptionsData;
                    if (invoices) {
                        var found = invoices.filter(function(o) { return o.ID === invId; })[0];
                        if (found) label = found.ReferenceLabel;
                    }
					var foundStatus = found ? found.Status : '';
					var foundEligible = found ? found.ManualEligible !== false : true;
					applyManualInvoice(invId, label, isSens, foundStatus, foundEligible);
                });
            }

            if (toggleAdv) {
                toggleAdv.addEventListener('click', function() {
                    var box = document.getElementById('faturaAdvancedBox');
                    if (!box) return;
                    var isHidden = box.classList.contains('hidden');
                    if (isHidden) {
                        box.classList.remove('hidden');
                    } else {
                        box.classList.add('hidden');
                    }
                });
            }

            if (resetBtn) {
                resetBtn.addEventListener('click', function() {
					resetFaturaToAuto(true);
                    updateInvoiceNotice();
                });
            }

            if (select && sensitive) {
                select.addEventListener('change', function() {
                    var selectedOption = select.options[select.selectedIndex];
                    if (selectedOption && selectedOption.value) {
                        var invId = selectedOption.value;
                        var isSens = selectedOption.dataset && selectedOption.dataset.sensitive === 'true';
                        var label = selectedOption.textContent.split(' · ')[0] || '';
						var status = selectedOption.dataset ? selectedOption.dataset.invoiceStatus || '' : '';
						var eligible = !selectedOption.dataset || selectedOption.dataset.manualEligible !== 'false';
						applyManualInvoice(invId, label, isSens, status, eligible);
					} else {
						resetFaturaToAuto(true);
                    }
                });
            }
        }

        initFaturaSelector();

        function loadInvoiceOptions() {
            var quickState = document.getElementById('faturaQuickState');
            if (!quickState) return;
            var select = document.getElementById('faturaSelect');
            if (!originId || !originId.value) return;
            var selector = document.getElementById('faturaSelector');
            if (selector) selector.classList.remove('hidden');

            quickState.dataset.loaded = 'true';
            var previousValue = select ? select.value : '';
            var requestedCardId = originId.value;
            fetch('/cartoes/fatura-destino/' + encodeURIComponent(originId.value) + '?include_options=true&data=' + (dateInput ? dateInput.value || '' : ''), {
                headers: { 'Accept': 'application/json', 'HX-Request': 'true' }
            })
                .then(function(r) { return r.json(); })
                .then(function(payload) {
                    // Race condition guard: ignore response if card changed since request.
                    var currentCard = originId && originId.value ? originId.value : '';
                    if (requestedCardId !== currentCard) return;
                    if (!payload || !payload.options) return;
                    window.__contabaseFaturaOptionsData = payload.options;
                    setFaturaAutoReference(payload.reference, payload.invoice_id);

                    if (select) {
                        select.innerHTML = '';
                        var defaultOption = document.createElement('option');
                        defaultOption.value = '';
                        defaultOption.textContent = 'Automático (fatura do ciclo)';
                        select.appendChild(defaultOption);
                        payload.options.forEach(function(opt) {
                            var option = document.createElement('option');
                            option.value = opt.ID;
                            option.textContent = opt.ReferenceLabel + ' · ' + opt.CycleLabel + ' · ' + opt.FinLabel + ' · vence ' + opt.DueLabel;
							if (opt.IsSensitive) option.dataset.sensitive = 'true';
							option.dataset.invoiceStatus = opt.Status || '';
							option.dataset.manualEligible = opt.ManualEligible === false ? 'false' : 'true';
							if (opt.ManualEligible === false) {
								option.disabled = true;
								option.title = opt.ManualBlock || 'Movimentação bloqueada: esta fatura está integralmente paga.';
							}
                            select.appendChild(option);
                        });
                    }

                    var existing = null;
                    if (previousValue) {
                        existing = payload.options.filter(function(o) { return o.ID === previousValue; })[0];
                    }
                    if (existing && select) {
                        select.value = previousValue;
						applyManualInvoice(existing.ID, existing.ReferenceLabel, existing.IsSensitive, existing.Status, existing.ManualEligible !== false);
					} else {
						resetFaturaToAuto(false);
                    }
                });
        }

        function hideInvoiceSelector() {
            var selector = document.getElementById('faturaSelector');
            if (selector) selector.classList.add('hidden');
        }

        function closeModal() {
            if (ns.closeModal) ns.closeModal();
        }

        function selectOrigin(option) {
            if (!ns.applyOriginSelection) return;

            var kind = option.dataset.originKind;
            var isDest = originMode === 'destination';

            ns.applyOriginSelection(
                {
                    mode: isDest ? 'destination' : 'origin',
                    id: option.dataset.originId,
                    kind: kind,
                    name: option.dataset.originName,
                    icon: option.dataset.originIcon,
                    color: option.dataset.originColor,
                    providerMark: option.dataset.originProviderMark || '',
                    providerLogoURL: option.dataset.originProviderLogo || '',
                    closingDay: option.dataset.closingDay || null,
                    dueDay: option.dataset.dueDay || null,
                    originLabel: isDest ? undefined : (kind === 'cartao' ? 'Cartão de crédito' : (transactionType && transactionType.value === 'receita') ? 'Conta de entrada' : 'Conta de origem')
                },
                {
                    onCardStateCaptured: function(closingDay, dueDay) {
                        selectedCardClosingDay = closingDay;
                        selectedCardDueDay = dueDay;
                    },
                    onCardSelected: function() {
                        if (statusBtn) statusBtn.classList.add('hidden');
                        setPaymentStatus(true);
                    },
                    onAccountSelected: function() {
                        if (statusBtn) statusBtn.classList.remove('hidden');
                        syncPaymentStatusUI();
                    },
                    onInvoiceNoticeUpdate: function() {
                        updateInvoiceNotice();
                    },
                    onCloseModal: function() {
                        closeModal();
                    }
                }
            );
            updateInvoiceNotice();
        }

        function selectCategory(option) {
            if (!ns.applyCategorySelection) return;
            ns.applyCategorySelection(
                {
                    id: option.dataset.categoryId,
                    name: option.dataset.categoryName,
                    icon: option.dataset.categoryIcon,
                    color: option.dataset.categoryColor,
                    type: option.dataset.categoryType || '',
                    limitMax: option.dataset.limitMax || '0',
                    limitSpent: option.dataset.limitSpent || '0'
                },
                {
                    visualMode: 'local-option',
                    onCloseModal: closeModal,
                    onCategoryInputSync: function() {
                        var categoryQueryInput = document.querySelector('#categoriaPicker input[type="text"]');
                        if (categoryQueryInput) {
                            categoryQueryInput.value = option.dataset.categoryName || '';
                            categoryQueryInput.dispatchEvent(new Event('input', { bubbles: true }));
                            categoryQueryInput.dispatchEvent(new Event('change', { bubbles: true }));
                        }
                    }
                }
            );
        }

        window.selectPickerItem = function(id, name, icon, color, type, limitMax, limitSpent) {
            if (!ns.applyCategorySelection) return;
            ns.applyCategorySelection(
                { id: id, name: name, icon: icon, color: color, type: type || undefined, limitMax: limitMax || '0', limitSpent: limitSpent || '0' },
                {
                    visualMode: 'htmx-picker',
                    onRefreshIcons: function() { if (typeof window.refreshIcons === 'function') window.refreshIcons(); }
                }
            );
        };

        window.applyPredictiveSuggestion = function(item) {
            window.__predictiveFormApplyFlag = true;
            if (descriptionInput) {
                descriptionInput.value = item.dataset.description || '';
            }

            if (item.dataset.type) {
                setType(item.dataset.type);
            }

            var originOption = null;
            qsa.querySelectorAll('.origin-option').forEach(function(option) {
                if (option.dataset.originId === item.dataset.accountId && option.dataset.originKind === item.dataset.accountKind) {
                    originOption = option;
                }
            });
            if (originOption) {
                selectOrigin(originOption);
            }

            var categoryOption = null;
            qsa.querySelectorAll('.category-option').forEach(function(option) {
                if (option.dataset.categoryId === item.dataset.categoryId) {
                    categoryOption = option;
                }
            });
            if (categoryOption) {
                selectCategory(categoryOption);
            }

            if (item.dataset.destinationId) {
                var destOption = null;
                qsa.querySelectorAll('.origin-option').forEach(function(option) {
                    if (option.dataset.originId === item.dataset.destinationId) {
                        destOption = option;
                    }
                });
                if (destOption) {
                    var savedMode = originMode;
                    originMode = 'destination';
                    selectOrigin(destOption);
                    originMode = savedMode;
                }
            }

            if (window.__clearPredictiveForm) window.__clearPredictiveForm();
            window.__predictiveFormApplyFlag = false;
        };

        function ensureCategoryForType(type) {
            if (type === 'transferencia') return;
            var expected = ns.expectedCategoryType ? ns.expectedCategoryType(type) : (type === 'receita' ? 'INCOME' : 'EXPENSE');
            if (ns.filterCategoryOptions) ns.filterCategoryOptions(type);
            if (!categoryType || !categoryId) return;
            if (categoryType.value === expected && categoryId.value) return;
            categoryId.value = '';
            categoryType.value = '';
            if (categoryName) {
                categoryName.textContent = 'Selecione uma categoria';
            }
            if (categoryIconWrap && categoryIcon && ns.updateIcon) {
                ns.updateIcon(categoryIconWrap, categoryIcon, 'tag', 'rose');
            }
            var categoryQueryInput = document.querySelector('#categoriaPicker input[type="text"]');
            if (categoryQueryInput) {
                categoryQueryInput.value = '';
                categoryQueryInput.dispatchEvent(new Event('input', { bubbles: true }));
                categoryQueryInput.dispatchEvent(new Event('change', { bubbles: true }));
            }
        }

        function setType(type) {
            if (!ns.applyTransactionType) return;

            ns.applyTransactionType(
                { type: type, currentOriginType: originType ? originType.value : '' },
                {
                    onUpdateTypeLabels: ns.updateTypeLabels || function() {}
                }
            );

            var isTransfer = type === 'transferencia';
            var isIncome = type === 'receita';

            if (isTransfer || isIncome) {
                if (originType && originType.value === 'cartao') {
                    var firstConta = qsa.querySelector ? qsa.querySelector('[data-origin-kind="conta"]') : document.querySelector('[data-origin-kind="conta"]');
                    if (firstConta) firstConta.click();
                }
            }
            if (isTransfer) {
                if (categoryId) { categoryId.value = ''; }
                if (categoryType) categoryType.value = '';
            } else {
                ensureCategoryForType(type);
            }
            updateInvoiceNotice();
            ns.updatePaymentScheduleNotice();
        }

        qsa.querySelectorAll('.origin-option').forEach(function(o) {
            if (originId && o.dataset.originId === originId.value && o.dataset.originKind === 'cartao') {
                selectedCardClosingDay = o.dataset.closingDay || null;
                selectedCardDueDay = o.dataset.dueDay || null;
            }
        });

        (function initStatusToggle() {
            if (originType && originType.value === 'cartao') {
                if (statusBtn) statusBtn.classList.add('hidden');
                setPaymentStatus(true);
            }
        })();

        tabs.forEach(function(t) { t.addEventListener('click', function() { setType(t.dataset.type); }); });
        var origemPicker = findInRoot(root, '#origemPicker');
        if (origemPicker) {
            origemPicker.addEventListener('click', function() {
                originMode = 'origin';
                if (originModalTitle) originModalTitle.textContent = (transactionType && transactionType.value === 'receita') ? 'Conta de entrada' : 'Conta de origem';
                if (cardsModalGroup) cardsModalGroup.classList.toggle('hidden', transactionType && transactionType.value !== 'despesa');
                if (ns.openModal) ns.openModal('origin');
            });
        }
        if (destinationPicker) {
            destinationPicker.addEventListener('click', function() {
                originMode = 'destination';
                if (originModalTitle) originModalTitle.textContent = 'Conta de destino';
                if (cardsModalGroup) cardsModalGroup.classList.add('hidden');
                if (ns.openModal) ns.openModal('origin');
            });
        }

        qsa.querySelectorAll('.origin-option').forEach(function(o) { o.addEventListener('click', function() { selectOrigin(o); }); });
        qsa.querySelectorAll('.category-option').forEach(function(o) { o.addEventListener('click', function() { selectCategory(o); }); });
        if (valueInput) {
            valueInput.addEventListener('input', function() {
                if (ns.updateInstallmentsSummary) ns.updateInstallmentsSummary();
            });
        }
        if (dateInput) {
            dateInput.addEventListener('change', function() {
                updateInvoiceNotice();
                ns.updatePaymentScheduleNotice();
            });
        }

        setType((transactionType && transactionType.value) || 'despesa');
        syncPaymentStatusUI();
        ns.updatePaymentScheduleNotice();
        var csrfInput = findInRoot(root, '#csrfToken');
        if (csrfInput && typeof csrfToken === 'function') csrfInput.value = csrfToken();
        if (typeof window.refreshIcons === 'function') window.refreshIcons();

        var seriesModalEnhanced = window.__contabaseSeriesModalEnhanced || (window.__contabaseSeriesModalEnhanced = new WeakSet());
        var lastSeriesScopeFocus = null;
        var lastSeriesDeleteFocus = null;

        function isValidSeriesScope(scope) {
            return scope === 'single' || scope === 'future' || scope === 'all';
        }

        function selectedSeriesScope(modal, inputName) {
            var checked = modal ? modal.querySelector('input[name="' + inputName + '"]:checked') : null;
            return checked && isValidSeriesScope(checked.value) ? checked.value : '';
        }

        function htmxClient() {
            if (window.htmx && typeof window.htmx.ajax === 'function') return window.htmx;
            if (typeof htmx !== 'undefined' && htmx && typeof htmx.ajax === 'function') return htmx;
            return null;
        }

        function deleteSeriesTransactionAndRefresh(txId, scope, returnContext) {
            var client = htmxClient();
            if (!client || !txId) {
                if (typeof window.deleteTransactionAndRefresh === 'function') {
                    window.deleteTransactionAndRefresh(txId, scope);
                }
                return;
            }
            var originSuffix = returnContext === 'notificacoes' ? '&origem=notificacoes' : '';
            if (returnContext === 'notificacoes') {
                // The Notifications page has no #tx-{id} row. The server answers
                // with HX-Refresh; keep the request scoped to the same endpoint.
                client.ajax('DELETE', '/transacoes/' + txId + '?escopo=' + scope + originSuffix, { swap: 'none' });
                return;
            }
            if (scope !== 'single') {
                client.ajax('DELETE', '/transacoes/' + txId + '?escopo=' + scope, { swap: 'none' });
                return;
            }
            client.ajax('DELETE', '/transacoes/' + txId + '?escopo=' + scope, {
                target: '#tx-' + txId,
                swap: 'delete'
            });
        }

        function initSeriesModals(form) {
            if (!form || form.dataset.seriesEdit !== 'true') return;
            if (seriesModalEnhanced.has(form)) return;
            seriesModalEnhanced.add(form);

            var scopeModal = document.getElementById('seriesScopeModal');
            var deleteModal = document.getElementById('seriesDeleteModal');
            if (scopeModal) bindDialogFocus(scopeModal);
            if (deleteModal) bindDialogFocus(deleteModal);
            var scopeInput = document.getElementById('escopoEdicao');
            var deleteOpenButton = form.querySelector('[data-series-delete-open]');
            var scopeCancel = scopeModal ? scopeModal.querySelector('[data-series-scope-cancel]') : null;
            var scopeConfirm = scopeModal ? scopeModal.querySelector('[data-series-scope-confirm]') : null;
            var deleteCancel = deleteModal ? deleteModal.querySelector('[data-series-delete-cancel]') : null;
            var deleteConfirm = deleteModal ? deleteModal.querySelector('[data-series-delete-confirm]') : null;

            function shouldAskScope(event) {
                return event.target === form && form.dataset.seriesEdit === 'true' && !form.dataset.scopeConfirmed;
            }

            function openScopeModal() {
                lastSeriesScopeFocus = ns.rememberActiveElement ? ns.rememberActiveElement() : null;
                if (ns.showSeriesModal) ns.showSeriesModal(scopeModal, 'form-lancamento:series-scope', 'escopo_choice');
            }

            function closeScopeModal(restore) {
                if (ns.hideSeriesModal) ns.hideSeriesModal(scopeModal, restore === false ? null : lastSeriesScopeFocus);
                lastSeriesScopeFocus = null;
            }

            function openDeleteModal() {
                lastSeriesDeleteFocus = ns.rememberActiveElement ? ns.rememberActiveElement() : null;
                if (deleteModal) delete deleteModal.dataset.submitting;
                if (deleteConfirm) deleteConfirm.disabled = false;
                if (ns.showSeriesModal) ns.showSeriesModal(deleteModal, 'form-lancamento:series-delete', 'delete_choice');
            }

            function closeDeleteModal(restore) {
                if (ns.hideSeriesModal) ns.hideSeriesModal(deleteModal, restore === false ? null : lastSeriesDeleteFocus);
                lastSeriesDeleteFocus = null;
            }

            window.closeLancamentoSeriesScopeModal = closeScopeModal;
            window.closeLancamentoSeriesDeleteModal = closeDeleteModal;

            form.addEventListener('htmx:confirm', function(event) {
                if (!shouldAskScope(event)) return;
                event.preventDefault();
                openScopeModal();
            });

            form.addEventListener('submit', function(event) {
                if (!shouldAskScope(event)) return;
                event.preventDefault();
                openScopeModal();
            });

            if (scopeModal) {
                scopeModal.addEventListener('click', function(event) {
                    if (event.target === scopeModal) closeScopeModal();
                });
            }
            if (deleteModal) {
                deleteModal.addEventListener('click', function(event) {
                    if (event.target === deleteModal) closeDeleteModal();
                });
            }
            if (scopeCancel) scopeCancel.addEventListener('click', function() { closeScopeModal(); });
            if (deleteCancel) deleteCancel.addEventListener('click', function() { closeDeleteModal(); });
            if (deleteOpenButton) deleteOpenButton.addEventListener('click', openDeleteModal);

            if (scopeConfirm) {
                scopeConfirm.addEventListener('click', function() {
                    var scope = selectedSeriesScope(scopeModal, 'escopo_choice');
                    if (!scope || !scopeInput) return;
                    scopeInput.value = scope;
                    form.dataset.scopeConfirmed = 'true';
                    closeScopeModal(false);
                    form.requestSubmit();
                });
            }

            if (deleteConfirm) {
                deleteConfirm.addEventListener('click', function() {
                    if (!deleteModal || deleteModal.dataset.submitting === 'true') return;
                    var scope = selectedSeriesScope(deleteModal, 'delete_choice');
                    if (!scope) return;
                    var transactionID = deleteConfirm.dataset.transactionId || '';
                    var returnInvoiceID = deleteConfirm.dataset.returnInvoiceId || '';
                    deleteModal.dataset.submitting = 'true';
                    deleteConfirm.disabled = true;
                    closeDeleteModal(false);
                    if (deleteConfirm.dataset.returnInvoice === 'true' && returnInvoiceID) {
                        if (window.htmx && typeof window.htmx.ajax === 'function') {
                            window.htmx.ajax('DELETE', '/transacoes/' + transactionID + '?escopo=' + scope + '&invoice_id=' + returnInvoiceID + '&from_sheet=1', { swap: 'none' });
                        }
                    } else {
                        deleteSeriesTransactionAndRefresh(transactionID, scope, form.dataset.returnContext);
                    }
                    if (typeof window.closeBottomSheet === 'function') window.closeBottomSheet();
                });
            }
        }

        initSeriesModals(formEl);

        if (formEl.dataset.contactValidationEnhanced !== 'true') {
            formEl.dataset.contactValidationEnhanced = 'true';
            formEl.addEventListener('submit', function(event) {
                if (ns.validateContactSelection && !ns.validateContactSelection()) {
                    event.preventDefault();
                    event.stopImmediatePropagation();
                }
            }, true);
        }
        if (formEl.dataset.transferValidationEnhanced !== 'true') {
            formEl.dataset.transferValidationEnhanced = 'true';
            formEl.addEventListener('submit', function(event) {
                if (ns.validateTransferAccounts && !ns.validateTransferAccounts()) {
                    event.preventDefault();
                    event.stopImmediatePropagation();
                }
            }, true);
        }
        var isEdit = formEl.hasAttribute('hx-put');
        var canFocusValue = window.matchMedia && window.matchMedia('(pointer: fine)').matches;
        if (valueInput && !isEdit && canFocusValue) {
            window.setTimeout(function() {
                valueInput.focus({ preventScroll: true });
                if (valueInput.value) valueInput.setSelectionRange(valueInput.value.length, valueInput.value.length);
            }, 220);
        }
    };

    document.addEventListener('DOMContentLoaded', function() {
        initDetailsToggle(document);
        initContactCombobox(document);
        initInstallmentRecurrenceVisuals(document);
        ns.initPaymentStatusControls(document);
        ns.initFormModals(document);
        ns.initFormWiring(document);
    });
    document.body.addEventListener('htmx:afterSwap', function(event) {
        var target = (event && event.detail && event.detail.target) || document;
        initDetailsToggle(target);
        initContactCombobox(target);
        initInstallmentRecurrenceVisuals(target);
        ns.initPaymentStatusControls(target);
        ns.initFormModals(target);
        ns.initFormWiring(target);
    });

    // --- Autofocus valor input ao abrir form ---
    function focusValorInput(root) {
        var amountInput = root.querySelector ? root.querySelector('#valor') : null;
        if (!amountInput) return;
        if (document.activeElement && document.activeElement !== document.body && document.activeElement.tagName !== 'BODY') return;
        if (document.getElementById('formModalBackdrop') && !document.getElementById('formModalBackdrop').classList.contains('hidden')) return;
        if (document.getElementById('picker-modal-container') && document.getElementById('picker-modal-container').children.length > 0) return;
        requestAnimationFrame(function() {
            amountInput.focus({ preventScroll: true });
            var v = amountInput.value || '';
            if (v === '' || v === '0,00' || v === 'R$ 0,00') {
                try { amountInput.select(); } catch (_) {}
            }
        });
    }

    document.body.addEventListener('htmx:afterSwap', function(e) {
        if (!e.detail || !e.detail.target) return;
        if (e.detail.target.id !== 'bottom-sheet-container') return;
        focusValorInput(e.detail.target);
    });

    // A single visible date field backs the edit-payment confirmation: the
    // request payload is swapped right before htmx sends it so the backend
    // keeps receiving the original competence/due date plus payment_date.
    document.body.addEventListener('htmx:configRequest', function(event) {
        ns.applyEditPaymentSwap(event);
    });
})();
