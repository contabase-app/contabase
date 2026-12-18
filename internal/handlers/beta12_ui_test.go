package handlers

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestB12UserLancamentosControlsAndReadOnlySheet(t *testing.T) {
	userHandler := TransactionHandler{Role: "USER"}
	eligible := TransactionRow{
		ID: "b12-pending-eligible", Description: "Conta de luz", Type: "EXPENSE",
		PaymentStatus: "pending", PaymentTone: "warning", PaymentIcon: "clock",
		PaymentTitle: "Pendente — toque para marcar como pago", IsPending: true,
		AccountType: "CHECKING", PaymentAccountID: "checking", AccountName: "Conta",
		AmountDisplay: "- R$ 100,00",
	}
	userHandler.applyOperationalPresentationToRow(&eligible)
	eligibleHTML := renderLancamentoRowHTML(t, eligible)
	for _, want := range []string{`data-payment-confirm`, `data-payment-id="b12-pending-eligible"`, `Ver detalhes:`, `id="tx-b12-pending-eligible"`} {
		if !strings.Contains(eligibleHTML, want) {
			t.Fatalf("eligible USER row missing %q: %s", want, eligibleHTML)
		}
	}
	for _, want := range []string{`data-swipe-right-payment-confirm="true"`, `data-swipe-bg-right`} {
		if !strings.Contains(eligibleHTML, want) {
			t.Fatalf("eligible USER row missing pay swipe %q: %s", want, eligibleHTML)
		}
	}
	for _, forbidden := range []string{`data-row-delete`, `data-tx-checkbox`, `data-tx-id=`, `data-swipe-bg-left`, `Editar lançamento:`, `aria-label="Editar`, `aria-label="Excluir`} {
		if strings.Contains(eligibleHTML, forbidden) {
			t.Fatalf("eligible USER row exposed %q: %s", forbidden, eligibleHTML)
		}
	}

	paid := TransactionRow{
		ID: "b12-paid-user", Description: "Pago", Type: "EXPENSE",
		PaymentStatus: "paid", PaymentTone: "success", PaymentIcon: "check-circle-2",
		PaymentTitle: "Pago — toque para remover pagamento",
		AccountType:  "CHECKING", PaymentAccountID: "checking",
		AmountDisplay: "- R$ 100,00", PaidAtDisplay: "14/07/2026",
	}
	userHandler.applyOperationalPresentationToRow(&paid)
	paidHTML := renderLancamentoRowHTML(t, paid)
	for _, want := range []string{`class="tx-status tx-status-success ui-row__status"`, `Pago`, `id="tx-b12-paid-user"`} {
		if !strings.Contains(paidHTML, want) {
			t.Fatalf("paid USER row missing %q: %s", want, paidHTML)
		}
	}
	for _, forbidden := range []string{`data-payment-confirm`, `hx-post="/transacoes/b12-paid-user/status-pagamento"`, `data-swipe-right-url`, `data-swipe-right-payment-confirm`, `data-swipe-bg-right`, `data-row-delete`, `data-tx-checkbox`} {
		if strings.Contains(paidHTML, forbidden) {
			t.Fatalf("paid USER row exposed %q: %s", forbidden, paidHTML)
		}
	}

	ineligible := TransactionRow{
		ID: "b12-card-pending", Description: "Compra cartão", Type: "EXPENSE",
		PaymentStatus: "pending", PaymentTone: "warning", PaymentIcon: "clock",
		PaymentTitle: "Pendente — toque para marcar como pago", IsPending: true,
		AccountType: "CREDIT_CARD", PaymentAccountID: "card", HasInvoiceLink: true,
	}
	userHandler.applyOperationalPresentationToRow(&ineligible)
	ineligibleHTML := renderLancamentoRowHTML(t, ineligible)
	if strings.Contains(ineligibleHTML, `data-payment-confirm`) || strings.Contains(ineligibleHTML, `data-swipe-right-payment-confirm`) {
		t.Fatalf("ineligible USER row exposed payment action: %s", ineligibleHTML)
	}

	archived := TransactionRow{
		ID: "b12-archived-pending", Description: "Conta arquivada", Type: "EXPENSE",
		PaymentStatus: "pending", PaymentTone: "warning", PaymentIcon: "clock",
		PaymentTitle: "Pendente — toque para marcar como pago", IsPending: true,
		AccountType: "CHECKING", AccountArchived: true, PaymentAccountID: "archived",
	}
	userHandler.applyOperationalPresentationToRow(&archived)
	archivedHTML := renderLancamentoRowHTML(t, archived)
	if strings.Contains(archivedHTML, `data-payment-confirm`) || strings.Contains(archivedHTML, `data-swipe-right-payment-confirm`) {
		t.Fatalf("archived USER row exposed payment action: %s", archivedHTML)
	}

	transfer := TransactionRow{
		ID: "b12-transfer-pending", Description: "Transferência", Type: "TRANSFER",
		PaymentStatus: "pending", PaymentTone: "warning", PaymentIcon: "arrow-left-right",
		PaymentTitle: "Pendente", IsPending: true, AccountType: "CHECKING",
		PaymentAccountID: "checking", DestinationAccountName: "Poupança",
	}
	userHandler.applyOperationalPresentationToRow(&transfer)
	transferHTML := renderLancamentoRowHTML(t, transfer)
	if strings.Contains(transferHTML, `data-payment-confirm`) {
		t.Fatalf("USER transfer row exposed confirmation: %s", transferHTML)
	}

	listHTML := renderLancamentosListHTML(t, LancamentosData{HideBulk: true, Transactions: []TransactionRow{eligible}})
	for _, forbidden := range []string{`data-bulk-toggle-mode`, `data-bulk-bar`, `data-bulk-select`, `data-tx-checkbox`, `data-row-delete`} {
		if strings.Contains(listHTML, forbidden) {
			t.Fatalf("USER list exposed bulk/delete control %q: %s", forbidden, listHTML)
		}
	}
	if !strings.Contains(listHTML, `confirmar o pagamento/recebimento`) {
		t.Fatalf("USER swipe hint missing restricted text: %s", listHTML)
	}

	adminHandler := TransactionHandler{Role: "ADMIN"}
	adminPending := TransactionRow{ID: "b12-admin-pending", Description: "Admin", Type: "EXPENSE", PaymentStatus: "pending", PaymentTone: "warning", PaymentIcon: "clock", PaymentTitle: "Pendente", IsPending: true, AccountType: "CREDIT_CARD", PaymentAccountID: "card"}
	adminHandler.applyOperationalPresentationToRow(&adminPending)
	adminHTML := renderLancamentoRowHTML(t, adminPending)
	for _, want := range []string{`data-row-delete="b12-admin-pending"`, `data-tx-checkbox`, `data-payment-confirm`, `data-swipe-bg-left`} {
		if !strings.Contains(adminHTML, want) {
			t.Fatalf("ADMIN row lost existing control %q: %s", want, adminHTML)
		}
	}
}

