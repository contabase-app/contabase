package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// metasCardFor devolve o card do limite da categoria indicada.
func metasCardFor(t *testing.T, data MetasData, categoryID string) LimiteCard {
	t.Helper()
	for _, card := range data.Limites {
		if card.CategoryID == categoryID {
			return card
		}
	}
	t.Fatalf("limit card for category %q not found", categoryID)
	return LimiteCard{}
}

// metasMonthDate devolve o instante de meio-dia UTC do dia informado no mês
// corrente — padrão estável de semeadura usado pelos testes de /metas.
func metasMonthDate(now time.Time, day int) int64 {
	return CivilDateToLegacyUnixNoonUTC(MustCivilDate(fmt.Sprintf("%04d-%02d-%02d", now.Year(), now.Month(), day)))
}

func metasMonthDateOutside(now time.Time, day int) int64 {
	return time.Unix(metasMonthDate(now, day), 0).UTC().AddDate(0, -1, 0).Unix()
}

// Cenário obrigatório da regra de negócio: metas simultâneas em categoria
// pai e filha. Cada meta mantém o consumo individual próprio; o resumo
// consolidado soma cada lançamento elegível exatamente uma vez.
func TestMetasConsolidatedSpendUnionMandatoryScenario(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	base := seedF1Base(t, db, "ws-metas-union")
	pai := base.category
	acougue := base.category + "-acougue"
	padaria := base.category + "-padaria"
	addF1Category(t, db, acougue, base.ws, pai)
	addF1Category(t, db, padaria, base.ws, pai)

	now := appTime(time.Now())
	addF1Tx(t, db, f1TxSeed{ID: "u-pai", WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: pai, Type: "EXPENSE", Amount: 2500, Status: "paid", Description: "Despesa pai", CreatedAt: metasMonthDate(now, 2)})
	addF1Tx(t, db, f1TxSeed{ID: "u-acougue", WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: acougue, Type: "EXPENSE", Amount: 5000, Status: "paid", Description: "Despesa açougue", CreatedAt: metasMonthDate(now, 3)})
	addF1Tx(t, db, f1TxSeed{ID: "u-padaria", WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: padaria, Type: "EXPENSE", Amount: 2500, Status: "paid", Description: "Despesa padaria", CreatedAt: metasMonthDate(now, 4)})

	execTestSQL(t, db, `
		INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly, alert_threshold)
		VALUES ('u-lim-pai', ?, ?, 20000, 80), ('u-lim-acougue', ?, ?, 20000, 80)
	`, base.ws, pai, base.ws, acougue)

	h := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: base.ws, UserID: base.user}
	data, err := h.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}

	// Cards individuais intocados pela deduplicação do resumo.
	cardPai := metasCardFor(t, data, pai)
	assertMoneyDisplay(t, "pai spent", cardPai.Spent, "100", ",00")
	assertMoneyDisplay(t, "pai remaining", cardPai.Remaining, "100", ",00")
	if cardPai.Percent != 50 || cardPai.PercentExact != 50 {
		t.Fatalf("pai percent = %d/%d, want 50/50", cardPai.Percent, cardPai.PercentExact)
	}
	cardAcougue := metasCardFor(t, data, acougue)
	assertMoneyDisplay(t, "acougue spent", cardAcougue.Spent, "50", ",00")
	assertMoneyDisplay(t, "acougue remaining", cardAcougue.Remaining, "150", ",00")
	if cardAcougue.Percent != 25 || cardAcougue.PercentExact != 25 {
		t.Fatalf("acougue percent = %d/%d, want 25/25", cardAcougue.Percent, cardAcougue.PercentExact)
	}
	if data.LimitesCount != 2 {
		t.Fatalf("limites ativos = %d, want 2", data.LimitesCount)
	}

	// Consolidado: R$ 100,00 (nunca R$ 150,00) — a despesa da filha é coberta
	// pela meta do pai e pela meta própria, mas entra uma única vez.
	assertMoneyDisplay(t, "consolidated spend", data.TotalLimits, "100", ",00")
	if data.SummaryTrusted {
		t.Fatal("parent/child overlap must keep the simplified summary")
	}

	// Independência: excluir a meta da filha não altera o consumo individual
	// do pai — e a confiança do agregado é restaurada.
	execTestSQL(t, db, `DELETE FROM cost_limits WHERE id = 'u-lim-acougue'`)
	data, err = h.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	cardPai = metasCardFor(t, data, pai)
	assertMoneyDisplay(t, "pai spent after child removal", cardPai.Spent, "100", ",00")
	assertMoneyDisplay(t, "pai remaining after child removal", cardPai.Remaining, "100", ",00")
	if cardPai.Percent != 50 {
		t.Fatalf("pai percent after child removal = %d, want 50", cardPai.Percent)
	}
	assertMoneyDisplay(t, "consolidated after child removal", data.TotalLimits, "100", ",00")
	if !data.SummaryTrusted {
		t.Fatal("removing the child limit must restore the aggregate summary")
	}
	if data.LimitesCount != 1 {
		t.Fatalf("limites after removal = %d, want 1", data.LimitesCount)
	}
}

