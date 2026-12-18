package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestInvestimentosMF02DashboardAuthTenantAndNoDetails(t *testing.T) {
	h := seedInvestimentosI32A(t)

	unauth := h.request(t, "GET", "/", "", nil, false, false)
	requireInvestimentosStatus(t, unauth, http.StatusSeeOther)
	if unauth.Header().Get("Location") != "/login" {
		t.Fatalf("unauthenticated dashboard redirect=%q", unauth.Header().Get("Location"))
	}

	for _, user := range []string{"admin-user", "manager-user", "regular-user"} {
		session := h.session(t, user, "workspace-rbac")
		rr := h.request(t, "GET", "/", session, nil, false, false)
		requireInvestimentosStatus(t, rr, http.StatusOK)
		body := rr.Body.String()
		for _, forbidden := range []string{
			"data-investment-patrimony", "Posição aplicada conhecida", "Patrimônio aplicado conhecido",
			"Aplicação sigilosa estrangeira", "9.999.999,99", "Investimento B",
		} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s dashboard exposed %q", user, forbidden)
			}
		}
		if !strings.Contains(body, "Investimento A") && !strings.Contains(body, "Outra corretora") {
			t.Fatalf("%s dashboard missing own workspace accounts", user)
		}
	}

	// Session pointing at a workspace without membership must not render the
	// dashboard even though the user is active and authenticated.
	outsider := h.session(t, "regular-user", "workspace-b")
	rr := h.request(t, "GET", "/", outsider, nil, false, false)
	requireInvestimentosStatus(t, rr, http.StatusSeeOther)
	if rr.Header().Get("Location") != "/login" {
		t.Fatalf("no-membership dashboard redirect=%q", rr.Header().Get("Location"))
	}
	if strings.Contains(rr.Body.String(), "Investimento A") {
		t.Fatal("no-membership response leaked workspace financial data")
	}

	// The actual foreign workspace renders only its own tenant data.
	foreign := h.session(t, "admin-user", "workspace-b")
	rr = h.request(t, "GET", "/", foreign, nil, false, false)
	requireInvestimentosStatus(t, rr, http.StatusOK)
	foreignBody := rr.Body.String()
	if strings.Contains(foreignBody, "Investimento A") || strings.Contains(foreignBody, "Outra corretora") || strings.Contains(foreignBody, "Corrente A") {
		t.Fatal("foreign workspace dashboard leaked workspace-rbac data")
	}
	if !strings.Contains(foreignBody, "Investimento B") {
		t.Fatal("foreign workspace dashboard missing its own account")
	}
	for _, forbidden := range []string{"data-investment-patrimony", "Posição aplicada conhecida", "Patrimônio aplicado conhecido"} {
		if strings.Contains(foreignBody, forbidden) {
			t.Fatalf("foreign dashboard exposed legacy detail %q", forbidden)
		}
	}
}