func TestB12UserContasControls(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(projectRoot(), "templates/pages/contas.html"))
	if err != nil {
		t.Fatal(err)
	}
	tpl := template.Must(template.New("contas").Funcs(template.FuncMap{
		"assetPath": func(path string) string { return path },
	}).Parse(string(raw)))
	render := func(data ContasData) string {
		var buf bytes.Buffer
		if err := tpl.ExecuteTemplate(&buf, "contas-list", data); err != nil {
			t.Fatalf("render contas-list: %v", err)
		}
		return buf.String()
	}
	eligible := PendingItemRow{
		ID: "b12-pay-eligible", Description: "Energia", Amount: 10000, AmountMoney: MoneyMinor(10000),
		DueDate: "10/07/2026", AccountName: "Conta", AccountType: "CHECKING",
		StatusIcon: "clock", StatusTone: "warning", StatusTitle: "Pendente",
		PaymentAccountID: "checking",
	}
	ineligible := PendingItemRow{
		ID: "b12-pay-card", Description: "Cartão", Amount: 10000, AmountMoney: MoneyMinor(10000),
		DueDate: "10/07/2026", AccountName: "Cartão", AccountType: "CREDIT_CARD",
		StatusIcon: "credit-card", StatusTone: "warning", StatusTitle: "Pendente",
		PaymentAccountID: "card", IsProtected: true,
	}
	transfer := PendingItemRow{
		ID: "b12-transfer", Description: "Transferência", Amount: 10000, AmountMoney: MoneyMinor(10000),
		DateLabel: "10/07/2026", AccountName: "Conta", DestinationAccountName: "Poupança",
		IsTransfer: true, StatusIcon: "arrow-left-right", StatusTone: "warning", StatusTitle: "Pendente",
	}
	data := ContasData{Aba: "pagar", Payables: []PendingItemRow{eligible, ineligible}}
	(&ContasHandler{Role: "USER"}).applyOperationalPresentation(&data)
	if data.Payables[0].DisablePayment || !data.Payables[1].DisablePayment {
		t.Fatalf("payable eligibility flags = %+v", data.Payables)
	}
	html := render(data)
	if strings.Count(html, `data-payment-confirm`) != 1 {
		t.Fatalf("USER payables should expose exactly one payment confirmation: %s", html)
	}
	for _, forbidden := range []string{`data-swipe-left-url`, `data-swipe-bg-left`, `aria-label="Editar`, `pencil`, `para excluir`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("USER contas exposed %q: %s", forbidden, html)
		}
	}
	for _, want := range []string{`id="tx-b12-pay-eligible"`, `data-swipe-right-payment-confirm="true"`, `confirmar pagamento/recebimento`} {
		if !strings.Contains(html, want) {
			t.Fatalf("USER contas missing %q: %s", want, html)
		}
	}

	transferData := ContasData{Aba: "transferir", Transfers: []PendingItemRow{transfer}}
	(&ContasHandler{Role: "USER"}).applyOperationalPresentation(&transferData)
	transferHTML := render(transferData)
	for _, forbidden := range []string{`data-payment-confirm`, `data-swipe-row`, `data-swipe-left-url`, `data-swipe-bg-left`, `data-swipe-bg-right`, `aria-label="Editar`, `pencil`} {
		if strings.Contains(transferHTML, forbidden) {
			t.Fatalf("USER transfer row exposed %q: %s", forbidden, transferHTML)
		}
	}
	if !strings.Contains(transferHTML, `id="transfer-b12-transfer"`) || !strings.Contains(transferHTML, `Ver detalhes da transferência`) {
		t.Fatalf("USER transfer row lost read-only details navigation: %s", transferHTML)
	}
}

