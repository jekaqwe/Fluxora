package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type analyticsCategory struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
	Count  int64  `json:"count"`
}

type analyticsPoint struct {
	Date    string `json:"date"`
	Income  string `json:"income"`
	Expense string `json:"expense"`
}

type analyticsBalancePoint struct {
	Date    string `json:"date"`
	Balance string `json:"balance"`
}

type analyticsTransaction struct {
	Title  string `json:"title"`
	Amount string `json:"amount"`
	Date   string `json:"date"`
}

type analyticsResponse struct {
	Period          string                  `json:"period"`
	Currency        string                  `json:"currency"`
	From            string                  `json:"from"`
	To              string                  `json:"to"`
	Income          string                  `json:"income"`
	Expense         string                  `json:"expense"`
	Net             string                  `json:"net"`
	PreviousIncome  string                  `json:"previousIncome"`
	PreviousExpense string                  `json:"previousExpense"`
	PreviousNet     string                  `json:"previousNet"`
	BalanceTrend    []analyticsBalancePoint `json:"balanceTrend"`
	Insights        []string                `json:"insights"`
	AverageExpense  string                  `json:"averageExpense"`
	Categories      []analyticsCategory     `json:"categories"`
	Trend           []analyticsPoint        `json:"trend"`
	Largest         []analyticsTransaction  `json:"largest"`
}

func supportedAnalyticsCurrency(currency string) bool {
	switch currency {
	case "RUB", "USD", "EUR", "CNY":
		return true
	default:
		return false
	}
}

func analyticsRange(r *http.Request) (time.Time, time.Time, string, bool) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	period := r.URL.Query().Get("period")
	switch period {
	case "", "month":
		start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(0, 1, 0), "month", true
	case "week":
		offset := (int(today.Weekday()) + 6) % 7
		start := today.AddDate(0, 0, -offset)
		return start, start.AddDate(0, 0, 7), "week", true
	case "year":
		start := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(1, 0, 0), "year", true
	case "custom":
		from, err1 := time.Parse("2006-01-02", r.URL.Query().Get("from"))
		to, err2 := time.Parse("2006-01-02", r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > 366*24*time.Hour {
			return time.Time{}, time.Time{}, period, false
		}
		return from, to.AddDate(0, 0, 1), period, true
	default:
		return time.Time{}, time.Time{}, period, false
	}
}

func analyticsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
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
	currency := r.URL.Query().Get("currency")
	if currency == "" { currency = "RUB" }
	if !supportedAnalyticsCurrency(currency) {
		http.Error(w, `{"error":"Неподдерживаемая валюта аналитики"}`, http.StatusBadRequest)
		return
	}
	from, to, period, ok := analyticsRange(r)
	if !ok {
		http.Error(w, `{"error":"Укажите корректный период аналитики"}`, http.StatusBadRequest)
		return
	}

	result := analyticsResponse{Period: period, Currency: currency, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02"),
		Categories: make([]analyticsCategory, 0), Trend: make([]analyticsPoint, 0), Largest: make([]analyticsTransaction, 0), BalanceTrend: make([]analyticsBalancePoint, 0), Insights: make([]string, 0)}
	err = database.QueryRow(r.Context(), `
		WITH income_rows AS (
			SELECT t.amount
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='income' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
		), expense_rows AS (
			SELECT t.amount
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='expense' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
			UNION ALL
			SELECT t.bank_fee
			FROM transactions t
			WHERE t.user_id=$1 AND $4='RUB' AND t.operation_type IN ('transfer','exchange')
			  AND t.bank_fee>0 AND t.operation_date >= $2::date AND t.operation_date < $3::date
		)
		SELECT
			COALESCE((SELECT SUM(amount) FROM income_rows),0)::text,
			COALESCE((SELECT SUM(amount) FROM expense_rows),0)::text,
			(COALESCE((SELECT SUM(amount) FROM income_rows),0)-COALESCE((SELECT SUM(amount) FROM expense_rows),0))::text,
			COALESCE((SELECT AVG(amount) FROM expense_rows),0)::numeric(20,2)::text
	`, userID, from, to, currency).Scan(&result.Income, &result.Expense, &result.Net, &result.AverageExpense)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать аналитику"}`, http.StatusInternalServerError)
		return
	}

	periodDuration := to.Sub(from)
	previousFrom := from.Add(-periodDuration)
	err = database.QueryRow(r.Context(), `
		WITH income_rows AS (
			SELECT t.amount
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='income' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
		), expense_rows AS (
			SELECT t.amount
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='expense' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
			UNION ALL
			SELECT t.bank_fee
			FROM transactions t
			WHERE t.user_id=$1 AND $4='RUB' AND t.operation_type IN ('transfer','exchange')
			  AND t.bank_fee>0 AND t.operation_date >= $2::date AND t.operation_date < $3::date
		)
		SELECT
			COALESCE((SELECT SUM(amount) FROM income_rows),0)::text,
			COALESCE((SELECT SUM(amount) FROM expense_rows),0)::text,
			(COALESCE((SELECT SUM(amount) FROM income_rows),0)-COALESCE((SELECT SUM(amount) FROM expense_rows),0))::text
	`, userID, previousFrom, from, currency).Scan(&result.PreviousIncome, &result.PreviousExpense, &result.PreviousNet)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать предыдущий период"}`, http.StatusInternalServerError)
		return
	}

	categoryRows, err := database.Query(r.Context(), `
		WITH expense_rows AS (
			SELECT t.category, t.amount
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='expense' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
			UNION ALL
			SELECT 'Банковская комиссия', t.bank_fee
			FROM transactions t
			WHERE t.user_id=$1 AND $4='RUB' AND t.operation_type IN ('transfer','exchange')
			  AND t.bank_fee>0 AND t.operation_date >= $2::date AND t.operation_date < $3::date
		)
		SELECT category, SUM(amount)::text, COUNT(*)
		FROM expense_rows
		GROUP BY category ORDER BY SUM(amount) DESC
	`, userID, from, to, currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать категории"}`, http.StatusInternalServerError)
		return
	}
	for categoryRows.Next() {
		var item analyticsCategory
		if err := categoryRows.Scan(&item.Name, &item.Amount, &item.Count); err != nil {
			categoryRows.Close()
			http.Error(w, `{"error":"Ошибка чтения категорий"}`, http.StatusInternalServerError)
			return
		}
		result.Categories = append(result.Categories, item)
	}
	categoryRows.Close()

	bucket := "day"
	if period == "month" || period == "custom" {
		bucket = "day"
	} else if period == "year" {
		bucket = "month"
	}
	trendRows, err := database.Query(r.Context(), `
		WITH calendar AS (
			SELECT generate_series(
				date_trunc($4, $2::timestamp),
				date_trunc($4, ($3::date - 1)::timestamp),
				CASE WHEN $4='month' THEN interval '1 month' ELSE interval '1 day' END
			)::date AS bucket
		), activity AS (
			SELECT date_trunc($4, t.operation_date::timestamp)::date AS bucket,
			       COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='income'),0) AS income,
			       COALESCE(SUM(t.amount) FILTER (WHERE t.operation_type='expense'),0) AS expense
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_date >= $2::date AND t.operation_date < $3::date AND a.currency=$5
			GROUP BY date_trunc($4, t.operation_date::timestamp)::date
			UNION ALL
			SELECT date_trunc($4, t.operation_date::timestamp)::date AS bucket, 0::numeric AS income, SUM(t.bank_fee) AS expense
			FROM transactions t
			WHERE t.user_id=$1 AND $5='RUB' AND t.operation_type IN ('transfer','exchange')
			  AND t.bank_fee>0 AND t.operation_date >= $2::date AND t.operation_date < $3::date
			GROUP BY date_trunc($4, t.operation_date::timestamp)::date
		), totals AS (
			SELECT bucket, SUM(income) AS income, SUM(expense) AS expense
			FROM activity GROUP BY bucket
		)
		SELECT TO_CHAR(c.bucket, 'YYYY-MM-DD'),
		       COALESCE(t.income,0)::text, COALESCE(t.expense,0)::text
		FROM calendar c LEFT JOIN totals t ON t.bucket=c.bucket
		ORDER BY c.bucket
	`, userID, from, to, bucket, currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать динамику"}`, http.StatusInternalServerError)
		return
	}
	for trendRows.Next() {
		var item analyticsPoint
		if err := trendRows.Scan(&item.Date, &item.Income, &item.Expense); err != nil {
			trendRows.Close()
			http.Error(w, `{"error":"Ошибка чтения динамики"}`, http.StatusInternalServerError)
			return
		}
		result.Trend = append(result.Trend, item)
	}
	trendRows.Close()

	balanceRows, err := database.Query(r.Context(), `
  WITH calendar AS (
   SELECT generate_series($2::date, $3::date - 1, interval '1 day')::date AS day
  ), opening AS (
   SELECT
    COALESCE((SELECT SUM(initial_balance) FROM accounts WHERE user_id=$1 AND currency=$5 AND status='active' AND structure_type<>'ordinary'),0) +
    COALESCE((SELECT SUM(p.initial_balance) FROM account_products p JOIN accounts a ON a.id=p.account_id
      WHERE p.user_id=$1 AND a.currency=$5 AND a.status='active' AND a.structure_type='ordinary' AND p.product_type='debit_card'),0) +
    COALESCE((SELECT SUM(net) FROM (
      SELECT CASE
       WHEN t.operation_type='income' AND (a.structure_type<>'ordinary' OR EXISTS (SELECT 1 FROM account_products p WHERE p.id=t.product_id AND p.product_type='debit_card')) THEN t.amount
       WHEN t.operation_type='expense' AND (a.structure_type<>'ordinary' OR EXISTS (SELECT 1 FROM account_products p WHERE p.id=t.product_id AND p.product_type='debit_card')) THEN -t.amount
       WHEN t.operation_type='debt_payment' THEN -t.amount
       WHEN t.operation_type='transfer' THEN -t.amount-t.bank_fee
       WHEN t.operation_type='exchange' THEN -t.source_amount
       ELSE 0 END AS net
      FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id AND a.status='active'
      WHERE t.user_id=$1 AND a.currency=$5 AND t.operation_date<$2
      UNION ALL
      SELECT CASE WHEN t.operation_type='transfer' THEN t.amount WHEN t.operation_type='exchange' THEN t.destination_amount ELSE 0 END AS net
      FROM transactions t JOIN accounts a ON a.id=t.transfer_account_id AND a.user_id=t.user_id AND a.status='active'
      WHERE t.user_id=$1 AND a.currency=$5 AND t.operation_type IN ('transfer','exchange') AND t.operation_date<$2
    ) historical_transactions),0) +
    COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END)
      FROM cash_wallet_movements m JOIN accounts a ON a.id=COALESCE(m.account_id,(SELECT p.account_id FROM account_products p WHERE p.id=m.product_id)) AND a.status='active'
      WHERE m.user_id=$1 AND a.currency=$5 AND m.operation_date<$2),0) AS amount
  ), daily AS (
   SELECT operation_date, SUM(net) AS net FROM (
    SELECT t.operation_date,
      CASE
       WHEN t.operation_type='income' AND (a.structure_type<>'ordinary' OR EXISTS (SELECT 1 FROM account_products p WHERE p.id=t.product_id AND p.product_type='debit_card')) THEN t.amount
       WHEN t.operation_type='expense' AND (a.structure_type<>'ordinary' OR EXISTS (SELECT 1 FROM account_products p WHERE p.id=t.product_id AND p.product_type='debit_card')) THEN -t.amount
       WHEN t.operation_type='debt_payment' THEN -t.amount
       WHEN t.operation_type='transfer' THEN -t.amount-t.bank_fee
       WHEN t.operation_type='exchange' THEN -t.source_amount
       ELSE 0 END AS net
    FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id AND a.status='active'
    WHERE t.user_id=$1 AND a.currency=$5 AND t.operation_date >= $2::date AND t.operation_date < $3::date
    UNION ALL
    SELECT t.operation_date,
      CASE WHEN t.operation_type='transfer' THEN t.amount WHEN t.operation_type='exchange' THEN t.destination_amount ELSE 0 END AS net
    FROM transactions t JOIN accounts a ON a.id=t.transfer_account_id AND a.user_id=t.user_id AND a.status='active'
    WHERE t.user_id=$1 AND a.currency=$5 AND t.operation_type IN ('transfer','exchange')
      AND t.operation_date >= $2::date AND t.operation_date < $3::date
    UNION ALL
    SELECT m.operation_date,
      CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END AS net
    FROM cash_wallet_movements m
    JOIN accounts a ON a.id=COALESCE(m.account_id,(SELECT p.account_id FROM account_products p WHERE p.id=m.product_id)) AND a.status='active'
    WHERE m.user_id=$1 AND a.currency=$5 AND m.operation_date >= $2::date AND m.operation_date < $3::date
   ) movements GROUP BY operation_date
  ), running AS (
   SELECT c.day, o.amount + SUM(COALESCE(d.net,0)) OVER (ORDER BY c.day) AS balance
   FROM calendar c CROSS JOIN opening o LEFT JOIN daily d ON d.operation_date=c.day
  )
  SELECT TO_CHAR(date_trunc($4,day::timestamp),'YYYY-MM-DD'), (ARRAY_AGG(balance ORDER BY day DESC))[1]::text
  FROM running GROUP BY date_trunc($4,day::timestamp) ORDER BY date_trunc($4,day::timestamp)
 `, userID, from, to, bucket, currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать динамику баланса"}`, http.StatusInternalServerError)
		return
	}
	for balanceRows.Next() {
		var item analyticsBalancePoint
		if err := balanceRows.Scan(&item.Date, &item.Balance); err != nil {
			balanceRows.Close()
			http.Error(w, `{"error":"Ошибка чтения динамики баланса"}`, http.StatusInternalServerError)
			return
		}
		result.BalanceTrend = append(result.BalanceTrend, item)
	}
	if err := balanceRows.Err(); err != nil {
		balanceRows.Close()
		http.Error(w, `{"error":"Ошибка чтения динамики баланса"}`, http.StatusInternalServerError)
		return
	}
	balanceRows.Close()

	largestRows, err := database.Query(r.Context(), `
		WITH expense_rows AS (
			SELECT t.title, t.amount, t.operation_date
			FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id
			WHERE t.user_id=$1 AND t.operation_type='expense' AND a.currency=$4
			  AND t.operation_date >= $2::date AND t.operation_date < $3::date
			UNION ALL
			SELECT t.title || ' · комиссия банка', t.bank_fee, t.operation_date
			FROM transactions t
			WHERE t.user_id=$1 AND $4='RUB' AND t.operation_type IN ('transfer','exchange')
			  AND t.bank_fee>0 AND t.operation_date >= $2::date AND t.operation_date < $3::date
		)
		SELECT title, amount::text, operation_date::text
		FROM expense_rows ORDER BY amount DESC, operation_date DESC LIMIT 5
	`, userID, from, to, currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось получить крупнейшие расходы"}`, http.StatusInternalServerError)
		return
	}
	for largestRows.Next() {
		var item analyticsTransaction
		if err := largestRows.Scan(&item.Title, &item.Amount, &item.Date); err != nil {
			largestRows.Close()
			http.Error(w, `{"error":"Ошибка чтения крупнейших расходов"}`, http.StatusInternalServerError)
			return
		}
		result.Largest = append(result.Largest, item)
	}
	largestRows.Close()
	if result.Net != "0" && result.Net != "0.00" {
		if len(result.Net) > 0 && result.Net[0] == '-' {
			result.Insights = append(result.Insights, "За выбранный период расходы превысили доходы.")
		} else {
			result.Insights = append(result.Insights, "За выбранный период доходы превышают расходы.")
		}
	}
	if len(result.Categories) > 0 {
		result.Insights = append(result.Insights, "Самая затратная категория: "+result.Categories[0].Name+".")
	}
	if result.AverageExpense != "0" && result.AverageExpense != "0.00" {
		result.Insights = append(result.Insights, "Средний расход на одну операцию: "+result.AverageExpense+" "+currency+".")
	}
	_ = json.NewEncoder(w).Encode(result)
}
