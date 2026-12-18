package handlers

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

type mf02Fixture struct {
	db      *sql.DB
	now     time.Time
	ws      string
	admin   string
	manager string
	user    string
	guest   string
}

type mf02InvestmentSeed struct {
	account     string
	name        string
	balance     int64
	principal   int64
	valuation   int64
	confirm     bool
	explicitFin bool
	revoke      bool
	stale       bool
	partial     bool
	noPositions bool
}

func mf02AddMember(t *testing.T, db *sql.DB, ws, userID, role string, now time.Time) {
	t.Helper()
	execTestSQL(t, db, `INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, 'hash', ?, ?)`, userID, userID, userID+"@example.test", now.Unix(), now.Unix())
	execTestSQL(t, db, `INSERT INTO workspace_members (workspace_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)`, ws, userID, role, now.Unix())
}

func mf02SeedFixture(t *testing.T) mf02Fixture {
	t.Helper()
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	now := time.Now()
	base := seedF1Base(t, db, "ws-mf02")
	execTestSQL(t, db, `UPDATE accounts SET initial_balance=100000, current_balance=100000 WHERE workspace_id=? AND id=?`, base.ws, base.checking)
	f := mf02Fixture{db: db, now: now, ws: base.ws, admin: base.user, manager: "manager-mf02", user: "user-mf02", guest: "guest-mf02"}
	mf02AddMember(t, db, base.ws, f.manager, models.RoleManager, now)
	mf02AddMember(t, db, base.ws, f.user, models.RoleUser, now)
	execTestSQL(t, db, `INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, 'hash', ?, ?)`, f.guest, f.guest, f.guest+"@example.test", now.Unix(), now.Unix())

	applied := now.AddDate(0, -2, 0).Format("2006-01-02")
	valDate := now.AddDate(0, -1, 0).Format("2006-01-02")
	for _, seed := range []mf02InvestmentSeed{
		{account: "mf02-above", name: "CDB acima", balance: 250000, principal: 100000, valuation: 300000, confirm: true},
		{account: "mf02-below", name: "CDB abaixo", balance: 500000, principal: 100000, valuation: 200000, confirm: true},
		{account: "mf02-explicit", name: "CDB fonte financeira", balance: 250000, principal: 100000, valuation: 108400, confirm: true, explicitFin: true},
		{account: "mf02-absent", name: "CDB sem cobertura", balance: 250000, principal: 100000, valuation: 108400},
		{account: "mf02-revoked", name: "CDB revogado", balance: 250000, principal: 100000, valuation: 108400, confirm: true, revoke: true},
		{account: "mf02-stale", name: "CDB desatualizado", balance: 250000, principal: 100000, valuation: 108400, confirm: true, stale: true},
		{account: "mf02-partial", name: "CDB parcial", balance: 250000, principal: 100000, valuation: 108400, partial: true},
		{account: "mf02-no-positions", name: "Conta sem posições", balance: 120000, noPositions: true},
	} {
		addF1Account(t, db, seed.account, f.ws, models.AccountTypeInvestment, seed.balance, now.Unix())
		if seed.noPositions {
			continue
		}
		inv, err := services.CreateInvestment(context.Background(), db, services.CreateInvestmentInput{
			WorkspaceID: f.ws, AccountID: seed.account, CreatedBy: f.admin, RequestID: uuid.NewString(),
			Name: seed.name, Institution: "Corretora MF02", Kind: "CDB", PrincipalCents: seed.principal,
			TaxRegime: models.InvestmentTaxRegimeIRRegressivo, AppliedDate: applied,
		})
		if err != nil {
			t.Fatalf("create investment %s: %v", seed.account, err)
		}
		if _, err := services.UpsertInvestmentValuation(context.Background(), db, services.UpsertInvestmentValuationInput{
			WorkspaceID: f.ws, InvestmentID: inv.ID, ActingUserID: f.admin, ValuationDate: valDate, AmountCents: seed.valuation,
		}); err != nil {
			t.Fatalf("valuation %s: %v", seed.account, err)
		}
		if seed.partial {
			execTestSQL(t, db, `INSERT INTO investment_withdrawals (id, workspace_id, investment_id, withdrawal_date, received_cents, mode, created_by, request_id, note, created_at) VALUES (?, ?, ?, ?, ?, 'PARTIAL', ?, ?, '', ?)`,
				uuid.NewString(), f.ws, inv.ID, now.Format("2006-01-02"), 1000, f.admin, uuid.NewString(), now.Unix())
		}
		if seed.confirm {
			candidate, err := services.CandidateAccountCoverage(context.Background(), db, f.ws, seed.account, now)
			if err != nil {
				t.Fatalf("coverage candidate %s: %v", seed.account, err)
			}
			if candidate.Status != services.InvestmentCoverageIntegral {
				t.Fatalf("coverage candidate %s status=%s breaks=%+v", seed.account, candidate.Status, candidate.Evidence.Breaks)
			}
			if _, err := services.ConfirmAccountCoverage(context.Background(), db, f.ws, seed.account, f.admin, uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
				t.Fatalf("confirm coverage %s: %v", seed.account, err)
			}
			if seed.revoke {
				if _, err := services.ConfirmAccountCoverage(context.Background(), db, f.ws, seed.account, f.admin, uuid.NewString(), "REVOKED", ""); err != nil {
					t.Fatalf("revoke coverage %s: %v", seed.account, err)
				}
			}
			if seed.stale {
				if _, err := services.CreateInvestmentPurchase(context.Background(), db, services.CreateInvestmentPurchaseInput{
					WorkspaceID: f.ws, InvestmentID: inv.ID, CreatedBy: f.admin, RequestID: uuid.NewString(),
					PurchaseDate: now.Format("2006-01-02"), PrincipalCents: 1000,
					Kind: "CDB", Institution: "Corretora MF02", TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
				}); err != nil {
					t.Fatalf("stale purchase %s: %v", seed.account, err)
				}
			}
			if seed.explicitFin {
				if err := services.SetInvestmentAccountValuationSource(context.Background(), db, f.ws, inv.ID, f.admin, "FINANCIAL"); err != nil {
					t.Fatalf("explicit financial %s: %v", seed.account, err)
				}
			}
		}
	}
	return f
}