func TestB12FaturasPermissionsByIdRole(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	data, err := buildFaturaDataForInvoice(db, "ws-test", "invoice-2026-08", "desc")
	if err != nil {
		t.Fatal(err)
	}
	if data.PartialPaymentRequestID == "" {
		t.Fatal("partial payment request identity missing")
	}
	userData := data
	(FaturasHandler{WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}).applyRoleToFaturaData(&userData)
	if !userData.CanAttemptPayment || userData.CanMutateItems || !userData.HideRefundActions {
		t.Fatalf("USER fatura flags = attempt:%v mutate:%v hideRefund:%v", userData.CanAttemptPayment, userData.CanMutateItems, userData.HideRefundActions)
	}
	if !userData.PartialPaymentRequiresKey || userData.PartialPaymentWorkspaceID != "ws-test" || userData.PartialPaymentActorID != "user-test" {
		t.Fatalf("USER partial identity metadata = %+v", userData)
	}
	userSummary := renderInvoiceSummaryForStageC(t, userData)
	for _, want := range []string{
		`Quitar fatura`, `Pagamento parcial`, `id="invoice-partial-payment-modal"`,
		`name="request_id" value="` + userData.PartialPaymentRequestID + `"`,
		`data-partial-payment-workspace="ws-test"`,
		`data-partial-payment-actor="user-test"`,
		`data-partial-payment-invoice="invoice-2026-08"`,
		`data-partial-payment-requires-key="true"`,
		`data-partial-payment-pending-notice`,
		`data-partial-payment-reset`,
		`hx-sync="this:drop"`,
	} {
		if !strings.Contains(userSummary, want) {
			t.Fatalf("USER fatura summary missing %q", want)
		}
	}
	for _, forbidden := range []string{`hx-get="/cartoes/faturas/reembolso`, `<span>Reembolso geral</span>`} {
		if strings.Contains(userSummary, forbidden) {
			t.Fatalf("USER fatura summary exposed %q", forbidden)
		}
	}

	managerData := data
	(FaturasHandler{WorkspaceID: "ws-test", UserID: "user-test", Role: "MANAGER"}).applyRoleToFaturaData(&managerData)
	if !managerData.CanAttemptPayment || !managerData.CanMutateItems || managerData.HideRefundActions {
		t.Fatalf("MANAGER fatura flags = attempt:%v mutate:%v hideRefund:%v", managerData.CanAttemptPayment, managerData.CanMutateItems, managerData.HideRefundActions)
	}
	if managerData.PartialPaymentRequiresKey {
		t.Fatal("MANAGER partial identity should preserve keyless compatibility")
	}
	managerSummary := renderInvoiceSummaryForStageC(t, managerData)
	for _, want := range []string{`Reembolso geral`, `hx-get="/cartoes/faturas/reembolso?invoice_id=invoice-2026-08"`, `name="request_id" value="` + managerData.PartialPaymentRequestID + `"`, `data-partial-payment-requires-key="false"`} {
		if !strings.Contains(managerSummary, want) {
			t.Fatalf("MANAGER fatura summary missing %q", want)
		}
	}

	rowsData := stageDInvoiceData()
	userRows := rowsData
	(FaturasHandler{Role: "USER"}).applyRoleToFaturaData(&userRows)
	userRowsHTML := renderInvoiceTransactionsForStageD(t, userRows)
	for _, forbidden := range []string{`data-swipe-row`, `data-tx-id`, `mover-fatura`, `/reembolso`, `Gerenciar reembolsos`} {
		if strings.Contains(userRowsHTML, forbidden) {
			t.Fatalf("USER invoice rows exposed %q: %s", forbidden, userRowsHTML)
		}
	}
	if !strings.Contains(userRowsHTML, `hx-get="/transacoes/tx-a/editar?invoice_id=invoice-stage-d"`) {
		t.Fatal("USER invoice row lost read-only detail navigation")
	}
	managerRows := rowsData
	(FaturasHandler{Role: "MANAGER"}).applyRoleToFaturaData(&managerRows)
	managerRowsHTML := renderInvoiceTransactionsForStageD(t, managerRows)
	for _, want := range []string{`data-swipe-row="true"`, `mover-fatura`, `/reembolso`} {
		if !strings.Contains(managerRowsHTML, want) {
			t.Fatalf("MANAGER invoice rows lost %q", want)
		}
	}
}

