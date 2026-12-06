package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func previewAccountsForLimitTest(n int) []PreviewAccount {
	accounts := make([]PreviewAccount, 0, n)
	for i := 0; i < n; i++ {
		accounts = append(accounts, PreviewAccount{
			AccountCard: AccountCard{
				ID:             fmt.Sprintf("limit-acc-%03d", i),
				Name:           fmt.Sprintf("Conta teste %03d", i),
				TypeLabel:      "Conta Corrente",
				Money:          MoneyMinor(int64(i+1) * 100),
				TrendPercent:   "0,0%",
				TrendDirection: "flat",
			},
			ToneClass: fmt.Sprintf("cbp-avatar-tone-%d", i%5),
		})
	}
	return accounts
}

// The Dashboard account list must render every eligible account and never
// reintroduce the old first-six/expand control.
func TestDashboardPreviewAccountsRenderAllWithoutLimiter(t *testing.T) {
	for _, count := range []int{0, 1, 6, 8, 11, 50} {
		t.Run(fmt.Sprintf("%d_accounts", count), func(t *testing.T) {
			data := DashboardPreviewData{
				MonthFilter:     PreviewMonthFilter{IsCurrent: true},
				PreviewAccounts: previewAccountsForLimitTest(count),
			}
			var out strings.Builder
			if err := previewTestTemplate(t).ExecuteTemplate(&out, "dashboard-preview-accounts", data); err != nil {
				t.Fatalf("render accounts: %v", err)
			}
			body := out.String()
			if got := strings.Count(body, `class="cbp-account-row"`); got != count {
				t.Fatalf("account rows = %d, want %d", got, count)
			}
			for _, forbidden := range []string{"cbp-more", "Ver todas as", "Mostrar mais", "Mostrar todas"} {
				if strings.Contains(body, forbidden) {
					t.Fatalf("rendered accounts must not contain %q", forbidden)
				}
			}
			if count == 0 {
				if !strings.Contains(body, "Nenhuma conta cadastrada.") {
					t.Fatal("zero-account state missing")
				}
				return
			}
			if !strings.Contains(body, fmt.Sprintf("%d contas", count)) {
				t.Fatalf("real account counter missing for %d accounts", count)
			}
			if !strings.Contains(body, `href="/lancamentos"`) || !strings.Contains(body, "Extrato") {
				t.Fatal("Extrato link missing")
			}
			last := -1
			for i := 0; i < count; i++ {
				name := fmt.Sprintf("Conta teste %03d", i)
				index := strings.Index(body, name)
				if index < 0 || index <= last {
					t.Fatalf("account %q missing or out of order", name)
				}
				last = index
			}
		})
	}
}

func TestPreviewAccountsMappingDoesNotLimit(t *testing.T) {
	accounts := make([]AccountCard, 50)
	for i := range accounts {
		accounts[i] = AccountCard{ID: fmt.Sprintf("acc-%03d", i), Name: fmt.Sprintf("Conta %03d", i)}
	}
	if got := len(buildPreviewAccounts(accounts)); got != 50 {
		t.Fatalf("mapped preview accounts = %d, want 50", got)
	}
}

func TestDashboardPreviewAccountsIncludeAllWorkspaceAccounts(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	db := openTestDB(t)
	defer db.Close()
	base := seedF1Base(t, db, "ws-accounts-limit")
	for i := 0; i < 11; i++ {
		addF1Account(t, db, fmt.Sprintf("extra-%02d", i), base.ws, "CHECKING", 1000, now.Unix())
	}
	other := seedF1Base(t, db, "ws-accounts-limit-other")
	addF1Account(t, db, "foreign-account", other.ws, "CHECKING", 999999, now.Unix())

	data := buildDashboardPreviewDataAt(db, base.user, base.ws, now, "6m", "")
	// seedF1Base contributes one non-card account; the eleven extras must all
	// be present, and the foreign workspace account must not leak.
	if len(data.PreviewAccounts) != 12 {
		t.Fatalf("preview accounts = %d, want 12", len(data.PreviewAccounts))
	}
	seen := make(map[string]bool, len(data.PreviewAccounts))
	for _, account := range data.PreviewAccounts {
		seen[account.ID] = true
	}
	for i := 0; i < 11; i++ {
		id := fmt.Sprintf("extra-%02d", i)
		if !seen[id] {
			t.Fatalf("workspace account %q missing from preview", id)
		}
	}
	if seen["foreign-account"] {
		t.Fatal("foreign workspace account leaked into preview")
	}
}