func mf02NormalizedFinancialSnapshot(data DashboardPreviewData) DashboardPreviewData {
	data.UserName = ""
	data.UserFirstName = ""
	data.UserInitials = ""
	data.UserRole = ""
	data.ProfilePhotoURL = ""
	data.NotificationCount = 0
	data.UserWorkspaces = nil
	data.HasWorkspaceQuickToggle = false
	data.QuickWorkspaceAID = ""
	data.QuickWorkspaceBID = ""
	data.AppShellAccess = AppShellAccess{}
	data.InvestmentPatrimony = nil
	for i := range data.Accounts {
		data.Accounts[i].InvestmentPatrimony = nil
	}
	for i := range data.PaymentAccounts {
		data.PaymentAccounts[i].InvestmentPatrimony = nil
	}
	for i := range data.PreviewAccounts {
		data.PreviewAccounts[i].AccountCard.InvestmentPatrimony = nil
	}
	return data
}

func mf02FindAccount(t *testing.T, data DashboardPreviewData, id string) AccountCard {
	t.Helper()
	for _, account := range data.Accounts {
		if account.ID == id {
			return account
		}
	}
	t.Fatalf("account %q missing", id)
	return AccountCard{}
}

func mf02AssertFinancialParity(t *testing.T, f mf02Fixture, rangeRaw, monthRaw string) DashboardPreviewData {
	t.Helper()
	admin := mf02NormalizedFinancialSnapshot(buildDashboardPreviewDataAt(f.db, f.admin, f.ws, f.now, rangeRaw, monthRaw))
	for _, user := range []string{f.manager, f.user, f.guest} {
		got := mf02NormalizedFinancialSnapshot(buildDashboardPreviewDataAt(f.db, user, f.ws, f.now, rangeRaw, monthRaw))
		if !reflect.DeepEqual(admin, got) {
			t.Fatalf("dashboard financial snapshot diverged for %s\nadmin=%+v\ngot=%+v", user, admin, got)
		}
	}
	return admin
}