// Variantes da agregação por união: múltiplas filhas limitadas, irmãs,
// netas (cobertura descendente direta), despesas de valor igual, período e
// regras de confiança do guard.
func TestMetasConsolidatedSpendCoverageVariants(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	base := seedF1Base(t, db, "ws-metas-vars")
	pai := base.category
	acougue := base.category + "-acougue"
	padaria := base.category + "-padaria"
	carnes := base.category + "-carnes"
	addF1Category(t, db, acougue, base.ws, pai)
	addF1Category(t, db, padaria, base.ws, pai)
	// Neta: só entra na cobertura da filha (descendente direto dela).
	addF1Category(t, db, carnes, base.ws, acougue)

	now := appTime(time.Now())
	tx := func(id, categoryID string, amount, date int64) {
		addF1Tx(t, db, f1TxSeed{ID: id, WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: categoryID, Type: "EXPENSE", Amount: amount, Status: "paid", Description: "Despesa " + id, CreatedAt: date})
	}
	tx("v-pai", pai, 2500, metasMonthDate(now, 2))
	tx("v-acougue", acougue, 5000, metasMonthDate(now, 3))
	tx("v-padaria", padaria, 2500, metasMonthDate(now, 4))
	tx("v-carnes", carnes, 1000, metasMonthDate(now, 5))
	// Despesas distintas com o mesmo valor: devem somar separadamente.
	tx("v-equal-a", acougue, 2500, metasMonthDate(now, 6))
	tx("v-equal-b", acougue, 2500, metasMonthDate(now, 7))
	// Fora do mês corrente: nunca conta.
	tx("v-outside", pai, 4000, metasMonthDateOutside(now, 8))

	h := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: base.ws, UserID: base.user}
	build := func() MetasData {
		data, err := h.buildMetasData("")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	// Múltiplas filhas limitadas + pai limitado: sobreposição total, mas o
	// consolidado soma cada lançamento uma única vez pela união.
	execTestSQL(t, db, `
		INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly)
		VALUES ('v-lim-pai', ?, ?, 50000), ('v-lim-acougue', ?, ?, 30000), ('v-lim-padaria', ?, ?, 20000)
	`, base.ws, pai, base.ws, acougue, base.ws, padaria)
	data := build()
	// Cobertura direta preservada: a neta (carnes) não entra na meta do pai.
	assertMoneyDisplay(t, "pai spent (direct coverage)", metasCardFor(t, data, pai).Spent, "150", ",00")
	// ...mas entra na meta da filha, que a cobre diretamente.
	assertMoneyDisplay(t, "acougue spent (covers grandchild)", metasCardFor(t, data, acougue).Spent, "110", ",00")
	assertMoneyDisplay(t, "padaria spent", metasCardFor(t, data, padaria).Spent, "25", ",00")
	// União: {pai, açougue, padaria, carnes} = 150,00 + 1,00 (carnes uma vez).
	assertMoneyDisplay(t, "consolidated with overlapping daughters", data.TotalLimits, "160", ",00")
	if data.SummaryTrusted {
		t.Fatal("parent with limited daughters must fall back to the simple summary")
	}
	execTestSQL(t, db, `DELETE FROM cost_limits`)

	// Irmãs limitadas (pai sem meta): coberturas disjuntas, resumo confiável.
	execTestSQL(t, db, `
		INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly)
		VALUES ('v-lim-acougue', ?, ?, 30000), ('v-lim-padaria', ?, ?, 20000)
	`, base.ws, acougue, base.ws, padaria)
	data = build()
	if !data.SummaryTrusted {
		t.Fatal("sibling limits must trust the aggregate summary")
	}
	// União: açougue+carnes (110,00) + padaria (25,00); a despesa do pai não
	// é coberta por meta alguma e não entra no consolidado. Os dois 25,00
	// iguais somam separadamente — nada de SUM(DISTINCT).
	assertMoneyDisplay(t, "consolidated siblings", data.TotalLimits, "135", ",00")
	execTestSQL(t, db, `DELETE FROM cost_limits`)

	// Única meta, na filha: o consolidado espelha o card da filha.
	execTestSQL(t, db, `INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES ('v-lim-acougue', ?, ?, 30000)`, base.ws, acougue)
	data = build()
	assertMoneyDisplay(t, "consolidated single child limit", data.TotalLimits, "110", ",00")
	if !data.SummaryTrusted {
		t.Fatal("single limit must trust the aggregate summary")
	}
}