func TestB12ReadOnlyTransactionSheetAndPaymentModal(t *testing.T) {
	tpl := manualInvoiceTemplateForTest(t)
	data := FormTransacaoData{
		IsEdit:                      true,
		EditID:                      "b12-readonly",
		ReadOnly:                    true,
		TipoInicial:                 "despesa",
		StatusInicial:               "pending",
		ValorPreenchido:             "R$ 100,00",
		DescricaoPreenchida:         "Despesa somente leitura",
		DataPreenchida:              "2026-07-10",
		OrigemNome:                  "Conta Corrente",
		PaymentAccountName:          "Conta Corrente",
		PaymentAccountID:            "checking",
		PaymentAccountChangeAllowed: true,
		PaymentType:                 "EXPENSE",
		PaymentDescription:          "Despesa somente leitura",
		PaymentAmountDisplay:        "- R$ 100,00",
		CanSettleAction:             true,
		CanUploadAttachment:         true,
		CategoriaNome:               "Despesa",
		AnotacoesPreenchidas:        "Nota preservada",
		AuditCreatedBy:              "Admin",
		AuditUpdatedAt:              "10/07/2026 12:00",
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "form-lancamento", data); err != nil {
		t.Fatalf("render read-only form: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`Detalhes do lançamento`, `Consulta somente leitura para o seu perfil.`,
		`data-readonly-transaction="b12-readonly"`, `data-payment-confirm`,
		`Confirmar pagamento`, `hx-post="/transacoes/b12-readonly/anexo"`,
		`Anexar comprovante`, `Nota preservada`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("read-only sheet missing %q: %s", want, html)
		}
	}
	for _, forbidden := range []string{`id="lancamentoSubmit"`, `hx-put=`, `>Salvar<`, `>Excluir<`, `data-series-delete-open`, `id="valor"`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("read-only sheet exposed %q: %s", forbidden, html)
		}
	}

	withAttachment := data
	withAttachment.CanUploadAttachment = false
	withAttachment.CanViewAttachment = true
	withAttachment.AttachmentViewURL = "/transacoes/b12-readonly/anexo"
	withAttachment.AttachmentDownloadURL = "/transacoes/b12-readonly/anexo?download=1"
	var attachBuf bytes.Buffer
	if err := tpl.ExecuteTemplate(&attachBuf, "form-lancamento", withAttachment); err != nil {
		t.Fatalf("render read-only form with attachment: %v", err)
	}
	attachHTML := attachBuf.String()
	if !strings.Contains(attachHTML, `Baixar anexo`) || strings.Contains(attachHTML, `type="file"`) {
		t.Fatalf("existing attachment must be read-only without upload: %s", attachHTML)
	}

	// Handler-level role decision: USER receives read-only; MANAGER receives edit.
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-detail", f.admin, f.checking, "", "EXPENSE", 1000, "pending", txDate, "Detalhe", f.expenseCategory, "", "")
	for _, tc := range []struct {
		role      string
		want      []string
		forbidden []string
	}{
		{"USER", []string{`Detalhes do lançamento`, `Confirmar pagamento`, `hx-post="/transacoes/b12-detail/anexo"`}, []string{`id="lancamentoSubmit"`, `hx-put=`, `>Excluir<`}},
		{"MANAGER", []string{`Editar lançamento`, `id="lancamentoSubmit"`, `hx-put="/transacoes/b12-detail"`, `>Excluir<`}, []string{`Detalhes do lançamento`}},
	} {
		h := TransactionHandler{DB: db, Templates: tpl, WorkspaceID: f.ws, UserID: f.user, Role: tc.role}
		rr := httptest.NewRecorder()
		h.HandleDetalheTransacao(rr, httptest.NewRequest(http.MethodGet, "/transacoes/b12-detail", nil), "b12-detail")
		if rr.Code != http.StatusOK {
			t.Fatalf("%s detail status=%d", tc.role, rr.Code)
		}
		for _, want := range tc.want {
			if !strings.Contains(rr.Body.String(), want) {
				t.Fatalf("%s detail missing %q", tc.role, want)
			}
		}
		for _, forbidden := range tc.forbidden {
			if strings.Contains(rr.Body.String(), forbidden) {
				t.Fatalf("%s detail exposed %q", tc.role, forbidden)
			}
		}
	}

	shellRaw, err := os.ReadFile(filepath.Join(projectRoot(), "templates/components/app_shell.html"))
	if err != nil {
		t.Fatal(err)
	}
	shellTpl := template.Must(template.New("shell").Funcs(withAppShellTestFuncs(template.FuncMap{
		"assetPath": func(path string) string { return path },
	})).Parse(string(shellRaw)))
	renderShell := func(canSchedule bool) string {
		var out bytes.Buffer
		if err := shellTpl.ExecuteTemplate(&out, "app-v2-shared-overlays", struct{ AppShellAccess }{AppShellAccess: AppShellAccess{CanSchedulePayments: canSchedule}}); err != nil {
			t.Fatalf("render shared overlays: %v", err)
		}
		return out.String()
	}
	userShell := renderShell(false)
	for _, forbidden := range []string{`name="payment_action" value="scheduled"`, `value="clear_schedule"`, `Remover agendamento ativo`} {
		if strings.Contains(userShell, forbidden) {
			t.Fatalf("USER payment modal exposed scheduling %q", forbidden)
		}
	}
	if !strings.Contains(userShell, `id="payment-confirm-date"`) || !strings.Contains(userShell, `id="payment-account-select"`) {
		t.Fatal("USER payment modal lost date/account contract")
	}
	managerShell := renderShell(true)
	for _, want := range []string{`name="payment_action" value="scheduled"`, `value="clear_schedule"`} {
		if !strings.Contains(managerShell, want) {
			t.Fatalf("MANAGER payment modal lost %q", want)
		}
	}
}