func TestDashboardMF02ConsolidatedIndicatorsParityAndSources(t *testing.T) {
	f := mf02SeedFixture(t)
	data := mf02AssertFinancialParity(t, f, "6m", "")
	if got := data.Balance.Money.rawCents(); got != 1970000 {
		t.Fatalf("balance total=%d want=1970000", got)
	}
	if data.Balance.TrendPercent != "Indisponível" || data.Balance.TrendDirection != "flat" {
		t.Fatalf("balance trend must be unavailable with patrimony: %q/%q", data.Balance.TrendPercent, data.Balance.TrendDirection)
	}
	if !data.Invested.Available || data.Invested.Money.rawCents() != 1870000 || data.Invested.AccountCount != 8 {
		t.Fatalf("invested=%+v", data.Invested)
	}
	comp := data.BalanceComposition
	if !comp.Available || comp.Total.rawCents() != 1970000 || comp.Invested.rawCents() != 1870000 || comp.Other.rawCents() != 100000 || comp.InvestedAccountCount != 8 || comp.OtherAccountCount != 1 {
		t.Fatalf("composition=%+v", comp)
	}
	if comp.Invested.rawCents()+comp.Other.rawCents() != comp.Total.rawCents() || comp.Total.rawCents() != data.Balance.Money.rawCents() || comp.Invested.rawCents() != data.Invested.Money.rawCents() {
		t.Fatalf("double counting or divergence: balance=%d invested=%d composition=%+v", data.Balance.Money.rawCents(), data.Invested.Money.rawCents(), comp)
	}
	var accountSum, investmentSum int64
	for _, account := range data.Accounts {
		accountSum += account.Money.rawCents()
		if account.AccountType == models.AccountTypeInvestment {
			investmentSum += account.Money.rawCents()
		}
	}
	if accountSum != data.Balance.Money.rawCents() || investmentSum != data.Invested.Money.rawCents() {
		t.Fatalf("account subtotals diverge: sum=%d investment=%d balance=%d invested=%d", accountSum, investmentSum, data.Balance.Money.rawCents(), data.Invested.Money.rawCents())
	}

	cases := []struct {
		account, source, label string
		value                  int64
		coverage               string
		trendUnavailable       bool
		reasonPart             string
	}{
		{"mf02-above", services.InvestmentValuationSourcePatrimony, "Valor atualizado dos investimentos", 300000, services.InvestmentCoverageIntegral, true, ""},
		{"mf02-below", services.InvestmentValuationSourcePatrimony, "Valor atualizado dos investimentos", 200000, services.InvestmentCoverageIntegral, true, ""},
		{"mf02-explicit", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 250000, services.InvestmentCoverageIntegral, false, "Fonte financeira escolhida"},
		{"mf02-absent", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 250000, services.InvestmentCoverageUnknown, false, "Investimentos ainda não conferidos"},
		{"mf02-revoked", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 250000, services.InvestmentCoverageRevoked, false, "Conferência dos investimentos desfeita"},
		{"mf02-stale", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 250000, services.InvestmentCoverageStale, false, "Nova compra record-only"},
		{"mf02-partial", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 250000, services.InvestmentCoverageUnknown, false, "Investimentos ainda não conferidos"},
		{"mf02-no-positions", services.InvestmentValuationSourceFinancial, "Saldo registrado na conta", 120000, services.InvestmentCoverageUnknown, false, "Sem aplicações cadastradas"},
	}
	for _, tc := range cases {
		account := mf02FindAccount(t, data, tc.account)
		if account.Money.rawCents() != tc.value || account.ValuationSource != tc.source || account.ValuationSourceLabel != tc.label || account.ValuationCoverage != tc.coverage || !strings.Contains(account.ValuationReason, tc.reasonPart) {
			t.Fatalf("%s account=%+v want value=%d source=%s coverage=%s reason~%q", tc.account, account, tc.value, tc.source, tc.coverage, tc.reasonPart)
		}
		if tc.trendUnavailable && (account.TrendPercent != "Indisponível" || account.TrendDirection != "flat") {
			t.Fatalf("%s patrimony trend must be unavailable: %q/%q", tc.account, account.TrendPercent, account.TrendDirection)
		}
	}

	candidate, err := services.CandidateAccountCoverage(context.Background(), f.db, f.ws, "mf02-partial", f.now)
	if err != nil || candidate.Status != services.InvestmentCoveragePartial {
		t.Fatalf("partial candidate status=%s err=%v breaks=%+v", candidate.Status, err, candidate.Evidence.Breaks)
	}

	// Detail authorization remains independent: consolidated indicators are
	// equal, but the GUEST member without investments:read gets no detail model.
	guestData := buildDashboardPreviewDataAt(f.db, f.guest, f.ws, f.now, "6m", "")
	if guestData.InvestmentPatrimony != nil {
		t.Fatal("member without investments:read received investment detail projection")
	}
	for _, account := range guestData.Accounts {
		if account.InvestmentPatrimony != nil {
			t.Fatalf("member without investments:read received account detail for %s", account.ID)
		}
	}
	adminData := buildDashboardPreviewDataAt(f.db, f.admin, f.ws, f.now, "6m", "")
	if adminData.InvestmentPatrimony == nil {
		t.Fatal("authorized member lost investment detail projection")
	}
	for _, user := range []string{f.manager, f.user} {
		if got := buildDashboardPreviewDataAt(f.db, user, f.ws, f.now, "6m", ""); got.InvestmentPatrimony == nil {
			t.Fatalf("%s lost authorized investment detail projection", user)
		}
	}
}