// Reembolsos e pagamentos de fatura: a mesma regra de competência dos cards
// e do Dashboard aplica-se ao consolidado — o net do reembolso entra, e o
// lançamento que pagou uma fatura nunca vira gasto de categoria.
func TestMetasConsolidatedSpendRefundsAndInvoicePayments(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	base := seedF1Base(t, db, "ws-metas-refund")
	now := appTime(time.Now())

	// Compra no cartão (com fatura) com reembolso parcial: net 70,00.
	addF1Invoice(t, db, "r-inv", base.card, "ref", "OPEN", 0, metasMonthDate(now, 2))
	addF1Tx(t, db, f1TxSeed{ID: "r-card-purchase", WorkspaceID: base.ws, UserID: base.user, AccountID: base.card, CategoryID: base.category, InvoiceID: "r-inv", Type: "EXPENSE", Amount: 10000, Status: "paid", Description: "Compra cartão", CreatedAt: metasMonthDate(now, 3)})
	addF1TransactionRefund(t, db, "r-refund", base.ws, "r-card-purchase", 3000, 0, base.user, metasMonthDate(now, 4))
	// Despesa comum na mesma categoria.
	addF1Tx(t, db, f1TxSeed{ID: "r-plain", WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: base.category, Type: "EXPENSE", Amount: 1000, Status: "paid", Description: "Despesa comum", CreatedAt: metasMonthDate(now, 5)})

	execTestSQL(t, db, `INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES ('r-lim', ?, ?, 20000)`, base.ws, base.category)
	h := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: base.ws, UserID: base.user}
	data, err := h.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	card := metasCardFor(t, data, base.category)
	assertMoneyDisplay(t, "card spent with refund net", card.Spent, "80", ",00")
	assertMoneyDisplay(t, "consolidated with refund net", data.TotalLimits, "80", ",00")
	if card.Percent != 40 || card.Tone() != ToneOK {
		t.Fatalf("card percent/tone = %d/%q, want 40/ok", card.Percent, card.Tone())
	}
}

