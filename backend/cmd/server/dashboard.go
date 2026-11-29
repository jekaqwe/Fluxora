package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type dashboardResponse struct {
	TotalBalance string                `json:"totalBalance"`
	CurrencyBalances map[string]string `json:"currencyBalances"`
	MonthIncome  string                `json:"monthIncome"`
	MonthExpense string                `json:"monthExpense"`
	MonthNet     string                `json:"monthNet"`
	MonthIncomeByCurrency map[string]string `json:"monthIncomeByCurrency"`
	MonthExpenseByCurrency map[string]string `json:"monthExpenseByCurrency"`
	MonthNetByCurrency map[string]string `json:"monthNetByCurrency"`
	Recent       []transactionResponse `json:"recent"`
}

func dashboardHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
		return
	}
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}

	result := dashboardResponse{
		CurrencyBalances: make(map[string]string),
		MonthIncomeByCurrency: make(map[string]string),
		MonthExpenseByCurrency: make(map[string]string),
		MonthNetByCurrency: make(map[string]string),
	}
	balanceRows, err := database.Query(r.Context(), `
		WITH account_level AS (
			SELECT a.currency,
				a.initial_balance
				+ COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
					WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
					WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
					WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
					WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
					ELSE 0 END) FROM transactions t
					WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)
				+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END)
					FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0) AS balance
			FROM accounts a
			WHERE a.user_id=$1 AND a.status='active' AND a.structure_type<>'ordinary'
		),
		product_level AS (
			SELECT a.currency,
				p.initial_balance
				+ COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
					WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
					WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
					WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
					WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
					ELSE 0 END) FROM transactions t
					WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
				+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END)
					FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0) AS balance
			FROM account_products p
			JOIN accounts a ON a.id=p.account_id AND a.user_id=p.user_id
			WHERE p.user_id=$1 AND a.status='active' AND a.structure_type='ordinary' AND p.product_type='debit_card'
		),
		all_balances AS (
			SELECT currency, balance FROM account_level
			UNION ALL
			SELECT currency, balance FROM product_level
		)
		SELECT currency, COALESCE(SUM(balance),0)::text
		FROM all_balances
		GROUP BY currency
		ORDER BY currency
	`, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать общий баланс"}`, http.StatusInternalServerError)
		return
	}
	for balanceRows.Next() {
		var currency, balance string
		if err := balanceRows.Scan(&currency, &balance); err != nil {
			balanceRows.Close()
			http.Error(w, `{"error":"Не удалось прочитать общий баланс"}`, http.StatusInternalServerError)
			return
		}
		result.CurrencyBalances[currency] = balance
	}
	if err := balanceRows.Err(); err != nil {
		balanceRows.Close()
		http.Error(w, `{"error":"Ошибка чтения общего баланса"}`, http.StatusInternalServerError)
		return
	}
	balanceRows.Close()
	result.TotalBalance = result.CurrencyBalances["RUB"]
	if result.TotalBalance == "" {
		result.TotalBalance = "0"
	}

	now := time.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	monthRows, err := database.Query(r.Context(), `
		SELECT a.currency,
		       COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='income'),0)::text,
		       COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='expense'),0)::text,
		       (COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='income'),0) -
		        COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='expense'),0))::text
		FROM transactions t
		JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
		WHERE t.user_id=$1 AND t.operation_date >= $2::date AND t.operation_date < $3::date
		GROUP BY a.currency
		ORDER BY a.currency
	`, userID, start, end)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать показатели месяца"}`, http.StatusInternalServerError)
		return
	}
	for monthRows.Next() {
		var currency, income, expense, net string
		if err := monthRows.Scan(&currency, &income, &expense, &net); err != nil {
			monthRows.Close()
			http.Error(w, `{"error":"Не удалось прочитать показатели месяца"}`, http.StatusInternalServerError)
			return
		}
		result.MonthIncomeByCurrency[currency] = income
		result.MonthExpenseByCurrency[currency] = expense
		result.MonthNetByCurrency[currency] = net
	}
	if err := monthRows.Err(); err != nil {
		monthRows.Close()
		http.Error(w, `{"error":"Ошибка чтения показателей месяца"}`, http.StatusInternalServerError)
		return
	}
	monthRows.Close()
	result.MonthIncome = result.MonthIncomeByCurrency["RUB"]
	result.MonthExpense = result.MonthExpenseByCurrency["RUB"]
	result.MonthNet = result.MonthNetByCurrency["RUB"]
	if result.MonthIncome == "" { result.MonthIncome = "0" }
	if result.MonthExpense == "" { result.MonthExpense = "0" }
	if result.MonthNet == "" { result.MonthNet = "0" }

	rows, err := database.Query(r.Context(), `
		SELECT id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
		       account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at,
		       COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''),
		       COALESCE(exchange_rate::text,''), COALESCE(source_currency,''),
		       COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
		FROM transactions WHERE user_id=$1
		ORDER BY operation_date DESC, id DESC LIMIT 5
	`, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось загрузить последние операции"}`, http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	result.Recent = make([]transactionResponse, 0)
	for rows.Next() {
		item, err := scanTransaction(rows)
		if err != nil {
			http.Error(w, `{"error":"Ошибка чтения последних операций"}`, http.StatusInternalServerError)
			return
		}
		result.Recent = append(result.Recent, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, `{"error":"Ошибка чтения последних операций"}`, http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}