func TestDashboardMF02HistoricalFiltersAndFeatureFlagParity(t *testing.T) {
	f := mf02SeedFixture(t)
	historical := f.now.AddDate(0, -1, 0).Format("2006-01")
	historicalData := mf02AssertFinancialParity(t, f, "12m", historical)
	if historicalData.SelectedMonth != historical || historicalData.CashFlow.Range != "12m" {
		t.Fatalf("historical filters not preserved: selected=%q range=%q", historicalData.SelectedMonth, historicalData.CashFlow.Range)
	}
	if historicalData.Balance.Money.rawCents() != 1970000 {
		t.Fatalf("historical dashboard balance changed with filters: %d", historicalData.Balance.Money.rawCents())
	}

	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "false")
	off := mf02AssertFinancialParity(t, f, "6m", "")
	if got := off.Balance.Money.rawCents(); got != 2220000 {
		t.Fatalf("feature-off balance=%d want=2220000", got)
	}
	if off.Invested.Money.rawCents() != 2120000 || off.Invested.AccountCount != 8 {
		t.Fatalf("feature-off invested=%+v", off.Invested)
	}
	if !off.BalanceComposition.Available || off.BalanceComposition.Total.rawCents() != 2220000 || off.BalanceComposition.Invested.rawCents() != 2120000 || off.BalanceComposition.Other.rawCents() != 100000 {
		t.Fatalf("feature-off composition=%+v", off.BalanceComposition)
	}
	if off.InvestmentPatrimony != nil {
		t.Fatal("feature-off exposed detail projection")
	}
	for _, account := range off.Accounts {
		if account.InvestmentPatrimony != nil || account.ValuationSource != "" || account.ValuationSourceLabel != "" || account.ValuationReason != "" || account.ValuationCoverage != "" {
			t.Fatalf("feature-off account metadata=%+v", account)
		}
	}
	if above := mf02FindAccount(t, off, "mf02-above"); above.Money.rawCents() != 250000 {
		t.Fatalf("feature-off above value=%d want=250000", above.Money.rawCents())
	}
}

func TestDashboardMF02LegacyBuilderMatchesCanonicalFinancialResolution(t *testing.T) {
	f := mf02SeedFixture(t)
	adminPreview := mf02AssertFinancialParity(t, f, "6m", "")
	legacy, err := BuildDashboardData(f.db, f.admin, f.ws)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Balance.Money.rawCents() != adminPreview.Balance.Money.rawCents() {
		t.Fatalf("legacy balance=%d preview=%d", legacy.Balance.Money.rawCents(), adminPreview.Balance.Money.rawCents())
	}
	if len(legacy.Accounts) != len(adminPreview.Accounts) {
		t.Fatalf("legacy accounts=%d preview=%d", len(legacy.Accounts), len(adminPreview.Accounts))
	}
	for i, account := range legacy.Accounts {
		preview := adminPreview.Accounts[i]
		if account.ID != preview.ID || account.Money.rawCents() != preview.Money.rawCents() || account.ValuationSource != preview.ValuationSource || account.ValuationSourceLabel != preview.ValuationSourceLabel || account.ValuationReason != preview.ValuationReason || account.ValuationCoverage != preview.ValuationCoverage || account.TrendPercent != preview.TrendPercent || account.TrendDirection != preview.TrendDirection {
			t.Fatalf("legacy/preview divergence at %d: legacy=%+v preview=%+v", i, account, preview)
		}
	}
	for _, user := range []string{f.manager, f.user, f.guest} {
		got, err := BuildDashboardData(f.db, user, f.ws)
		if err != nil {
			t.Fatal(err)
		}
		if got.Balance.Money.rawCents() != legacy.Balance.Money.rawCents() {
			t.Fatalf("legacy %s balance=%d want=%d", user, got.Balance.Money.rawCents(), legacy.Balance.Money.rawCents())
		}
		for i, account := range got.Accounts {
			if account.Money.rawCents() != legacy.Accounts[i].Money.rawCents() || account.ValuationSource != legacy.Accounts[i].ValuationSource || account.ValuationSourceLabel != legacy.Accounts[i].ValuationSourceLabel {
				t.Fatalf("legacy %s account %s diverged: %+v vs %+v", user, account.ID, account, legacy.Accounts[i])
			}
		}
	}
}