// Paridade de competência com o Dashboard: o lançamento que pagou a fatura
// não conta como gasto de categoria em nenhuma das superfícies, e o
// histórico do limite não o lista.
func TestMetasInvoicePaymentCompetenceParityWithDashboard(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	now := appTime(time.Now())
	seedDashboardMonthlyLimitsInvoicePaymentScenario(t, db, now)

	metasHandler := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: "ws-dashboard-monthly", UserID: "user-dashboard-monthly"}
	data, err := metasHandler.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	metasCard := metasCardFor(t, data, "cat-dashboard-card")

	dashboard := queryDashboardLimits(db, "ws-dashboard-monthly", now)
	if len(dashboard) != 1 {
		t.Fatalf("dashboard limit cards = %d, want 1", len(dashboard))
	}

	// Mesma apuração nas duas superfícies: só a compra do cartão (200,00);
	// o pagamento da fatura (outros 200,00) é excluído pela competência.
	if got := moneyDisplayToCentsForTest(t, metasCard.Spent); got != 20000 {
		t.Fatalf("metas card spent = %d, want 20000", got)
	}
	if got := moneyDisplayToCentsForTest(t, dashboard[0].Spent); got != 20000 {
		t.Fatalf("dashboard card spent = %d, want 20000", got)
	}
	assertMoneyDisplay(t, "consolidated spends only covered expenses", data.TotalLimits, "200", ",00")

	// Histórico: lista a compra, nunca o pagamento da fatura.
	historyHandler := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testHistoryTemplates(t), WorkspaceID: "ws-dashboard-monthly", UserID: "user-dashboard-monthly"}
	rr := httptest.NewRecorder()
	historyHandler.HandleHistoricoLimite(rr, httptest.NewRequest(http.MethodGet, "/metas/limite/historico?limit_id=limit-dashboard-card", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("history status = %d, body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	assertContains(t, body, "Compra cartao")
	if strings.Contains(body, invoicePaymentDescription("Cartao Dashboard")) {
		t.Fatal("limit history must not list the invoice payment transaction")
	}
}

// Isolamento multi-tenant e estado sem limites.
func TestMetasConsolidatedSpendWorkspaceIsolationAndEmpty(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	baseA := seedF1Base(t, db, "ws-metas-iso-a")
	baseB := seedF1Base(t, db, "ws-metas-iso-b")
	baseEmpty := seedF1Base(t, db, "ws-metas-iso-empty")
	now := appTime(time.Now())

	execTestSQL(t, db, `INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES ('i-lim-a', ?, ?, 20000)`, baseA.ws, baseA.category)
	execTestSQL(t, db, `INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES ('i-lim-b', ?, ?, 30000)`, baseB.ws, baseB.category)
	addF1Tx(t, db, f1TxSeed{ID: "i-tx-a", WorkspaceID: baseA.ws, UserID: baseA.user, AccountID: baseA.checking, CategoryID: baseA.category, Type: "EXPENSE", Amount: 5000, Status: "paid", Description: "Despesa A", CreatedAt: metasMonthDate(now, 2)})
	addF1Tx(t, db, f1TxSeed{ID: "i-tx-b", WorkspaceID: baseB.ws, UserID: baseB.user, AccountID: baseB.checking, CategoryID: baseB.category, Type: "EXPENSE", Amount: 9900, Status: "paid", Description: "Despesa B", CreatedAt: metasMonthDate(now, 3)})

	handlerA := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: baseA.ws, UserID: baseA.user}
	dataA, err := handlerA.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	assertMoneyDisplay(t, "workspace A consolidated", dataA.TotalLimits, "50", ",00")

	handlerB := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: baseB.ws, UserID: baseB.user}
	dataB, err := handlerB.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	assertMoneyDisplay(t, "workspace B consolidated", dataB.TotalLimits, "99", ",00")

	// Sem limites ativos: consolidado zero e resumo simples (sem três zeros).
	handlerEmpty := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: baseEmpty.ws, UserID: baseEmpty.user}
	dataEmpty, err := handlerEmpty.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	if len(dataEmpty.Limites) != 0 || dataEmpty.LimitesCount != 0 {
		t.Fatalf("empty workspace limits = %d/%d, want 0/0", len(dataEmpty.Limites), dataEmpty.LimitesCount)
	}
	assertMoneyDisplay(t, "empty workspace consolidated", dataEmpty.TotalLimits, "0", ",00")
	if !dataEmpty.SummaryTrusted {
		t.Fatal("empty workspace must trust (and simplify) the summary")
	}
}

