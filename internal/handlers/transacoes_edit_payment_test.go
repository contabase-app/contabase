package handlers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEditPaymentDateKeepsCompetenceAndDueDate(t *testing.T) {
	tests := []struct {
		name, competence, due, existingPaid, existingSchedule, payment, formType string
		wantStatus, wantPaid, wantSchedule                                       string
		balanceDelta                                                             int64
		wantHistory                                                              int
	}{
		{"overdue", "2026-11-30", "2026-12-01", "", "", "2026-12-05", "despesa", "paid", "2026-12-05", "", -2500, 1},
		{"today", "2026-12-05", "2026-12-05", "", "", "2026-12-05", "despesa", "paid", "2026-12-05", "", -2500, 1},
		{"future", "2026-12-15", "2026-12-15", "", "", "2026-12-05", "despesa", "paid", "2026-12-05", "", -2500, 1},
		{"future override", "2026-12-15", "2026-12-15", "", "", "2026-12-10", "despesa", "pending", "", "2026-12-10", 0, 0},
		{"earlier override", "2026-12-15", "2026-12-15", "", "", "2026-12-03", "receita", "paid", "2026-12-03", "", 2500, 1},
		{"future without confirmation", "2026-12-15", "2026-12-15", "", "", "", "despesa", "pending", "", "", 0, 0},
		{"paid without confirmation", "2026-12-15", "2026-12-15", "2026-12-02", "", "", "despesa", "paid", "2026-12-02", "", 0, 0},
		{"scheduled without confirmation", "2026-12-15", "2026-12-15", "", "2026-12-15", "", "despesa", "pending", "", "2026-12-15", 0, 0},
		{"scheduled paid now", "2026-12-15", "2026-12-15", "", "2026-12-15", "2026-12-05", "receita", "paid", "2026-12-05", "", 2500, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestDB(t)
			defer db.Close()
			seedFormSchedulingScenario(t, db)
			seedBusinessWorkspace(t, db)
			h := fixedEditPaymentHandler(t, db)
			category := "cat-form-expense"
			if tc.formType == "receita" {
				category = "cat-form-income"
			}
			_, err := h.insertTransaction(mapTransactionType(tc.formType), 2500, "Original", "", "", MustCivilWriteDate(tc.competence), "checking-test", "", category, 1, "pending", false, "", "", MustOptionalCivilWriteDate(tc.due), nil, "")
			if err != nil {
				t.Fatal(err)
			}
			var id string
			if err := db.QueryRow(`SELECT id FROM transactions WHERE workspace_id='ws-test' AND description='Original'`).Scan(&id); err != nil {
				t.Fatal(err)
			}
			status := "pending"
			if tc.existingPaid != "" {
				status = "paid"
				execTestSQL(t, db, `UPDATE transactions SET status='paid', paid_at=?, paid_date_civil=? WHERE id=?`, MustCivilWriteDate(tc.existingPaid).LegacyUnix(), tc.existingPaid, id)
				execTestSQL(t, db, `UPDATE accounts SET current_balance = current_balance - 2500 WHERE id='checking-test'`)
			}
			if tc.existingSchedule != "" {
				execTestSQL(t, db, `UPDATE transactions SET scheduled_payment_at=?, scheduled_payment_date_civil=?, scheduled_payment_created_by='user-test' WHERE id=?`, MustCivilWriteDate(tc.existingSchedule).LegacyUnix(), tc.existingSchedule, id)
			}
			before := editPaymentBalance(t, db)
			fields := editPaymentFields(tc.formType, tc.competence, category, status, "single", tc.payment)
			fields["due_date"] = tc.due
			if tc.name == "future" {
				foreign := h
				foreign.WorkspaceID = "other-workspace"
				editPaymentSubmit(t, foreign, id, fields, http.StatusNotFound)
				assertEditPaymentState(t, db, id, "pending", tc.competence, tc.due, "", "", 0)
				if balance := editPaymentBalance(t, db); balance != before {
					t.Fatalf("foreign workspace changed balance to %d", balance)
				}
				fields["payment_date"] = ""
				editPaymentSubmit(t, h, id, fields, http.StatusBadRequest)
				fields["payment_date"] = tc.payment
				execTestSQL(t, db, `CREATE TRIGGER test_reject_edit_payment_history BEFORE INSERT ON transaction_status_history BEGIN SELECT RAISE(ABORT, 'test rollback'); END`)
				editPaymentSubmit(t, h, id, fields, http.StatusInternalServerError)
				execTestSQL(t, db, `DROP TRIGGER test_reject_edit_payment_history`)
				assertEditPaymentState(t, db, id, "pending", tc.competence, tc.due, "", "", 0)
				var description string
				if err := db.QueryRow(`SELECT description FROM transactions WHERE id=?`, id).Scan(&description); err != nil || description != "Original" {
					t.Fatalf("edit was not rolled back: description=%q err=%v", description, err)
				}
			}
			editPaymentSubmit(t, h, id, fields, http.StatusOK)
			assertEditPaymentState(t, db, id, tc.wantStatus, tc.competence, tc.due, tc.wantPaid, tc.wantSchedule, tc.wantHistory)
			if tc.wantHistory == 1 {
				fields["payment_date"] = "2026-12-16"
				editPaymentSubmit(t, h, id, fields, http.StatusOK)
				assertEditPaymentState(t, db, id, tc.wantStatus, tc.competence, tc.due, tc.wantPaid, tc.wantSchedule, 1)
			}
			if tc.name == "scheduled paid now" || tc.name == "future override" {
				beforeDate := time.Date(2026, 12, 9, 23, 59, 59, 0, time.UTC)
				if count, err := RunDueScheduledPayments(context.Background(), db, beforeDate); err != nil || count != 0 {
					t.Fatalf("early execution: count=%d err=%v", count, err)
				}
			}
			if balance := editPaymentBalance(t, db); balance != before+tc.balanceDelta {
				t.Fatalf("balance = %d, want %d", balance, before+tc.balanceDelta)
			}
			if tc.name == "scheduled paid now" {
				afterSchedule := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
				if count, err := RunDueScheduledPayments(context.Background(), db, afterSchedule); err != nil || count != 0 {
					t.Fatalf("stale schedule: count=%d err=%v", count, err)
				}
			}
		})
	}
}

