package main

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/handlers"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

type investmentPortfolioFixture struct {
	h                    *investimentosRoutesHarness
	adjusted, incomplete string
}

func seedInvestmentPortfolio(t *testing.T) investmentPortfolioFixture {
	t.Helper()
	h := newInvestimentosRoutesHarness(t)
	h.exec(t, `UPDATE accounts SET name='Carteira integral', current_balance=300000 WHERE workspace_id='workspace-rbac' AND id='inv-a'`)
	h.exec(t, `UPDATE accounts SET current_balance=990000 WHERE workspace_id='workspace-b' AND id='inv-b'`)
	h.exec(t, `UPDATE workspaces SET type='business' WHERE id='workspace-b'`)
	h.exec(t, `INSERT INTO accounts (id,workspace_id,name,type,current_balance) VALUES
		('inv-empty','workspace-rbac','Itaú | Investimentos','INVESTMENT',1287450),
		('inv-partial','workspace-rbac','Conta com avaliações parciais','INVESTMENT',600000)`)
	create := func(name, kind, account, amount string) string {
		t.Helper()
		form := investimentosRouteForm()
		form.Set("name", name)
		form.Set("kind", kind)
		form.Set("account_id", account)
		form.Set("principal_amount", amount)
		response := h.request(t, "POST", "/investimentos", h.admin, form, true, false)
		requireInvestimentosStatus(t, response, http.StatusSeeOther)
		return strings.TrimSuffix(strings.TrimPrefix(response.Header().Get("Location"), "/investimentos/"), "?created=1")
	}
	save := func(id, date, value string) {
		t.Helper()
		requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+id+"/valuations", h.admin,
			url.Values{"valuation_date": {date}, "amount": {value}}, true, false), http.StatusSeeOther)
	}
	adjusted := create("LCI Aporte Posterior", "lci", "inv-a", "500,00")
	save(adjusted, "2026-02-05", "520,00")
	purchase := investmentI21Form()
	purchase.Set("principal_amount", "150,00")
	requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+adjusted+"/compras", h.admin, purchase, true, false), http.StatusSeeOther)
	negative := create("CDB Desvalorização", "CDB", "inv-a", "2500,00")
	save(negative, "2026-02-05", "2207,00")

	custom := create("Fundo com tipo próprio", "Renda XPTO / A", "inv-partial", "1000,00")
	save(custom, "2026-02-05", "1160,00")
	incomplete := create("Tesouro Sem Posição", "Tesouro", "inv-partial", "1100,00")

	candidate, err := services.CandidateAccountCoverage(context.Background(), h.db, "workspace-rbac", "inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+adjusted+"/cobertura", h.admin,
		url.Values{"coverage_token": {candidate.Token}, "request_id": {uuid.NewString()}, "confirm": {"1"}}, true, true), http.StatusOK)
	return investmentPortfolioFixture{h: h, adjusted: adjusted, incomplete: incomplete}
}

