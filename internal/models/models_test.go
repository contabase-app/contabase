package models

import "testing"

func TestHasPermissionUsesFixedRoleMatrix(t *testing.T) {
	cases := []struct {
		name       string
		role       string
		permission string
		want       bool
	}{
		{"admin has global backup permission by role", RoleAdmin, PermissionBackupExport, true},
		{"manager can read reports by role", RoleManager, PermissionReportsView, true},
		{"manager can delete contacts by role", RoleManager, PermissionContactsDelete, true},
		{"manager cannot export backup by role", RoleManager, PermissionBackupExport, false},
		{"user can read transactions by role", RoleUser, "transactions:read", true},
		{"user can read dashboard by role", RoleUser, "dashboard:read", true},
		{"user cannot update invoice status by role", RoleUser, "invoices:status_update", false},
		{"manager can update invoice status by role", RoleManager, "invoices:status_update", true},
		{"admin can settle transactions", RoleAdmin, PermissionTransactionsSettle, true},
		{"manager can settle transactions", RoleManager, PermissionTransactionsSettle, true},
		{"user can settle transactions", RoleUser, PermissionTransactionsSettle, true},
		{"user cannot update transactions", RoleUser, "transactions:update", false},
		{"manager can update transactions", RoleManager, "transactions:update", true},
		{"user cannot delete transactions", RoleUser, "transactions:delete", false},
		{"user cannot read reports by role", RoleUser, PermissionReportsView, false},
		{"user cannot delete contacts by role", RoleUser, PermissionContactsDelete, false},
		{"user cannot write config by role", RoleUser, "config:write", false},
		{"admin can read investments", RoleAdmin, PermissionInvestmentsRead, true},
		{"admin can write investments", RoleAdmin, PermissionInvestmentsWrite, true},
		{"manager can read investments", RoleManager, PermissionInvestmentsRead, true},
		{"manager can write investments", RoleManager, PermissionInvestmentsWrite, true},
		{"user can read investments", RoleUser, PermissionInvestmentsRead, true},
		{"user cannot write investments", RoleUser, PermissionInvestmentsWrite, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := &WorkspaceMember{Role: tc.role}
			if got := HasPermission(member, tc.permission); got != tc.want {
				t.Fatalf("HasPermission(%s, %s) = %v, want %v", tc.role, tc.permission, got, tc.want)
			}
		})
	}
}

func TestCustomPermissionsAreIgnoredForMVP(t *testing.T) {
	member := &WorkspaceMember{
		Role: RoleUser,
		CustomPermissions: []string{
			PermissionBackupExport,
			PermissionContactsDelete,
			PermissionAdminAuditRead,
			PermissionWorkspaceAdmin,
			PermissionWorkspaceEdit,
			PermissionReportsView,
			"members:write",
			"config:write",
		},
	}

	for _, permission := range member.CustomPermissions {
		if HasPermission(member, permission) {
			t.Fatalf("custom permission %q unexpectedly granted access", permission)
		}
		if IsAllowedCustomPermission(permission) {
			t.Fatalf("custom permission %q unexpectedly accepted for submission", permission)
		}
	}
}

func TestInvestmentPermissionTokens(t *testing.T) {
	if PermissionInvestmentsRead != "investments:read" || PermissionInvestmentsWrite != "investments:write" {
		t.Fatalf("unexpected investment tokens: %q / %q", PermissionInvestmentsRead, PermissionInvestmentsWrite)
	}
	if PermissionInvestmentsRead == "" || PermissionInvestmentsWrite == "" || PermissionInvestmentsRead == PermissionInvestmentsWrite {
		t.Fatal("investment tokens must be nonempty and distinct")
	}
}

func TestInvestmentPermissionsPreserveRoleMatrix(t *testing.T) {
	for _, role := range []string{RoleAdmin, RoleManager, RoleUser, "UNKNOWN", "OWNER", ""} {
		t.Run(role, func(t *testing.T) {
			member := &WorkspaceMember{Role: role}
			readWant := role == RoleAdmin || role == RoleManager || role == RoleUser
			writeWant := role == RoleAdmin || role == RoleManager
			for token, want := range map[string]bool{
				PermissionInvestmentsRead:  readWant,
				PermissionInvestmentsWrite: writeWant,
				"investments:unknown":      role == RoleAdmin,
			} {
				if got := HasPermission(member, token); got != want {
					t.Errorf("HasPermission(%q, %q) = %v, want %v", role, token, got, want)
				}
			}
			for _, token := range []string{"", " \t\n"} {
				if HasPermission(member, token) {
					t.Errorf("role %q accepted empty token %q", role, token)
				}
			}
		})
	}
	for _, token := range []string{PermissionInvestmentsRead, PermissionInvestmentsWrite} {
		if HasPermission(nil, token) {
			t.Errorf("nil member accepted %q", token)
		}
	}
}

