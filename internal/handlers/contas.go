package handlers

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/contabase-app/contabase/internal/models"
)

type ContasHandler struct {
	DB          *sql.DB
	Templates   TemplateEngine
	WorkspaceID string
	UserID      string
	Role        string
}

type ContasData struct {
	AppShellAccess
	OOB                       bool
	Title                     string
	UserName                  string
	UserInitials              string
	ProfilePhotoURL           string
	NotificationCount         int
	MesAtual                  int
	AnoAtual                  int
	Aba                       string
	PeriodoRef                string
	MonthSelectorHXGet        string
	MonthSelectorHXSelect     string
	MonthSelectorHXTarget     string
	MonthSelectorHXSwap       string
	MonthSelectorPartial      string
	MonthSelectorPrevQuery    string
	MonthSelectorNextQuery    string
	MonthSelectorCurrentQuery string
	MesAnteriorURL            string
	MesSeguinteURL            string
	CurrentMonthURL           string
	MonthOptions              []MonthOption
	Busca                     string
	HasFilters                bool
	Payables                  []PendingItemRow
	Receivables               []PendingItemRow
	Transfers                 []PendingItemRow
	TotalPayables             MoneyDisplay
	TotalReceivables          MoneyDisplay
	TotalOverdueReceivabs     MoneyDisplay
	IsBusiness                bool
	ActiveWorkspaceName       string
	PaymentAccounts           []PaymentAccountOption
	HideDeleteHint            bool
}

type PendingItemRow struct {
	ID                          string
	Description                 string
	Amount                      int64
	AmountMoney                 MoneyDisplay
	DueDateUnix                 int64
	DueDate                     string
	DateLabel                   string
	AccountName                 string
	AccountProviderSlug         string
	AccountColor                string
	ProviderMark                string
	ProviderLogoPath            string
	DestinationAccountName      string
	DestinationAccountColor     string
	DestinationProviderMark     string
	DestinationProviderLogoPath string
	ContactName                 string
	IsOverdue                   bool
	IsScheduled                 bool
	IsTransfer                  bool
	IsRecurring                 bool
	InstallmentNumber           int64
	TotalInstallments           int64
	HasInstallmentInfo          bool
	StatusIcon                  string
	StatusTone                  string
	StatusTitle                 string
	ScheduledPaymentAtDisplay   string
	IsInvoice                   bool
	PaymentAccountID            string
	PaymentAccountChangeAllowed bool
	AccountType                 string
	IsProtected                 bool
	DisablePayment              bool
	HideEdit                    bool
	HideDelete                  bool
}

func (h *ContasHandler) applyOperationalPresentation(data *ContasData) {
	if h == nil || data == nil {
		return
	}
	canUpdate := rolePermissionForPresentationOnly(h.Role, "transactions:update")
	canDelete := rolePermissionForPresentationOnly(h.Role, "transactions:delete")
	canSettle := rolePermissionForPresentationOnly(h.Role, models.PermissionTransactionsSettle)
	canManageStatus := rolePermissionForPresentationOnly(h.Role, "invoices:status_update")
	data.HideDeleteHint = !canDelete
	applyRows := func(rows []PendingItemRow) {
		for i := range rows {
			row := &rows[i]
			row.HideEdit = !canUpdate
			row.HideDelete = !canDelete
			if row.IsInvoice {
				row.DisablePayment = true
				continue
			}
			if canManageStatus {
				row.DisablePayment = false
				continue
			}
			eligible := canSettle &&
				operationalSettlementAccountType(row.AccountType) &&
				!row.IsProtected
			row.DisablePayment = !eligible
		}
	}
	applyRows(data.Payables)
	applyRows(data.Receivables)
	for i := range data.Transfers {
		row := &data.Transfers[i]
		row.HideEdit = !canUpdate
		row.HideDelete = !canDelete
		row.DisablePayment = !canManageStatus
	}
}