func TestDashboardMF02DoesNotExposeLegacyPatrimonialDetails(t *testing.T) {
	f := mf02SeedFixture(t)
	bodyTpl := previewTestTemplate(t)
	for _, user := range []string{f.admin, f.manager, f.user, f.guest} {
		data := buildDashboardPreviewDataAt(f.db, user, f.ws, f.now, "6m", "")
		var out strings.Builder
		if err := bodyTpl.ExecuteTemplate(&out, "dashboard-preview-page", data); err != nil {
			t.Fatalf("render %s: %v", user, err)
		}
		body := out.String()
		for _, unwanted := range []string{"data-investment-patrimony", "Posição aplicada conhecida", "Patrimônio aplicado conhecido", "4 aplicação(ões) sem posição válida"} {
			if strings.Contains(body, unwanted) {
				t.Fatalf("dashboard for %s exposed legacy patrimonial detail %q", user, unwanted)
			}
		}
	}
}

func TestDashboardMF02SnapshotOpenFailureIsExplicitAndFailClosed(t *testing.T) {
	f := mf02SeedFixture(t)
	beforeBalance := u01QueryInt64(t, f.db, `SELECT COALESCE(SUM(current_balance), 0) FROM accounts WHERE workspace_id=?`, f.ws)
	beforeTransactions := u01QueryInt64(t, f.db, `SELECT COUNT(*) FROM transactions WHERE workspace_id=?`, f.ws)
	for _, flag := range []string{"true", "false"} {
		t.Run("feature_"+flag, func(t *testing.T) {
			t.Setenv("CONTABASE_FEATURE_INVESTMENTS", flag)
			snapshotErr := errors.New("forced dashboard snapshot open failure")
			openerCalls := 0
			data, err := buildDashboardDataAtWithSnapshotOpener(f.db, f.admin, f.ws, f.now, func(context.Context, *sql.DB) (*sql.Tx, error) {
				openerCalls++
				return nil, snapshotErr
			})
			if openerCalls != 1 {
				t.Fatalf("snapshot opener calls=%d want=1", openerCalls)
			}
			if !errors.Is(err, snapshotErr) {
				t.Fatalf("error=%v want wrapping %q", err, snapshotErr)
			}
			if !reflect.DeepEqual(data, DashboardData{}) {
				t.Fatalf("failed snapshot returned partial dashboard data: %+v", data)
			}
			if data.Balance.Money.rawCents() != 0 || len(data.Accounts) != 0 {
				t.Fatalf("failed snapshot returned financial indicators: balance=%d accounts=%d", data.Balance.Money.rawCents(), len(data.Accounts))
			}
		})
	}
	if got := u01QueryInt64(t, f.db, `SELECT COALESCE(SUM(current_balance), 0) FROM accounts WHERE workspace_id=?`, f.ws); got != beforeBalance {
		t.Fatalf("failed snapshot changed account balances: %d -> %d", beforeBalance, got)
	}
	if got := u01QueryInt64(t, f.db, `SELECT COUNT(*) FROM transactions WHERE workspace_id=?`, f.ws); got != beforeTransactions {
		t.Fatalf("failed snapshot changed transactions: %d -> %d", beforeTransactions, got)
	}

	closed := openTestDB(t)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	closedData, err := BuildDashboardData(closed, f.admin, f.ws)
	if err == nil {
		t.Fatal("BuildDashboardData returned no error for closed database")
	}
	if !reflect.DeepEqual(closedData, DashboardData{}) {
		t.Fatalf("closed database returned partial dashboard data: %+v", closedData)
	}
}