func TestEditPaymentDateForRecurringAndInstallmentScopes(t *testing.T) {
	for _, series := range []string{"recurring", "installments"} {
		for _, scope := range []string{"single", "future", "all"} {
			for _, payment := range []string{"2026-12-05", "2026-12-10"} {
				t.Run(series+"/"+scope+"/"+payment, func(t *testing.T) {
					db := openTestDB(t)
					defer db.Close()
					h := fixedEditPaymentHandler(t, db)
					var ids [3]string
					if series == "recurring" {
						_, seriesID, _ := versionedSeedProducedRule(t, db, "business", "Original", "2026-11-15", "2026-11-20", "", 3)
						for index := range ids {
							ids[index] = versionedTxIDBySequence(t, db, seriesID, int64(index+1))
						}
					} else {
						seedInvoicePaymentScenario(t, db)
						seedRecurringExpenseCategory(t, db)
						seedBusinessWorkspace(t, db)
						_, err := h.insertTransaction("EXPENSE", 7500, "Original", "", "", MustCivilWriteDate("2026-11-15"), "checking-test", "", "cat-expense-rec", 3, "pending", false, "", "", MustOptionalCivilWriteDate("2026-11-20"), nil, "")
						if err != nil {
							t.Fatal(err)
						}
						for index := range ids {
							if err := db.QueryRow(`SELECT id FROM transactions WHERE description='Original' AND installment_number=?`, index+1).Scan(&ids[index]); err != nil {
								t.Fatal(err)
							}
						}
					}
					fields := editPaymentFields("despesa", "2026-12-15", "cat-expense-rec", "pending", scope, payment)
					fields["due_date"] = "2026-12-20"
					if series == "recurring" {
						fields["lancamento_fixo"] = "on"
						fields["recorrencia"] = "MONTHLY"
					}
					before := editPaymentBalance(t, db)
					editPaymentSubmit(t, h, ids[1], fields, http.StatusOK)
					assertEditPaymentState(t, db, ids[0], "pending", "2026-11-15", "2026-11-20", "", "", 0)
					assertEditPaymentState(t, db, ids[2], "pending", "2027-01-15", "2027-01-20", "", "", 0)
					wantBalance := before
					if payment == "2026-12-05" {
						assertEditPaymentState(t, db, ids[1], "paid", "2026-12-15", "2026-12-20", payment, "", 1)
						wantBalance -= 2500
					} else {
						assertEditPaymentState(t, db, ids[1], "pending", "2026-12-15", "2026-12-20", "", payment, 0)
					}
					if balance := editPaymentBalance(t, db); balance != wantBalance {
						t.Fatalf("balance = %d, want %d", balance, wantBalance)
					}
					for index, id := range ids {
						var description string
						if err := db.QueryRow(`SELECT description FROM transactions WHERE id=?`, id).Scan(&description); err != nil {
							t.Fatal(err)
						}
						want := "Original"
						if index == 1 || scope == "all" || (scope == "future" && index == 2) {
							want = fields["descricao"]
						}
						if description != want {
							t.Fatalf("item %d description = %q, want %q", index+1, description, want)
						}
					}
				})
			}
		}
	}
}