func (h *ContasHandler) HandleContasConceito(w http.ResponseWriter, r *http.Request) {
	t0 := time.Now()
	reqID := perfReqID()
	dbB := dbSnap(h.DB)

	now := appTime(time.Now())
	mes := int(now.Month())
	ano := now.Year()
	periodo := strings.TrimSpace(r.URL.Query().Get("periodo"))
	if periodo != "" {
		parts := strings.Split(periodo, "-")
		if len(parts) == 2 {
			if parsedAno, err := strconv.Atoi(parts[0]); err == nil && parsedAno >= 2020 && parsedAno <= now.Year()+10 {
				ano = parsedAno
			}
			if parsedMes, err := strconv.Atoi(parts[1]); err == nil && parsedMes >= 1 && parsedMes <= 12 {
				mes = parsedMes
			}
		}
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	aba := normalizeContasAba(r.URL.Query().Get("aba"))
	partial := r.URL.Query().Get("partial")

	var data ContasData
	var templateName string
	switch partial {
	case "lista":
		templateName = "contas-list"
		var payables, receivables, transfers []PendingItemRow
		var err error
		switch aba {
		case "receber":
			tQ := time.Now()
			receivables, err = queryPendingItemsFiltered(h.DB, h.WorkspaceID, "INCOME", false, mes, ano, q)
			perfStep(reqID, "Contas", "queryReceivables", time.Since(tQ))
		case "transferir":
			tQ := time.Now()
			transfers, err = queryPendingTransfersFiltered(h.DB, h.WorkspaceID, mes, ano, q)
			perfStep(reqID, "Contas", "queryTransfers", time.Since(tQ))
		default:
			tQ := time.Now()
			payables, err = queryPendingItemsFiltered(h.DB, h.WorkspaceID, "EXPENSE", false, mes, ano, q)
			perfStep(reqID, "Contas", "queryPayables", time.Since(tQ))
		}
		if err != nil {
			log.Printf("query contas partial error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		data = ContasData{
			Aba:         aba,
			Busca:       q,
			HasFilters:  q != "",
			Payables:    payables,
			Receivables: receivables,
			Transfers:   transfers,
		}
	default:
		selectedMonth := time.Date(ano, time.Month(mes), 1, 0, 0, 0, 0, time.UTC)

		// A busca da aba A Transferir é local àquela lista. Os três KPIs
		// continuam representando o período e não devem ser filtrados por ela.
		kpiSearch := q
		if aba == "transferir" {
			kpiSearch = ""
		}

		tQ1 := time.Now()
		payables, err := queryPendingItemsFiltered(h.DB, h.WorkspaceID, "EXPENSE", false, mes, ano, kpiSearch)
		perfStep(reqID, "Contas", "queryPayables", time.Since(tQ1))
		if err != nil {
			log.Printf("query payables error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		tQ2 := time.Now()
		receivables, err := queryPendingItemsFiltered(h.DB, h.WorkspaceID, "INCOME", false, mes, ano, kpiSearch)
		perfStep(reqID, "Contas", "queryReceivables", time.Since(tQ2))
		if err != nil {
			log.Printf("query receivables error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		tQ3 := time.Now()
		overdueReceivables, err := queryPendingItemsFiltered(h.DB, h.WorkspaceID, "INCOME", true, mes, ano, kpiSearch)
		perfStep(reqID, "Contas", "queryOverdue", time.Since(tQ3))
		if err != nil {
			log.Printf("query overdue receivables error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		var transfers []PendingItemRow
		if aba == "transferir" {
			tQ4 := time.Now()
			transfers, err = queryPendingTransfersFiltered(h.DB, h.WorkspaceID, mes, ano, q)
			perfStep(reqID, "Contas", "queryTransfers", time.Since(tQ4))
			if err != nil {
				log.Printf("query transfers error: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
		}
		data = ContasData{
			Aba:                       aba,
			MesAtual:                  mes,
			AnoAtual:                  ano,
			PeriodoRef:                fmt.Sprintf("%04d-%02d", ano, mes),
			MonthSelectorHXGet:        "/contas",
			MonthSelectorHXTarget:     "#contas-body",
			MonthSelectorHXSwap:       "outerHTML",
			MonthSelectorPartial:      "content",
			MonthSelectorPrevQuery:    contasMonthQuery(int(selectedMonth.AddDate(0, -1, 0).Month()), selectedMonth.AddDate(0, -1, 0).Year(), q, aba),
			MonthSelectorNextQuery:    contasMonthQuery(int(selectedMonth.AddDate(0, 1, 0).Month()), selectedMonth.AddDate(0, 1, 0).Year(), q, aba),
			MonthSelectorCurrentQuery: contasMonthQuery(int(now.Month()), now.Year(), q, aba),
			MesAnteriorURL:            "/contas?" + contasMonthQuery(int(selectedMonth.AddDate(0, -1, 0).Month()), selectedMonth.AddDate(0, -1, 0).Year(), q, aba),
			MesSeguinteURL:            "/contas?" + contasMonthQuery(int(selectedMonth.AddDate(0, 1, 0).Month()), selectedMonth.AddDate(0, 1, 0).Year(), q, aba),
			CurrentMonthURL:           "/contas?" + contasMonthQuery(int(now.Month()), now.Year(), q, aba),
			MonthOptions:              buildContasMonthOptions(selectedMonth, q, aba),
			Busca:                     q,
			HasFilters:                q != "",
			Payables:                  payables,
			Receivables:               receivables,
			Transfers:                 transfers,
			TotalPayables:             MoneyMinor(sumPendingAmount(payables)),
			TotalReceivables:          MoneyMinor(sumPendingAmount(receivables)),
			TotalOverdueReceivabs:     MoneyMinor(sumPendingAmount(overdueReceivables)),
		}
		if partial == "content" {
			templateName = "contas-body"
		} else {
			templateName = "contas-page"
			data.Title = "Contas"
			data.UserName, data.UserInitials = queryDashboardUser(h.DB, h.UserID)
			data.ProfilePhotoURL = queryUserProfilePhotoURL(h.DB, h.UserID)
			data.NotificationCount = queryDashboardNotificationCount(h.DB, h.UserID, h.WorkspaceID)
			data.IsBusiness = workspaceType(h.DB, h.WorkspaceID) == models.WorkspaceTypeBusiness
			data.AppShellAccess = QueryAppShellAccess(h.DB, h.WorkspaceID, h.UserID, data.IsBusiness)
			data.ActiveWorkspaceName = queryWorkspaceName(h.DB, h.WorkspaceID)
		}
	}
	perfStep(reqID, "Contas", "buildData", time.Since(t0))
	h.applyOperationalPresentation(&data)
	data.PaymentAccounts, _ = queryPaymentAccountOptionsForRole(h.DB, h.WorkspaceID, h.Role)

	tR := time.Now()
	var buf bytes.Buffer
	if err := h.Templates.ExecuteTemplate(&buf, templateName, data); err != nil {
		log.Printf("template contas error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	perfStep(reqID, "Contas", "templateRender", time.Since(tR))

	dbA := dbSnap(h.DB)
	perfDBDelta(reqID, "Contas", "total", dbB, dbA)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if partial == "content" {
		cleanQ := url.Values{}
		cleanQ.Set("periodo", fmt.Sprintf("%04d-%02d", ano, mes))
		if q != "" {
			cleanQ.Set("q", q)
		}
		if aba != "pagar" {
			cleanQ.Set("aba", aba)
		}
		w.Header().Set("HX-Replace-Url", "/contas?"+cleanQ.Encode())
	}
	if partial == "lista" {
		cleanQ := url.Values{}
		cleanQ.Set("periodo", fmt.Sprintf("%04d-%02d", ano, mes))
		cleanQ.Set("aba", aba)
		if q != "" {
			cleanQ.Set("q", q)
		}
		w.Header().Set("HX-Replace-Url", "/contas?"+cleanQ.Encode())
	}
	perfRequest(reqID, r, time.Since(t0), buf.Len())
	buf.WriteTo(w)
}

func queryPendingItems(db *sql.DB, workspaceID, itemType string, onlyOverdue bool) ([]PendingItemRow, error) {
	return queryPendingItemsFiltered(db, workspaceID, itemType, onlyOverdue, 0, 0, "")
}

func queryPendingItemsFiltered(db *sql.DB, workspaceID, itemType string, onlyOverdue bool, mes, ano int, search string) ([]PendingItemRow, error) {
	invoicePendingSubquery := `(
			COALESCE((
				SELECT SUM(CASE WHEN t.type = 'EXPENSE' THEN ` + transactionNetAmountTSQL + ` ELSE 0 END)
				FROM transactions t
				WHERE t.workspace_id = a.workspace_id AND t.invoice_id = i.id
			), 0) - ` + invoiceGeneralRefundTotalIASQL + `
			- ` + invoiceEffectivePaidSQLExpr + `
		)`

	sqlQuery := `
		SELECT id, description, amount, due_ref, account_name, contact_name, scheduled_payment_at, is_invoice, account_id, account_type, provider_slug, account_color, has_recurring_rule, is_protected FROM (
			SELECT
				t.id AS id,
				COALESCE(t.description, '') AS description,
				t.amount AS amount,
				COALESCE(t.due_date, t.date) AS due_ref,
				COALESCE(a.name, '') AS account_name,
				COALESCE(c.name, '') AS contact_name,
				t.scheduled_payment_at AS scheduled_payment_at,
				0 AS is_invoice,
				t.account_id AS account_id,
				a.type AS account_type,
				COALESCE(a.provider_slug, '') AS provider_slug,
				COALESCE(NULLIF(a.color, ''), '') AS account_color,
				CASE WHEN t.recurring_rule_id IS NOT NULL THEN 1 ELSE 0 END AS has_recurring_rule,
				CASE WHEN COALESCE(t.effect_mode, 'STANDARD') != 'STANDARD'
					OR a.archived_at IS NOT NULL
					OR substr(t.id, 1, 20) = 'investment-purchase:'
					OR (COALESCE(TRIM(t.destination_account_id), '') != '' AND t.destination_account_id != t.account_id)
					OR COALESCE(TRIM(t.invoice_id), '') != ''
					OR COALESCE(TRIM(t.invoice_override_id), '') != ''
					OR EXISTS (
						SELECT 1 FROM invoice_payments ip
						WHERE ip.workspace_id = t.workspace_id
						  AND (ip.transaction_id = t.id OR ip.reversal_transaction_id = t.id)
					)
					OR EXISTS (
						SELECT 1 FROM investment_cancellations ic
						WHERE ic.workspace_id = t.workspace_id
						  AND (ic.original_transaction_id = t.id OR ic.compensation_transaction_id = t.id)
					)
				THEN 1 ELSE 0 END AS is_protected
			FROM transactions t
			JOIN accounts a ON a.id = t.account_id AND a.workspace_id = t.workspace_id
			LEFT JOIN contacts c ON c.id = t.contact_id AND c.workspace_id = t.workspace_id
			WHERE t.workspace_id = ?
			  AND t.status = 'pending'
			  AND t.type = ?
	`
	args := []interface{}{workspaceID, itemType}
	if mes > 0 && ano > 0 {
		sqlQuery += `
			  AND CAST(strftime('%m', COALESCE(t.due_date, t.date), 'unixepoch') AS INTEGER) = ?
			  AND CAST(strftime('%Y', COALESCE(t.due_date, t.date), 'unixepoch') AS INTEGER) = ?
		`
		args = append(args, mes, ano)
	}
	if search != "" {
		like := "%" + search + "%"
		sqlQuery += `
			  AND (
				  UNACCENT(COALESCE(t.description, '')) LIKE UNACCENT(?)
				  OR UNACCENT(COALESCE(c.name, '')) LIKE UNACCENT(?)
				  OR UNACCENT(COALESCE(a.name, '')) LIKE UNACCENT(?)
			  )
		`
		args = append(args, like, like, like)
	}
	if onlyOverdue {
		sqlQuery += ` AND t.due_date IS NOT NULL AND t.due_date < ? AND t.scheduled_payment_at IS NULL`
		args = append(args, businessDayStartUnix(time.Now()))
	}

	if itemType == models.TransactionTypeExpense {
		sqlQuery += `
			UNION ALL
			SELECT
				id, description, amount, due_ref, account_name, contact_name,
				scheduled_payment_at, is_invoice, account_id, account_type, provider_slug, account_color, has_recurring_rule, is_protected
			FROM (
				SELECT
					i.id AS id,
					'Fatura ' || a.name || ' - ' || i.reference AS description,
					` + invoicePendingSubquery + ` AS amount,
					i.due_date AS due_ref,
					a.name AS account_name,
					'' AS contact_name,
					NULL AS scheduled_payment_at,
					1 AS is_invoice,
					a.id AS account_id,
					a.type AS account_type,
					COALESCE(a.provider_slug, '') AS provider_slug,
					COALESCE(NULLIF(a.color, ''), '') AS account_color,
					0 AS has_recurring_rule,
					1 AS is_protected
				FROM invoices i
				JOIN accounts a ON a.id = i.account_id
				WHERE a.workspace_id = ?
				  AND a.type = ?
				  AND i.status IN (?, ?)
		`
		args = append(args, workspaceID, models.AccountTypeCreditCard, models.InvoiceStatusOpen, models.InvoiceStatusClosed)
		if mes > 0 && ano > 0 {
			sqlQuery += `
			  AND CAST(strftime('%m', i.due_date, 'unixepoch') AS INTEGER) = ?
			  AND CAST(strftime('%Y', i.due_date, 'unixepoch') AS INTEGER) = ?
			`
			args = append(args, mes, ano)
		}
		if search != "" {
			like := "%" + search + "%"
			sqlQuery += `
			  AND (
				  UNACCENT('Fatura ' || a.name || ' - ' || i.reference) LIKE UNACCENT(?)
				  OR UNACCENT(a.name) LIKE UNACCENT(?)
			  )
			`
			args = append(args, like, like)
		}
		if onlyOverdue {
			sqlQuery += ` AND i.due_date IS NOT NULL AND i.due_date < ?`
			args = append(args, businessDayStartUnix(time.Now()))
		}
		sqlQuery += `
			) invoice_current
			WHERE amount > 0
		`
	}

	sqlQuery += `
		) ORDER BY due_ref ASC, id ASC`
	rows, err := db.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	loc := appTimeLocation()
	nowTZ := time.Now().In(loc)
	today := time.Date(nowTZ.Year(), nowTZ.Month(), nowTZ.Day(), 0, 0, 0, 0, time.UTC)
	var out []PendingItemRow
	for rows.Next() {
		var row PendingItemRow
		var isInvoice int
		var scheduledPaymentAt sql.NullInt64
		var accountType string
		var hasRecurringRule, isProtected int
		if err := rows.Scan(&row.ID, &row.Description, &row.Amount, &row.DueDateUnix, &row.AccountName, &row.ContactName, &scheduledPaymentAt, &isInvoice, &row.PaymentAccountID, &accountType, &row.AccountProviderSlug, &row.AccountColor, &hasRecurringRule, &isProtected); err != nil {
			return nil, err
		}
		row.AccountType = accountType
		row.IsProtected = isProtected == 1
		row.IsInvoice = isInvoice == 1
		row.ProviderMark = accountProviderMark(row.AccountProviderSlug, row.AccountName)
		row.ProviderLogoPath = accountProviderLogoPathForAccount(row.AccountProviderSlug, row.AccountName)
		row.PaymentAccountChangeAllowed = !row.IsInvoice && paymentAccountChangeAllowed(itemType, accountType, row.PaymentAccountID, sql.NullString{}, sql.NullString{}, hasRecurringRule == 1)
		row.AmountMoney = MoneyMinor(row.Amount)
		row.DueDate = formatDateLabelFromUnix(row.DueDateUnix)
		due := time.Unix(row.DueDateUnix, 0).UTC()
		dueDay := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
		row.IsScheduled = scheduledPaymentAt.Valid
		if scheduledPaymentAt.Valid {
			row.ScheduledPaymentAtDisplay = formatAppDateLabelFromUnix(scheduledPaymentAt.Int64)
		}
		row.IsOverdue = !row.IsScheduled && dueDay.Before(today)
		visual := transactionVisualStatus(itemType, models.PaymentStatusPending, row.DueDateUnix, nil)
		if row.IsScheduled {
			scheduled := scheduledPaymentAt.Int64
			visual = transactionVisualStatus(itemType, models.PaymentStatusPending, row.DueDateUnix, &scheduled)
		}
		if row.IsInvoice {
			visual = TransactionVisualStatus{Icon: "credit-card", Tone: "warning", Title: "Fatura pendente"}
		}
		row.StatusIcon = visual.Icon
		row.StatusTone = visual.Tone
		row.StatusTitle = visual.Title
		out = append(out, row)
	}
	return out, rows.Err()
}

func queryPendingTransfersFiltered(db *sql.DB, workspaceID string, mes, ano int, search string) ([]PendingItemRow, error) {
	sqlQuery := `
		SELECT
			t.id,
			COALESCE(t.description, ''),
			t.amount,
			COALESCE(t.due_date, t.date),
			COALESCE(NULLIF(a.name, ''), 'Conta de origem'),
			COALESCE(NULLIF(a.provider_slug, ''), 'custom'),
			COALESCE(NULLIF(a.color, ''), ''),
			COALESCE(NULLIF(da.name, ''), ''),
			COALESCE(NULLIF(da.provider_slug, ''), 'custom'),
			COALESCE(NULLIF(da.color, ''), ''),
			CASE WHEN t.recurring_rule_id IS NOT NULL THEN 1 ELSE 0 END,
			t.installment_number,
			t.total_installments
		FROM financial_transactions t
		JOIN accounts a ON a.id = t.account_id AND a.workspace_id = t.workspace_id
		LEFT JOIN accounts da ON da.id = t.destination_account_id AND da.workspace_id = t.workspace_id
		WHERE t.workspace_id = ?
		  AND t.type = 'TRANSFER'
		  AND t.status = 'pending'
	`
	args := []interface{}{workspaceID}
	if mes > 0 && ano > 0 {
		monthStart := time.Date(ano, time.Month(mes), 1, 0, 0, 0, 0, time.UTC)
		nextMonth := monthStart.AddDate(0, 1, 0)
		sqlQuery += ` AND COALESCE(t.due_date, t.date) >= ? AND COALESCE(t.due_date, t.date) < ?`
		args = append(args, monthStart.Unix(), nextMonth.Unix())
	}
	if search != "" {
		like := "%" + search + "%"
		sqlQuery += `
		  AND (
			  UNACCENT(COALESCE(t.description, '')) LIKE UNACCENT(?)
			  OR UNACCENT(COALESCE(a.name, '')) LIKE UNACCENT(?)
			  OR UNACCENT(COALESCE(da.name, '')) LIKE UNACCENT(?)
		  )
		`
		args = append(args, like, like, like)
	}
	sqlQuery += ` ORDER BY COALESCE(t.due_date, t.date) ASC, t.created_at ASC, t.id ASC`

	rows, err := db.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	loc := appTimeLocation()
	nowTZ := time.Now().In(loc)
	today := time.Date(nowTZ.Year(), nowTZ.Month(), nowTZ.Day(), 0, 0, 0, 0, time.UTC)
	var out []PendingItemRow
	for rows.Next() {
		var row PendingItemRow
		var displayDateUnix int64
		var destinationName, destinationProviderSlug, destinationColor string
		var isRecurring int
		if err := rows.Scan(
			&row.ID,
			&row.Description,
			&row.Amount,
			&displayDateUnix,
			&row.AccountName,
			&row.AccountProviderSlug,
			&row.AccountColor,
			&destinationName,
			&destinationProviderSlug,
			&destinationColor,
			&isRecurring,
			&row.InstallmentNumber,
			&row.TotalInstallments,
		); err != nil {
			return nil, err
		}
		row.IsTransfer = true
		row.AmountMoney = MoneyMinor(row.Amount)
		row.DateLabel = formatDateLabelFromUnix(displayDateUnix)
		row.ProviderMark = accountProviderMark(row.AccountProviderSlug, row.AccountName)
		row.ProviderLogoPath = accountProviderLogoPathForAccount(row.AccountProviderSlug, row.AccountName)
		row.DestinationAccountName = destinationName
		row.DestinationAccountColor = destinationColor
		if destinationName != "" {
			row.DestinationProviderMark = accountProviderMark(destinationProviderSlug, destinationName)
			row.DestinationProviderLogoPath = accountProviderLogoPathForAccount(destinationProviderSlug, destinationName)
		}
		row.IsRecurring = isRecurring == 1
		row.HasInstallmentInfo = row.TotalInstallments > 1
		date := time.Unix(displayDateUnix, 0).UTC()
		dateDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		row.IsOverdue = dateDay.Before(today)
		visual := transactionVisualStatus(models.TransactionTypeTransfer, models.PaymentStatusPending, displayDateUnix, nil)
		row.StatusIcon = visual.Icon
		row.StatusTone = visual.Tone
		row.StatusTitle = visual.Title
		out = append(out, row)
	}
	return out, rows.Err()
}

func sumPendingAmount(items []PendingItemRow) int64 {
	var total int64
	for _, item := range items {
		total += item.Amount
	}
	return total
}

func formatDateLabelFromUnix(unix int64) string {
	if unix <= 0 {
		return "-"
	}
	t := time.Unix(unix, 0).UTC()
	return fmt.Sprintf("%02d/%02d/%04d", t.Day(), t.Month(), t.Year())
}

func buildContasMonthOptions(selectedMonth time.Time, search string, abas ...string) []MonthOption {
	return buildContasMonthOptionsAt(selectedMonth, search, time.Now(), abas...)
}

func buildContasMonthOptionsAt(selectedMonth time.Time, search string, now time.Time, abas ...string) []MonthOption {
	aba := ""
	if len(abas) > 0 {
		aba = abas[0]
	}
	shortMonths := []string{"Jan", "Fev", "Mar", "Abr", "Mai", "Jun", "Jul", "Ago", "Set", "Out", "Nov", "Dez"}
	currentMonth := appMonthStartUTC(now)
	firstMonth := selectedMonth.AddDate(0, -5, 0)
	options := make([]MonthOption, 0, 12)
	for offset := 0; offset < 12; offset++ {
		m := firstMonth.AddDate(0, offset, 0)
		query := contasMonthQuery(int(m.Month()), m.Year(), search, aba)
		options = append(options, MonthOption{
			Label:     shortMonths[int(m.Month())-1],
			Year:      fmt.Sprintf("%d", m.Year()),
			URL:       "/contas?" + query,
			Query:     query,
			IsActive:  m.Equal(selectedMonth),
			IsCurrent: m.Equal(currentMonth),
		})
	}
	return options
}

func contasURL(mes, ano int, search string) string {
	return "/contas?" + contasMonthQuery(mes, ano, search)
}

func contasMonthQuery(mes, ano int, search string, abas ...string) string {
	values := url.Values{}
	values.Set("periodo", fmt.Sprintf("%04d-%02d", ano, mes))
	if strings.TrimSpace(search) != "" {
		values.Set("q", strings.TrimSpace(search))
	}
	if len(abas) > 0 {
		switch aba := strings.ToLower(strings.TrimSpace(abas[0])); aba {
		case "receber", "transferir":
			values.Set("aba", aba)
		}
	}
	return values.Encode()
}

func normalizeContasAba(raw string) string {
	aba := strings.ToLower(strings.TrimSpace(raw))
	switch aba {
	case "receber", "transferir":
		return aba
	default:
		return "pagar"
	}
}