func TestInvestmentCustomPermissionsRemainInert(t *testing.T) {
	for _, token := range []string{PermissionInvestmentsRead, PermissionInvestmentsWrite, " INVESTMENTS:WRITE "} {
		if IsAllowedCustomPermission(token) {
			t.Errorf("custom permission %q unexpectedly allowed", token)
		}
	}
	for _, role := range []string{RoleManager, RoleUser} {
		for _, raw := range []string{"", "[]", `["investments:read"]`, `["investments:write"]`,
			`["investments:read","investments:write"]`, "investments:read,investments:write"} {
			t.Run(role+"/"+raw, func(t *testing.T) {
				member := &WorkspaceMember{Role: role, CustomPermissionsRaw: raw}
				for _, hydrated := range []bool{false, true} {
					if hydrated {
						member.CustomPermissions = ParsePermissionList(raw)
					}
					readWant := role == RoleManager || role == RoleUser
					if got := HasPermission(member, PermissionInvestmentsRead); got != readWant {
						t.Errorf("custom list changed read to %v (hydrated=%v)", got, hydrated)
					}
					// USER must never gain investment write through custom_permissions.
					writeWant := role == RoleManager
					if got := HasPermission(member, PermissionInvestmentsWrite); got != writeWant {
						t.Errorf("custom list changed write to %v (hydrated=%v)", got, hydrated)
					}
					if !HasPermission(member, "transactions:read") {
						t.Error("legacy read permission lost")
					}
				}
			})
		}
	}
	// An unknown role with legacy custom investment tokens must remain denied.
	unknown := &WorkspaceMember{Role: "UNKNOWN", CustomPermissionsRaw: `["investments:read","investments:write"]`}
	for _, token := range []string{PermissionInvestmentsRead, PermissionInvestmentsWrite} {
		if HasPermission(unknown, token) {
			t.Errorf("unknown role gained %q from custom_permissions", token)
		}
	}
}

func TestInvestmentPermissionsDoNotIntroduceWriteReadInheritance(t *testing.T) {
	// No current role has only investments:write. Use the existing fixed-role
	// counterexample to guard against introducing generic write -> read logic.
	member := &WorkspaceMember{Role: RoleManager}
	if !HasPermission(member, "goals:write") || HasPermission(member, "goals:read") {
		t.Fatal("write must not implicitly grant the corresponding read token")
	}
	// Role defaults grant USER investment read only; custom investment write
	// must remain inert instead of turning into write or an extra grant.
	user := &WorkspaceMember{Role: RoleUser}
	user.SetCustomPermissions([]string{PermissionInvestmentsWrite})
	if HasPermission(user, PermissionInvestmentsWrite) {
		t.Fatal("custom investment write must not grant write")
	}
	if !HasPermission(user, PermissionInvestmentsRead) {
		t.Fatal("role default investment read was lost")
	}
	// A write token for a role without any investment grant must not imply read.
	unknown := &WorkspaceMember{Role: "UNKNOWN"}
	unknown.SetCustomPermissions([]string{PermissionInvestmentsWrite})
	if HasPermission(unknown, PermissionInvestmentsWrite) || HasPermission(unknown, PermissionInvestmentsRead) {
		t.Fatal("write must not imply read for an unauthorized role")
	}
}

func TestTransactionsSettlePermissionMatrixAndCustomInert(t *testing.T) {
	if PermissionTransactionsSettle != "transactions:settle" {
		t.Fatalf("unexpected settle token %q", PermissionTransactionsSettle)
	}
	for _, tc := range []struct {
		role string
		want bool
	}{
		{RoleAdmin, true},
		{RoleManager, true},
		{RoleUser, true},
		{"UNKNOWN", false},
		{"OWNER", false},
		{"", false},
	} {
		member := &WorkspaceMember{Role: tc.role}
		if got := HasPermission(member, PermissionTransactionsSettle); got != tc.want {
			t.Fatalf("role %q settle = %v, want %v", tc.role, got, tc.want)
		}
	}
	if HasPermission(nil, PermissionTransactionsSettle) {
		t.Fatal("nil member must not settle")
	}
	for _, token := range []string{PermissionTransactionsSettle, " TRANSACTIONS:SETTLE "} {
		if IsAllowedCustomPermission(token) {
			t.Fatalf("custom permission token %q must stay inert", token)
		}
	}
	user := &WorkspaceMember{Role: RoleUser, CustomPermissions: []string{PermissionTransactionsSettle, "transactions:update", "transactions:delete", "invoices:status_update", PermissionInvestmentsWrite}}
	if !HasPermission(user, PermissionTransactionsSettle) {
		t.Fatal("USER role default must include transactions:settle")
	}
	for _, forbidden := range []string{"transactions:update", "transactions:delete", "invoices:status_update", PermissionInvestmentsWrite} {
		if HasPermission(user, forbidden) {
			t.Fatalf("USER unexpectedly gained %q", forbidden)
		}
	}
	unknown := &WorkspaceMember{Role: "VIEWER", CustomPermissionsRaw: `["transactions:settle"]`}
	if HasPermission(unknown, PermissionTransactionsSettle) {
		t.Fatal("unknown role gained transactions:settle from custom_permissions")
	}
}