func TestB12NotificationCanPayUsesSettleAndEligibility(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	yesterday := time.Now().Add(-48 * time.Hour).Unix()
	insertB12Transaction(t, f, "b12-notif-checking", f.admin, f.checking, "", "EXPENSE", 1000, "pending", yesterday, "Vencida", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-notif-invest", f.admin, f.investment, "", "EXPENSE", 1000, "pending", yesterday, "Investimento", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-notif-archived", f.admin, f.archived, "", "EXPENSE", 1000, "pending", yesterday, "Arquivada", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-notif-card", f.admin, f.card, "", "EXPENSE", 1000, "pending", yesterday, "Cartão", f.expenseCategory, "", "")
	h := NotificacoesHandler{DB: db, WorkspaceID: f.ws, UserID: f.user, CanReadTransactions: true, CanSettleTransactions: true}
	items := h.pendingOverdueExpenses()
	byID := map[string]NotificationItem{}
	for _, item := range items {
		byID[item.TargetID] = item
	}
	if item, ok := byID["b12-notif-checking"]; !ok || !item.CanPay {
		t.Fatalf("eligible notification CanPay = %+v", item)
	}
	for _, id := range []string{"b12-notif-invest", "b12-notif-archived", "b12-notif-card"} {
		if item, ok := byID[id]; !ok || item.CanPay {
			t.Fatalf("ineligible notification %s exposed CanPay: %+v", id, item)
		}
	}
	restricted := h
	restricted.CanSettleTransactions = false
	restricted.CanUpdatePaymentStatus = false
	for _, item := range restricted.pendingOverdueExpenses() {
		if item.CanPay {
			t.Fatalf("notification exposed CanPay without settle permission: %+v", item)
		}
	}

	// ADMIN/MANAGER retain the pre-existing shortcut: non-card overdue
	// expenses remain payable even when outside USER operational eligibility.
	managerHandler := NotificacoesHandler{DB: db, WorkspaceID: f.ws, UserID: f.manager, CanReadTransactions: true, CanUpdatePaymentStatus: true, CanSettleTransactions: true}
	managerItems := map[string]NotificationItem{}
	for _, item := range managerHandler.pendingOverdueExpenses() {
		managerItems[item.TargetID] = item
	}
	for _, id := range []string{"b12-notif-checking", "b12-notif-invest", "b12-notif-archived"} {
		if item, ok := managerItems[id]; !ok || !item.CanPay {
			t.Fatalf("MANAGER notification %s lost legacy CanPay: %+v", id, item)
		}
	}
	if item, ok := managerItems["b12-notif-card"]; !ok || item.CanPay {
		t.Fatalf("MANAGER credit-card notification exposed CanPay: %+v", item)
	}
}

func TestB12ArchivedAccountProtectedAcrossSurfaces(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-archived-surface", f.admin, f.archived, "", "EXPENSE", 1000, "pending", txDate, "Arquivada superfície", f.expenseCategory, "", "")
	items, err := queryPendingItems(db, f.ws, "EXPENSE", false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID != "b12-archived-surface" {
			continue
		}
		found = true
		if !item.IsProtected {
			t.Fatal("archived source was not protected in pending items query")
		}
		data := ContasData{Aba: "pagar", Payables: []PendingItemRow{item}}
		(&ContasHandler{Role: "USER"}).applyOperationalPresentation(&data)
		if !data.Payables[0].DisablePayment {
			t.Fatal("archived source exposed USER payment action in contas")
		}
	}
	if !found {
		t.Fatal("archived pending transaction not found")
	}
}

func TestB12AppShellPermissionsExposeSettleAndSchedule(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	userAccess := QueryAppShellAccess(db, f.ws, f.user, false)
	if !userAccess.CanSettleTransactions || userAccess.CanUpdateTransactions || userAccess.CanDeleteTransactions || userAccess.CanSchedulePayments {
		t.Fatalf("USER app shell access = %+v", userAccess)
	}
	managerAccess := QueryAppShellAccess(db, f.ws, f.manager, false)
	if !managerAccess.CanSettleTransactions || !managerAccess.CanUpdateTransactions || !managerAccess.CanDeleteTransactions || !managerAccess.CanSchedulePayments {
		t.Fatalf("MANAGER app shell access = %+v", managerAccess)
	}
	missing := QueryAppShellAccess(db, f.ws, "missing-user", false)
	if missing.CanSettleTransactions || missing.CanUpdateTransactions || missing.CanDeleteTransactions || missing.CanSchedulePayments {
		t.Fatalf("missing membership received access: %+v", missing)
	}
}