func TestInvestimentosB11BPortfolioReadModel(t *testing.T) {
	fixture := seedInvestmentPortfolio(t)
	h := fixture.h
	before := investmentI11FinancialState(t, h)
	dashboard := handlers.BuildDashboardPreviewData(h.db, "admin-user", "workspace-rbac", "6m", "")
	if !dashboard.Invested.Available || dashboard.Invested.Money.Reais+dashboard.Invested.Money.Cents != "21.751,50" {
		t.Fatalf("Dashboard investment total: %+v", dashboard.Invested)
	}
	get := func(path, session string, hx bool) string {
		t.Helper()
		response := h.request(t, "GET", path, session, nil, false, hx)
		requireInvestimentosStatus(t, response, http.StatusOK)
		return html.UnescapeString(response.Body.String())
	}
	check := func(body string, values ...string) {
		t.Helper()
		for _, value := range values {
			if !strings.Contains(body, value) {
				t.Fatalf("missing %q", value)
			}
		}
	}
	body := get("/investimentos?grupo=tipo&ordem=patrimonio", h.admin, false)
	check(body, "R$ 21.751,50", "R$ 12.874,50", "R$ 5.250,00", "R$ 4.037,00", "3 de 4 aplicações com posição apurada",
		"R$ 2.877,00", "R$ 6.000,00", "R$ 670,00", "R$ 520,00", "+3,08%", "-11,72%", "Renda XPTO / A",
		"Disponível para investir: indisponível", `aria-label="LCI"`, `<svg viewBox="0 0 120 120" fill="none" data-sensitive>`)
	for _, forbidden := range []string{"R$ 16.501,50", "R$ 9.900,00", "Investimento B"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("unexpected value or foreign account: %s", forbidden)
		}
	}

	filtered := get("/investimentos?conta=inv-a&q=posterior&tipo=lci&grupo=tipo&ordem=valorizacao", h.admin, true)
	check(filtered, "R$ 21.751,50", "LCI Aporte Posterior", `value="posterior"`,
		`href="/investimentos/`+fixture.adjusted+`?conta=inv-a&grupo=tipo&ordem=valorizacao&q=posterior&tipo=LCI#novo-aporte"`)
	if strings.Contains(filtered, "CDB Desvalorização") {
		t.Fatal("the list ignored the search and type filters")
	}
	withoutAccent := get("/investimentos?q=desvalorizacao", h.admin, false)
	check(withoutAccent, "CDB Desvalorização")
	if strings.Contains(withoutAccent, "LCI Aporte Posterior") {
		t.Fatal("search without accents did not filter the portfolio")
	}
	check(get("/investimentos/"+fixture.adjusted, h.admin, false), "R$ 670,00", "R$ 520,00", "Valor ajustado pelas operações registradas")
	check(get("/investimentos/"+fixture.incomplete, h.admin, false), "Estimativa inicial pelo principal", "Indisponível")
	business := h.session(t, "admin-user", "workspace-b")
	empty := get("/investimentos", business, false)
	check(empty, "R$ 9.900,00", "Saldo a conferir", "Nenhuma aplicação encontrada",
		"0 aplicações ativas", "Sem aplicações ativas em contas ativas.",
		"Sem aplicações ativas vinculadas a esta conta.", "Indisponível")
	if strings.Contains(empty, "R$ 21.751,50") || strings.Contains(empty, "LCI Aporte Posterior") {
		t.Fatal("personal portfolio leaked into Business")
	}
	requireInvestimentosStatus(t, h.request(t, "GET", "/investimentos/"+fixture.adjusted, business, nil, false, false), http.StatusNotFound)
	if before != investmentI11FinancialState(t, h) {
		t.Fatal("portfolio reads changed the ledger, balances or recorded positions")
	}

	var retroactivePurchase string
	if err := h.db.QueryRow(`SELECT id FROM investment_purchases
		WHERE workspace_id='workspace-rbac' AND investment_id=? AND is_initial=0`, fixture.adjusted).Scan(&retroactivePurchase); err != nil {
		t.Fatal(err)
	}
	requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+fixture.adjusted+"/valuations", h.admin,
		url.Values{
			"valuation_date": {"2026-03-02"}, "amount": {"690,00"},
			"decision": {"PURCHASE|" + retroactivePurchase + "|true"},
		}, true, false), http.StatusSeeOther)
	refreshed := get("/investimentos/"+fixture.adjusted, h.admin, false)
	check(refreshed, "R$ 690,00", "Valor informado", "+ R$ 40,00")
	if strings.Contains(refreshed, "R$ 840,00") {
		t.Fatal("previous purchase counted again after recording a new position")
	}
}

func TestInvestimentosVisualTypeSelectionAndActions(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	for _, tc := range []struct{ choice, sent, want string }{
		{"Tesouro Selic", "texto anterior", "Tesouro Selic"},
		{"custom", "Fundo da família", "Fundo da família"},
		{"", "Tipo histórico", "Tipo histórico"},
	} {
		form := investimentosRouteForm()
		form.Set("kind_choice", tc.choice)
		form.Set("kind", tc.sent)
		rr := h.request(t, "POST", "/investimentos", h.admin, form, true, false)
		requireInvestimentosStatus(t, rr, http.StatusSeeOther)
		id := strings.TrimSuffix(strings.TrimPrefix(rr.Header().Get("Location"), "/investimentos/"), "?created=1")
		var stored string
		if err := h.db.QueryRow(`SELECT kind FROM investments WHERE workspace_id='workspace-rbac' AND id=?`, id).Scan(&stored); err != nil || stored != tc.want {
			t.Fatalf("kind=%q want=%q err=%v", stored, tc.want, err)
		}
		if tc.choice == "custom" {
			edit := h.request(t, "GET", "/investimentos/"+id, h.admin, nil, false, false)
			requireInvestimentosStatus(t, edit, http.StatusOK)
			if !strings.Contains(edit.Body.String(), `name="kind" value="Fundo da família"`) {
				t.Fatal("edit form lost a custom type")
			}
		}
	}
	invalid := investimentosRouteForm()
	invalid.Set("kind_choice", "inexistente")
	requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos", h.admin, invalid, true, true), http.StatusBadRequest)
	list := h.request(t, "GET", "/investimentos?grupo=nenhum", h.admin, nil, false, false)
	requireInvestimentosStatus(t, list, http.StatusOK)
	for _, value := range []string{`data-investment-menu`, `href="/investimentos/`, "#editar-investimento", "#resgatar-investimento", "Data", `name="kind_choice"`} {
		if !strings.Contains(list.Body.String(), value) {
			t.Fatalf("portfolio control missing: %s", value)
		}
	}
	if strings.Contains(list.Body.String(), `class="investment-group-row"`) {
		t.Fatal("disabled grouping still rendered group headers")
	}
}