// Igualdade percentual entre Metas e Dashboard e preservação dos critérios
// de Tone sobre a base exata truncada.
func TestMetasDashboardPercentConsistency(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	base := seedF1Base(t, db, "ws-metas-pct")
	now := appTime(time.Now())

	// Cenário de referência: R$ 462,50 sobre R$ 1.800,00 → 26% em ambas.
	addF1Tx(t, db, f1TxSeed{ID: "p-ref", WorkspaceID: base.ws, UserID: base.user, AccountID: base.checking, CategoryID: base.category, Type: "EXPENSE", Amount: 46250, Status: "paid", Description: "Referencia", CreatedAt: metasMonthDate(now, 2)})
	execTestSQL(t, db, `INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES ('p-lim', ?, ?, 180000)`, base.ws, base.category)

	metasHandler := MetasHandler{ActorRole: testMetasAdminRole, DB: db, Templates: testMetasPageTemplates(t), WorkspaceID: base.ws, UserID: base.user}
	metasData, err := metasHandler.buildMetasData("")
	if err != nil {
		t.Fatal(err)
	}
	metasCard := metasCardFor(t, metasData, base.category)

	dashCards := queryDashboardLimits(db, base.ws, now)
	if len(dashCards) != 1 {
		t.Fatalf("dashboard limit cards = %d, want 1", len(dashCards))
	}
	dashCard := dashCards[0]

	if metasCard.Percent != 26 || dashCard.PercentDisplay != 26 {
		t.Fatalf("display percent metas/dashboard = %d/%d, want 26/26", metasCard.Percent, dashCard.PercentDisplay)
	}
	if metasCard.Tone() != dashCard.Tone() {
		t.Fatalf("tone metas/dashboard = %q/%q, want equal", metasCard.Tone(), dashCard.Tone())
	}
	// Bases separadas: exibição arredondada (26), status sobre a exata (25),
	// barra limitada a 100 pela superfície.
	if metasCard.PercentExact != 25 || dashCard.PercentExact != 25 || dashCard.Percent != 25 {
		t.Fatalf("exact/bar percent = %d/%d/%d, want 25/25/25", metasCard.PercentExact, dashCard.PercentExact, dashCard.Percent)
	}

	// Limiares de Tone preservados sobre a base truncada: o arredondamento
	// da exibição nunca promove/rebaixa a classificação nos limítrofes.
	for _, tc := range []struct {
		spent, max int64
		exact      int
		display    int
		tone       string
	}{
		{69960, 100000, 69, 70, ToneOK},        // exibiria 70%, mas segue "ok"
		{70000, 100000, 70, 70, ToneAttention},  // corte atenção
		{89960, 100000, 89, 90, ToneAttention},  // exibiria 90%, segue "atenção"
		{90000, 100000, 90, 90, ToneNear},       // corte próximo
		{99960, 100000, 99, 100, ToneNear},      // exibiria 100%, segue "perto"
		{100000, 100000, 100, 100, ToneExceeded},
		{120000, 100000, 120, 120, ToneExceeded}, // real acima de 100 preservado
		{46250, 180000, 25, 26, ToneOK},
	} {
		exact := percentUsedTruncated(tc.spent, tc.max)
		display := percentUsedRounded(tc.spent, tc.max)
		if exact != tc.exact || display != tc.display {
			t.Fatalf("percent(%d/%d) = exact %d display %d, want %d/%d", tc.spent, tc.max, exact, display, tc.exact, tc.display)
		}
		if got := limitToneForPercent(exact); got != tc.tone {
			t.Fatalf("tone(%d/%d) = %q, want %q", tc.spent, tc.max, got, tc.tone)
		}
	}

	// Limites zerados ou inválidos nunca dividem por zero.
	if percentUsedTruncated(5000, 0) != 0 || percentUsedRounded(5000, 0) != 0 {
		t.Fatal("zero limit must yield 0 percent on both bases")
	}
	if percentUsedTruncated(5000, -1) != 0 || percentUsedRounded(5000, -1) != 0 {
		t.Fatal("invalid limit must yield 0 percent on both bases")
	}
}
