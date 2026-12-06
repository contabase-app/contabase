package handlers

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

func TestConfigAccountEditShowsInvestmentEvaluation(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	ih, _ := seedInvestmentHandlerDB(t)
	inv := mustHandlerCreate(t, ih, investmentFormValues())
	b11bTypeValuation(t, ih, inv, "2026-02-01", 120000)
	h := &ConfiguracoesHandler{
		DB: ih.DB, Templates: testConfiguracoesRenderTemplates(t),
		WorkspaceID: "ws-a", UserID: "user-a", CSRFToken: "account-eval-csrf",
		CanInvestmentsRead: true, CanInvestmentsWrite: true,
	}

	rr := httptest.NewRecorder()
	h.HandleContasInlineForm(rr, httptest.NewRequest(http.MethodGet, "/configuracoes/contas/acc-inv-a/formulario", nil), "acc-inv-a")
	if rr.Code != http.StatusOK {
		t.Fatalf("account form status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{
		"Avaliação da conta",
		"Usar o valor atualizado dos investimentos",
		"Usar o saldo registrado na conta",
		"Patrimônio investido",
		"Preferência",
		"Valor exibido no Dashboard",
		"Situação",
		"Salvar preferência",
		"Confirmar investimentos",
		`action="/investimentos/` + inv.ID + `/fonte"`,
		`name="return_to" value="configuracoes"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("account evaluation missing %q", want)
		}
	}

	execTestSQL(t, h.DB, `UPDATE accounts SET investment_valuation_source='FINANCIAL' WHERE id='acc-inv-a' AND workspace_id='ws-a'`)
	rr = httptest.NewRecorder()
	h.HandleContasInlineForm(rr, httptest.NewRequest(http.MethodGet, "/configuracoes/contas/acc-inv-a/formulario", nil), "acc-inv-a")
	body = rr.Body.String()
	if !strings.Contains(body, "O saldo registrado na conta foi escolhido explicitamente") {
		t.Fatalf("explicit financial preference not explained: %s", body)
	}
	if strings.Contains(body, "Confirmar investimentos") {
		t.Fatal("explicit financial preference still nudged coverage confirmation")
	}
}

func TestInvestimentosAccountEvaluationPanelAndNotice(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "account-panel-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)

	inv := mustHandlerCreate(t, h, investmentFormValues())
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)

	rr := httptest.NewRecorder()
	h.HandleInvestimentos(rr, httptest.NewRequest(http.MethodGet, "/investimentos", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("investments page status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := html.UnescapeString(rr.Body.String())
	for _, want := range []string{
		"Revisar contas de investimento",
		"investment-account-attention",
		"Revisão necessária.",
		`id="investment-accounts-panel"`,
		"Usar o valor atualizado dos investimentos",
		"Salvar preferência",
		"Valor no Dashboard",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("account evaluation panel missing %q", want)
		}
	}

	execTestSQL(t, h.DB, `UPDATE accounts SET investment_valuation_source='FINANCIAL' WHERE id='acc-inv-a' AND workspace_id='ws-a'`)
	rr = httptest.NewRecorder()
	h.HandleInvestimentos(rr, httptest.NewRequest(http.MethodGet, "/investimentos", nil))
	body = html.UnescapeString(rr.Body.String())
	if strings.Contains(body, "investment-account-attention") {
		t.Fatal("explicit financial preference still showed the fallback notice")
	}
	if !strings.Contains(body, "O saldo registrado na conta foi escolhido explicitamente") {
		t.Fatal("panel did not explain the explicit financial choice")
	}
}

func TestInvestmentAccountSourceReturnPaths(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "account-source-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())

	form := url.Values{"csrf_token": {h.CSRFToken}, "source": {"FINANCIAL"}, "return_to": {"configuracoes"}}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/investimentos/"+inv.ID+"/fonte", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	h.HandleInvestmentValuationSource(rr, req, inv.ID)
	if rr.Code != http.StatusOK || rr.Header().Get("HX-Redirect") != "/configuracoes/contas?avaliacao=financeira" {
		t.Fatalf("source config response status=%d redirect=%q", rr.Code, rr.Header().Get("HX-Redirect"))
	}
	var source string
	if err := h.DB.QueryRow(`SELECT COALESCE(investment_valuation_source,'') FROM accounts WHERE id='acc-inv-a'`).Scan(&source); err != nil || source != "FINANCIAL" {
		t.Fatalf("source=%q err=%v", source, err)
	}

	form.Set("source", "PATRIMONY")
	form.Set("return_to", "configuracoes")
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/investimentos/"+inv.ID+"/fonte", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.HandleInvestmentValuationSource(rr, req, inv.ID)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/configuracoes/contas?avaliacao=salva" {
		t.Fatalf("preference save response status=%d location=%q", rr.Code, rr.Header().Get("Location"))
	}
	display, err := services.ResolveWorkspaceDisplayPositions(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if account := display.ByAccount["acc-inv-a"]; account.EffectiveSource != services.InvestmentValuationSourceFinancial {
		t.Fatalf("pending coverage changed effective source: %+v", account)
	}

	form.Set("return_to", "investimentos")
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/investimentos/"+inv.ID+"/fonte", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	h.HandleInvestmentValuationSource(rr, req, inv.ID)
	if rr.Code != http.StatusOK || rr.Header().Get("HX-Refresh") != "true" {
		t.Fatalf("investments source response status=%d refresh=%q", rr.Code, rr.Header().Get("HX-Refresh"))
	}
}

func TestInvestmentAccountCoverageTransitionUpdatesDashboardAndInvestments(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "account-coverage-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	execTestSQL(t, h.DB, `UPDATE accounts SET initial_balance=500000,current_balance=500000 WHERE id='acc-inv-a'`)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)

	displayBefore, err := services.ResolveWorkspaceDisplayPositions(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	before := displayBefore.ByAccount["acc-inv-a"]
	if before.EffectiveSource != services.InvestmentValuationSourceFinancial || before.ValueCents != 500000 {
		t.Fatalf("before coverage=%+v", before)
	}
	previewBefore := BuildDashboardPreviewData(h.DB, h.UserID, "ws-a", "6m", "")
	if previewBefore.Invested.AccountCount != 1 {
		t.Fatalf("dashboard before coverage account count=%d", previewBefore.Invested.AccountCount)
	}
	assertMoneyDisplay(t, "dashboard before coverage", previewBefore.Invested.Money, "5.000", ",00")

	candidate, err := services.CandidateAccountCoverage(context.Background(), h.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil || candidate.Status != services.InvestmentCoverageIntegral {
		t.Fatalf("candidate status=%s err=%v", candidate.Status, err)
	}
	form := url.Values{
		"csrf_token": {h.CSRFToken}, "coverage_token": {candidate.Token},
		"request_id": {uuid.NewString()}, "confirm": {"1"}, "return_to": {"investimentos"},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/investimentos/"+inv.ID+"/cobertura", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.HandleInvestmentCoverage(rr, req, inv.ID)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/investimentos?avaliacao=cobertura" {
		t.Fatalf("coverage response status=%d location=%q", rr.Code, rr.Header().Get("Location"))
	}

	displayAfter, err := services.ResolveWorkspaceDisplayPositions(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	after := displayAfter.ByAccount["acc-inv-a"]
	if after.EffectiveSource != services.InvestmentValuationSourcePatrimony || after.ValueCents != 120000 || after.Coverage != services.InvestmentCoverageIntegral {
		t.Fatalf("after coverage=%+v", after)
	}
	evaluations, err := services.ReadWorkspaceInvestmentEvaluations(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if evaluations.ByAccount["acc-inv-a"].ValueCents != after.ValueCents {
		t.Fatalf("dashboard/investments divergence: %+v vs %+v", evaluations.ByAccount["acc-inv-a"], after)
	}
	previewAfter := BuildDashboardPreviewData(h.DB, h.UserID, "ws-a", "6m", "")
	assertMoneyDisplay(t, "dashboard after coverage", previewAfter.Invested.Money, "1.200", ",00")
	if !previewAfter.BalanceComposition.Available || previewAfter.BalanceComposition.Invested != previewAfter.Invested.Money {
		t.Fatalf("dashboard composition diverged from invested: %+v", previewAfter.BalanceComposition)
	}
	ledger := queryScalarInvestments(t, h, `SELECT (SELECT COUNT(*) FROM transactions)||':'||(SELECT COUNT(*) FROM account_balance_adjustments)||':'||(SELECT current_balance FROM accounts WHERE id='acc-inv-a')`)
	if ledger != "0:0:500000" {
		t.Fatalf("coverage transition changed financial state: %s", ledger)
	}
}

func TestInvestimentosIndicatorsOrderAndPurchaseTypeSelector(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "indicators-order-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)

	page := investmentB3B4Get(t, h, "/investimentos")
	order := []string{"patrimony-total", "patrimony-nominal", "dashboard-total", "patrimony-principal"}
	last := -1
	for _, marker := range order {
		index := strings.Index(page, `data-investment-indicator="`+marker+`"`)
		if index < 0 || index <= last {
			t.Fatalf("indicator order invalid at %s: %s", marker, page)
		}
		last = index
	}
	for _, want := range []string{"Valor no Dashboard", "Os dois últimos dígitos são centavos."} {
		if !strings.Contains(page, want) {
			t.Fatalf("indicators page missing %q", want)
		}
	}

	_, detail := investmentB3B4Detail(t, h, "/investimentos/"+inv.ID, inv.ID)
	for _, want := range []string{
		`id="purchase-kind-choice"`,
		`name="kind_choice"`,
		`id="purchase-kind"`,
		`data-investment-kind-custom`,
		"Detalhes deste aporte",
		"Outro tipo (personalizado)",
	} {
		if !strings.Contains(detail, want) {
			t.Fatalf("purchase form missing %q", want)
		}
	}
	form := map[string][]string{
		"request_id": {uuid.NewString()}, "purchase_date": {"2026-03-01"}, "principal_amount": {"100,00"},
		"kind_choice": {"custom"}, "kind": {"Fundo XPTO"}, "institution": {"Banco X"},
		"tax_regime": {"IR_REGRESSIVO"}, "conditions_note": {"compra-tipo"}, "note_reference": {"compra-tipo"},
	}
	rr := httptest.NewRecorder()
	h.HandleCompraInvestimento(rr, formRequest("/investimentos/"+inv.ID+"/compras", form), inv.ID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("purchase status=%d body=%s", rr.Code, rr.Body.String())
	}
	var purchaseKind, investmentKind string
	if err := h.DB.QueryRow(`SELECT kind FROM investment_purchases WHERE investment_id=? AND is_initial=0`, inv.ID).Scan(&purchaseKind); err != nil {
		t.Fatal(err)
	}
	if err := h.DB.QueryRow(`SELECT kind FROM investments WHERE id=?`, inv.ID).Scan(&investmentKind); err != nil {
		t.Fatal(err)
	}
	if purchaseKind != "Fundo XPTO" || investmentKind != "CDB" {
		t.Fatalf("purchase/investment kinds=%q/%q", purchaseKind, investmentKind)
	}
}

func TestInvestmentFundedPurchaseAfterCoverageKeepsPatrimonySource(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	execTestSQL(t, h.DB, `UPDATE accounts SET initial_balance=100000,current_balance=100000 WHERE id='acc-inv-a'`)
	execTestSQL(t, h.DB, `UPDATE accounts SET initial_balance=1000000,current_balance=1000000 WHERE id='acc-checking-a'`)
	inv, err := services.CreateInvestment(context.Background(), h.WriterDB, services.CreateInvestmentInput{
		WorkspaceID: "ws-a", AccountID: "acc-inv-a", SourceAccountID: "acc-checking-a", CreatedBy: "user-a",
		RequestID: uuid.NewString(), Name: "CDB financiado", Institution: "Banco A", Kind: "CDB",
		PrincipalCents: 100000, TaxRegime: models.InvestmentTaxRegimeIRRegressivo, AppliedDate: "2026-01-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)
	candidate, err := services.CandidateAccountCoverage(context.Background(), h.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.ConfirmAccountCoverage(context.Background(), h.WriterDB, "ws-a", "acc-inv-a", "user-a", uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatal(err)
	}

	if _, err := services.CreateInvestmentPurchase(context.Background(), h.WriterDB, services.CreateInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		SourceAccountID: "acc-checking-a", PurchaseDate: "2026-03-01", PrincipalCents: 5000,
		NoteReference: "funded-after-coverage", Kind: "CDB", Institution: "Banco A",
		TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
	}); err != nil {
		t.Fatal(err)
	}
	display, err := services.ResolveWorkspaceDisplayPositions(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	account := display.ByAccount["acc-inv-a"]
	if account.Coverage != services.InvestmentCoverageIntegral || account.EffectiveSource != services.InvestmentValuationSourcePatrimony || account.ValueCents != 125000 {
		t.Fatalf("funded purchase after coverage=%+v", account)
	}
	h.CSRFToken = "funded-after-coverage-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	page := investmentB3B4Get(t, h, "/investimentos")
	for _, want := range []string{"Investimentos conferidos", "Valor utilizado no Dashboard", "Desfazer conferência"} {
		if !strings.Contains(page, want) {
			t.Fatalf("regularized panel missing %q", want)
		}
	}
	if strings.Contains(page, "Resolver pendências") {
		t.Fatal("regularized panel still offers pending resolution")
	}

	if _, err := services.CreateInvestmentPurchase(context.Background(), h.WriterDB, services.CreateInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		PurchaseDate: "2026-04-01", PrincipalCents: 3000, Kind: "CDB", Institution: "Banco A",
		TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
	}); err != nil {
		t.Fatal(err)
	}
	display, err = services.ResolveWorkspaceDisplayPositions(context.Background(), h.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	account = display.ByAccount["acc-inv-a"]
	if account.Coverage != services.InvestmentCoverageStale || account.EffectiveSource != services.InvestmentValuationSourceFinancial {
		t.Fatalf("unrepresented record-only purchase after coverage=%+v", account)
	}
	page = investmentB3B4Get(t, h, "/investimentos")
	cand, _ := services.CandidateAccountCoverage(context.Background(), h.DB, "ws-a", "acc-inv-a", time.Now())
	t.Logf("candidate=%s breaks=%+v", cand.Status, cand.Evidence.Breaks)
	idx := strings.Index(page, `id="investment-accounts-panel"`)
	if idx >= 0 {
		t.Logf("panel=%s", page[idx:idx+min(2500, len(page)-idx)])
	}
	for _, want := range []string{
		"Revisão necessária",
		"Há uma compra ou aplicação registrada sem transferência",
		"Resolver pendências",
		"/investimentos/" + inv.ID + "?conta=acc-inv-a&status=TODAS",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("pending panel missing %q", want)
		}
	}
	if strings.Contains(page, "Confirmar investimentos") {
		t.Fatal("pending panel offered coverage confirmation")
	}
}

func TestInvestmentCoveragePendingLabelsAndFlash(t *testing.T) {
	if got := investmentCoveragePendingLabel("NEW_RECORD_ONLY_PURCHASE", ""); !strings.Contains(got, "sem transferência") {
		t.Fatalf("record-only label=%q", got)
	}
	if got := investmentCoveragePendingLabel("WITHDRAWAL_UNSETTLED", ""); !strings.Contains(got, "resgate") {
		t.Fatalf("withdrawal label=%q", got)
	}
	if got := configEvaluationFlash("salva"); !strings.Contains(got, "Preferência salva") {
		t.Fatalf("saved flash=%q", got)
	}
	if got := configEvaluationFlash("cobertura"); !strings.Contains(got, "Investimentos conferidos") {
		t.Fatalf("coverage flash=%q", got)
	}
	if got := configEvaluationFlash("revogada"); !strings.Contains(got, "Conferência desfeita") {
		t.Fatalf("revoked flash=%q", got)
	}
}

func TestInvestmentAccountReviewPanelKeepsOneValueAndConfirmedMessage(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "review-panel-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)
	candidate, err := services.CandidateAccountCoverage(context.Background(), h.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.ConfirmAccountCoverage(context.Background(), h.WriterDB, "ws-a", "acc-inv-a", "user-a", uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatal(err)
	}
	page := investmentB3B4Get(t, h, "/investimentos")
	if !strings.Contains(page, "Todas as contas de investimento estão conferidas.") || !strings.Contains(page, "Investimentos conferidos") {
		t.Fatalf("confirmed panel copy missing: %s", page)
	}
	start := strings.Index(page, `id="investment-accounts-panel"`)
	if start < 0 {
		t.Fatal("review panel missing")
	}
	end := strings.Index(page[start:], `</dialog>`)
	if end < 0 {
		t.Fatal("review panel end missing")
	}
	panel := page[start : start+end]
	if strings.Count(panel, "R$ 1.200,00") != 1 {
		t.Fatalf("review panel repeated the same amount: %s", panel)
	}
}

func TestInvestmentWithdrawalFormUsesApplicationLanguageAndSingleValueHint(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "withdrawal-form-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	code, body := investmentB3B4Detail(t, h, "/investimentos/"+inv.ID, inv.ID)
	if code != http.StatusOK {
		t.Fatalf("detail status=%d", code)
	}
	for _, want := range []string{
		`data-investment-withdrawal-form`,
		"Tipo de resgate",
		"Data do resgate",
		"Aplicações que serão resgatadas",
		"Capital resgatado",
		"O valor recebido total será usado para a única aplicação selecionada.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("withdrawal form missing %q", want)
		}
	}
	if strings.Contains(body, "Principal baixado") {
		t.Fatal("withdrawal form still uses the old principal label")
	}
}

func TestInvestimentosGroupSummaryCompositionAndReference(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "group-summary-csrf"
	h.CanWrite = true
	h.Templates = newInvestmentB3B4Templates(t)
	first := mustHandlerCreate(t, h, investmentFormValues())
	secondValues := investmentFormValues()
	secondValues["name"] = []string{"LCI Banco X"}
	secondValues["kind"] = []string{"LCI"}
	secondValues["principal_amount"] = []string{"500,00"}
	secondValues["applied_date"] = []string{"2026-02-01"}
	second := mustHandlerCreate(t, h, secondValues)
	b11bTypeValuation(t, h, first, "2026-02-01", 120000)
	b11bTypeValuation(t, h, second, "2026-03-01", 55000)

	page := investmentB3B4Get(t, h, "/investimentos")
	for _, want := range []string{
		"Datas de referência dos valores: 01/02/2026 a 01/03/2026",
		// A antiga seção "Composição do patrimônio" migrou para a faixa de
		// resumo: a equação capital + valorização = patrimônio agora é
		// verificada pelos três valores reais, não apenas pelo título.
		"Patrimônio investido",
		"R$ 1.750,00",
		"R$ 1.500,00",
		"+ R$ 250,00",
		"data-investment-group-toggle",
		"Patrimônio",
		"Participação na carteira",
		"Subtotais representam a carteira ativa inteira.",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("investment summary missing %q", want)
		}
	}

	// A antiga seção "Valorização por tipo" migrou para a distribuição da
	// carteira: cada tipo apurado aparece com seu valor próprio na seção.
	typesStart := strings.Index(page, `id="investment-chart-types"`)
	if typesStart < 0 {
		t.Fatal("type distribution section missing")
	}
	typesSection := page[typesStart:]
	if end := strings.Index(typesSection, "</section>"); end >= 0 {
		typesSection = typesSection[:end]
	}
	requireInvestmentContains(t, typesSection, "CDB", "LCI", "R$ 1.200,00", "R$ 550,00")

	filtered := investmentB3B4Get(t, h, "/investimentos?conta=acc-inv-a&status=ATIVAS")
	if !strings.Contains(filtered, "Participação no total exibido") || !strings.Contains(filtered, "Subtotais e participações consideram apenas as aplicações exibidas.") {
		t.Fatalf("filtered subtotal basis missing: %s", filtered)
	}
}