func fixedEditPaymentHandler(t *testing.T, db *sql.DB) TransactionHandler {
	t.Helper()
	t.Setenv("CONTABASE_TIMEZONE", "America/Sao_Paulo")
	h := testPaidInvoiceMutationHandler(db)
	h.testHooks = &recurringEditTestHooks{editNow: func() time.Time {
		return time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	}}
	return h
}

func editPaymentFields(formType, date, category, status, scope, payment string) map[string]string {
	fields := map[string]string{
		"tipo": formType, "valor": "25,00", "descricao": "Editado", "data": date,
		"origem_conta_id": "checking-test", "categoria_id": category, "status_pagamento": status,
		"escopo_edicao": scope, "invoice_assignment_mode": "preserve",
	}
	if payment != "" {
		fields["status_pagamento"] = "paid"
		fields["payment_date"] = payment
	}
	return fields
}

func editPaymentSubmit(t *testing.T, h TransactionHandler, id string, fields map[string]string, wantCode int) {
	t.Helper()
	rr := httptest.NewRecorder()
	request := newMultipartUpdateRequest(t, "/transacoes/"+id, fields)
	request.Method = http.MethodPut
	request.Header.Set("HX-Request", "true")
	h.HandleAtualizarTransacao(rr, request, id)
	if rr.Code != wantCode {
		t.Fatalf("status = %d, want %d, body = %q", rr.Code, wantCode, rr.Body.String())
	}
}

func editPaymentBalance(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var balance int64
	if err := db.QueryRow(`SELECT current_balance FROM accounts WHERE id='checking-test' AND workspace_id='ws-test'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}

func assertEditPaymentState(t *testing.T, db *sql.DB, id, wantStatus, wantDate, wantDue, wantPaid, wantSchedule string, wantHistory int) {
	t.Helper()
	var status, dateCivil, dueCivil string
	var date, due int64
	var paid, scheduled sql.NullInt64
	var paidCivil, scheduledCivil, scheduledBy sql.NullString
	if err := db.QueryRow(`
		SELECT status, date, date_civil, due_date, due_date_civil, paid_at, paid_date_civil,
		       scheduled_payment_at, scheduled_payment_date_civil, scheduled_payment_created_by
		FROM transactions WHERE id=? AND workspace_id='ws-test'
	`, id).Scan(&status, &date, &dateCivil, &due, &dueCivil, &paid, &paidCivil, &scheduled, &scheduledCivil, &scheduledBy); err != nil {
		t.Fatal(err)
	}
	if status != wantStatus {
		t.Errorf("status = %q, want %q", status, wantStatus)
	}
	assertCivilPair(t, "competence", date, dateCivil, wantDate)
	assertCivilPair(t, "due", due, dueCivil, wantDue)
	if wantPaid != "" {
		assertCivilPair(t, "payment", paid.Int64, paidCivil.String, wantPaid)
	} else if paid.Valid || paidCivil.Valid {
		t.Errorf("payment = %v/%v, want NULL", paid, paidCivil)
	}
	if wantSchedule != "" {
		assertFormScheduledState(t, status, scheduled, scheduledCivil, scheduledBy, paid, wantSchedule)
	} else if scheduled.Valid || scheduledCivil.Valid || scheduledBy.Valid {
		t.Errorf("schedule = %v/%v/%v, want NULL", scheduled, scheduledCivil, scheduledBy)
	}
	var history int
	if err := db.QueryRow(`SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id=? AND workspace_id='ws-test'`, id).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != wantHistory {
		t.Errorf("history = %d, want %d", history, wantHistory)
	}
}
