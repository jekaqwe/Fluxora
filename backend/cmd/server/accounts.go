package main

import (
	"encoding/json"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var accountAmountPattern = regexp.MustCompile(`^-?(?:0|[1-9][0-9]{0,17})(?:\.[0-9]{1,2})?$`)

type accountLimits struct {
	Total    int
	Ordinary int
	Savings  int
	Foreign  int
}

func accountLimitsForTier(tier string) accountLimits {
	if tier == "premium" {
		return accountLimits{Total: 7, Ordinary: 2, Savings: 1, Foreign: 4}
	}
	return accountLimits{Total: 5, Ordinary: 2, Savings: 1, Foreign: 2}
}


type accountPayload struct {
	Name           string `json:"name"`
	BankName       string `json:"bankName"`
	Type           string `json:"type"`
	InitialBalance string `json:"initialBalance"`
	StructureType string `json:"structureType"`
	Currency string `json:"currency"`
	Icon string `json:"icon"`
	Color string `json:"color"`
}

type accountResponse struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	BankName       string    `json:"bankName,omitempty"`
	Type           string    `json:"type"`
	InitialBalance string    `json:"initialBalance"`
	CurrentBalance string    `json:"currentBalance"`
	Currency       string    `json:"currency"`
	StructureType  string    `json:"structureType"`
	Icon           string    `json:"icon"`
	Color          string    `json:"color"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
}

func accountBalanceNonNegative(initialBalance, ledgerDelta string) bool {
	initial, ok := new(big.Rat).SetString(initialBalance)
	if !ok { return false }
	delta, ok := new(big.Rat).SetString(ledgerDelta)
	if !ok { return false }
	initial.Add(initial, delta)
	return initial.Sign() >= 0
}

func accountsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.URL.Path != "/api/accounts" {
		accountItemHandler(w, r, database)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}

	switch r.Method {
	case http.MethodGet:
		rows, err := database.Query(r.Context(), `
			SELECT a.id, a.name, COALESCE(a.bank_name,''), a.account_type, a.initial_balance::text,
			       CASE WHEN a.structure_type='ordinary' THEN COALESCE((
			           SELECT SUM(p.initial_balance + COALESCE((SELECT SUM(CASE
			               WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
			               WHEN t.operation_type='expense' AND t.product_id=p.id THEN -t.amount
			               WHEN t.operation_type='debt_payment' AND t.product_id=p.id THEN -t.amount
			               WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
			               WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount - t.bank_fee
			               WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
			               WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
			               ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
			               + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0))
			           FROM account_products p WHERE p.account_id=a.id AND p.user_id=a.user_id AND p.product_type='debit_card'),0)
			       ELSE (a.initial_balance + COALESCE((SELECT SUM(CASE
			           WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
			           WHEN t.operation_type='expense' AND t.account_id=a.id THEN -t.amount
			           WHEN t.operation_type='debt_payment' AND t.account_id=a.id THEN -t.amount
			           WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
		           WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount - t.bank_fee
			           WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
		           WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
			           ELSE 0 END) FROM transactions t
			           WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)
			           + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0)) END::text,
			       a.currency, a.structure_type, a.icon, a.color, a.status, a.created_at
			FROM accounts a WHERE a.user_id = $1 ORDER BY a.created_at, a.id
		`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить счета"}`, http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		result := make([]accountResponse, 0)
		for rows.Next() {
			var item accountResponse
			if err := rows.Scan(&item.ID, &item.Name, &item.BankName, &item.Type, &item.InitialBalance, &item.CurrentBalance, &item.Currency, &item.StructureType, &item.Icon, &item.Color, &item.Status, &item.CreatedAt); err != nil {
				http.Error(w, `{"error":"Не удалось прочитать счета"}`, http.StatusInternalServerError)
				return
			}
			result = append(result, item)
		}
		if rows.Err() != nil {
			http.Error(w, `{"error":"Ошибка чтения счетов"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(result)

	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var input accountPayload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest)
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		input.BankName = strings.TrimSpace(input.BankName)
		input.Type = strings.TrimSpace(input.Type)
		input.InitialBalance = strings.TrimSpace(input.InitialBalance)
		if input.Name == "" || len([]rune(input.Name)) > 100 || len([]rune(input.BankName)) > 80 {
			http.Error(w, `{"error":"Название счёта должно содержать от 1 до 100 символов"}`, http.StatusBadRequest)
			return
		}
		switch input.Type {
		case "cash", "bank", "card", "savings", "other":
		default:
			http.Error(w, `{"error":"Неизвестный тип счёта"}`, http.StatusBadRequest)
			return
		}
		if input.StructureType == "" {
			if input.Type == "savings" { input.StructureType = "savings" } else { input.StructureType = "ordinary" }
		}
		if input.Currency == "" { input.Currency = "RUB" }
		if input.Icon == "" { input.Icon = "wallet" }
		if input.Color == "" { input.Color = "#64748b" }
		if input.StructureType != "ordinary" && input.StructureType != "savings" && input.StructureType != "foreign" {
			http.Error(w, `{"error":"Неизвестный тип структуры счёта"}`, http.StatusBadRequest); return
		}
		if input.StructureType == "foreign" {
			switch input.Currency { case "USD", "EUR", "JPY", "CNY": default: http.Error(w, `{"error":"Неподдерживаемая валюта иностранного счёта"}`, http.StatusBadRequest); return }
		} else if input.Currency != "RUB" {
			http.Error(w, `{"error":"Обычные и накопительные счета должны быть в RUB"}`, http.StatusBadRequest); return
		}
		if input.InitialBalance == "" {
			input.InitialBalance = "0"
		}
		if !accountAmountPattern.MatchString(input.InitialBalance) || strings.HasPrefix(input.InitialBalance, "-") {
			http.Error(w, `{"error":"Начальный баланс должен быть неотрицательным числом с точностью до двух знаков после запятой"}`, http.StatusBadRequest)
			return
		}
		if input.Currency == "JPY" && hasNonZeroFraction(input.InitialBalance) {
			http.Error(w, `{"error":"Для счёта в JPY начальный баланс должен быть целым числом"}`, http.StatusBadRequest)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать создание счёта"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())
		var lockedUserID int64
		var subscriptionTier string
		if err := tx.QueryRow(r.Context(), "SELECT id, subscription_tier FROM users WHERE id=$1 FOR UPDATE", userID).Scan(&lockedUserID, &subscriptionTier); err != nil {
			http.Error(w, `{"error":"Пользователь не найден"}`, http.StatusUnauthorized)
			return
		}
		limits := accountLimitsForTier(subscriptionTier)
		var totalCount, ordinaryCount, savingsCount, foreignCount int
		err = tx.QueryRow(r.Context(), "SELECT COUNT(*), COUNT(*) FILTER (WHERE structure_type='ordinary'), COUNT(*) FILTER (WHERE structure_type='savings'), COUNT(*) FILTER (WHERE structure_type='foreign') FROM accounts WHERE user_id=$1 AND status='active'", userID).Scan(&totalCount,&ordinaryCount,&savingsCount,&foreignCount)
		if err != nil { http.Error(w, `{"error":"Не удалось проверить лимиты счетов"}`, http.StatusInternalServerError); return }
		if totalCount >= limits.Total || (input.StructureType == "ordinary" && ordinaryCount >= limits.Ordinary) || (input.StructureType == "savings" && savingsCount >= limits.Savings) || (input.StructureType == "foreign" && foreignCount >= limits.Foreign) {
			http.Error(w, `{"error":"Достигнут лимит счетов этого типа"}`, http.StatusConflict); return
		}
		if input.StructureType == "foreign" {
			var currencyExists bool
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1 AND structure_type='foreign' AND currency=$2 AND status='active')", userID, input.Currency).Scan(&currencyExists); err != nil {
				http.Error(w, `{"error":"Не удалось проверить валюту счёта"}`, http.StatusInternalServerError); return
			}
			if currencyExists {
				http.Error(w, `{"error":"Иностранный счёт в этой валюте уже существует"}`, http.StatusConflict); return
			}
		}
		var item accountResponse
		err = tx.QueryRow(r.Context(), `
			INSERT INTO accounts (user_id, name, account_type, initial_balance, structure_type, currency, icon, color, bank_name)
			VALUES ($1, $2, $3, $4::numeric, $5, $6, $7, $8, NULLIF($9,''))
			RETURNING id, name, COALESCE(bank_name,''), account_type, initial_balance::text,
			(initial_balance + COALESCE((SELECT SUM(CASE
			    WHEN t.operation_type = 'income' AND t.account_id = accounts.id THEN t.amount
			    WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id = accounts.id THEN -t.amount
			    WHEN t.operation_type = 'transfer' AND t.account_id = accounts.id THEN -t.amount - t.bank_fee
			    WHEN t.operation_type = 'transfer' AND t.transfer_account_id = accounts.id THEN t.amount
			    WHEN t.operation_type = 'exchange' AND t.account_id = accounts.id THEN -t.source_amount
			    WHEN t.operation_type = 'exchange' AND t.transfer_account_id = accounts.id THEN t.destination_amount
			    ELSE 0 END) FROM transactions t
			    WHERE t.user_id = accounts.user_id AND (t.account_id = accounts.id OR t.transfer_account_id = accounts.id)), 0)
			 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=accounts.user_id AND m.account_id=accounts.id),0))::text,
			currency, structure_type, icon, color, status, created_at
		`, userID, input.Name, input.Type, input.InitialBalance, input.StructureType, input.Currency, input.Icon, input.Color, input.BankName).Scan(
			&item.ID, &item.Name, &item.BankName, &item.Type, &item.InitialBalance, &item.CurrentBalance, &item.Currency, &item.StructureType, &item.Icon, &item.Color, &item.Status, &item.CreatedAt,
		)
		if err != nil {
			http.Error(w, `{"error":"Не удалось создать счёт"}`, http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось сохранить счёт"}`, http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(item)

	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
	}
}

func accountItemHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/accounts/")
	accountID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || accountID <= 0 || strings.Contains(rawID, "/") {
		http.Error(w, `{"error":"Некорректный идентификатор счёта"}`, http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodPatch:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var input accountPayload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest)
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		input.BankName = strings.TrimSpace(input.BankName)
		input.Type = strings.TrimSpace(input.Type)
		input.InitialBalance = strings.TrimSpace(input.InitialBalance)
		if input.Name == "" || len([]rune(input.Name)) > 100 || len([]rune(input.BankName)) > 80 || !accountAmountPattern.MatchString(input.InitialBalance) {
			http.Error(w, `{"error":"Проверьте название и начальный баланс"}`, http.StatusBadRequest)
			return
		}
		switch input.Type {
		case "cash", "bank", "card", "savings", "other":
		default:
			http.Error(w, `{"error":"Неизвестный тип счёта"}`, http.StatusBadRequest)
			return
		}
		if strings.HasPrefix(input.InitialBalance, "-") {
			http.Error(w, `{"error":"Начальный баланс должен быть неотрицательным"}`, http.StatusBadRequest)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать изменение счёта"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())

		var existingStructure, existingCurrency string
		if err := tx.QueryRow(r.Context(), "SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2 FOR UPDATE", accountID, userID).Scan(&existingStructure, &existingCurrency); err != nil {
			http.Error(w, `{"error":"Счёт не найден"}`, http.StatusNotFound)
			return
		}
		if existingCurrency == "JPY" && hasNonZeroFraction(input.InitialBalance) {
			http.Error(w, `{"error":"Для счёта в JPY начальный баланс должен быть целым числом"}`, http.StatusBadRequest)
			return
		}
		if (input.StructureType != "" && input.StructureType != existingStructure) || (input.Currency != "" && input.Currency != existingCurrency) {
			http.Error(w, `{"error":"Тип структуры и валюта счёта задаются при создании и не могут быть изменены"}`, http.StatusConflict)
			return
		}
		if existingStructure != "ordinary" {
			var ledgerDelta string
			err := tx.QueryRow(r.Context(), `
				SELECT (
					COALESCE((SELECT SUM(CASE
						WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
						WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
						WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
						WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
						WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
						WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
						ELSE 0 END) FROM transactions t
						WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)
					+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END)
						FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0)
				)::text
				FROM accounts a WHERE a.id=$1 AND a.user_id=$2
			`, accountID, userID).Scan(&ledgerDelta)
			if err != nil {
				http.Error(w, `{"error":"Не удалось проверить текущий остаток счёта"}`, http.StatusInternalServerError)
				return
			}
			if !accountBalanceNonNegative(input.InitialBalance, ledgerDelta) {
				http.Error(w, `{"error":"Изменение начального баланса приведёт к отрицательному остатку счёта"}`, http.StatusConflict)
				return
			}
		}

		var item accountResponse
		err = tx.QueryRow(r.Context(), `
			UPDATE accounts SET name = $3, account_type = $4, initial_balance = $5::numeric, structure_type = COALESCE(NULLIF($6,''), structure_type), currency = COALESCE(NULLIF($7,''), currency), bank_name = NULLIF($8,''), updated_at = NOW()
			WHERE id = $1 AND user_id = $2 AND structure_type = $9 AND currency = $10
			RETURNING id, name, COALESCE(bank_name,''), account_type, initial_balance::text,
			(initial_balance + COALESCE((SELECT SUM(CASE
			    WHEN t.operation_type = 'income' AND t.account_id = accounts.id THEN t.amount
			    WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id = accounts.id THEN -t.amount
			    WHEN t.operation_type = 'transfer' AND t.account_id = accounts.id THEN -t.amount - t.bank_fee
			    WHEN t.operation_type = 'transfer' AND t.transfer_account_id = accounts.id THEN t.amount
			    WHEN t.operation_type = 'exchange' AND t.account_id = accounts.id THEN -t.source_amount
			    WHEN t.operation_type = 'exchange' AND t.transfer_account_id = accounts.id THEN t.destination_amount
			    ELSE 0 END) FROM transactions t
			    WHERE t.user_id = accounts.user_id AND (t.account_id = accounts.id OR t.transfer_account_id = accounts.id)), 0)
			 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=accounts.user_id AND m.account_id=accounts.id),0))::text,
			currency, structure_type, icon, color, status, created_at
		`, accountID, userID, input.Name, input.Type, input.InitialBalance, input.StructureType, input.Currency, input.BankName, existingStructure, existingCurrency).Scan(
			&item.ID, &item.Name, &item.BankName, &item.Type, &item.InitialBalance, &item.CurrentBalance, &item.Currency, &item.StructureType, &item.Icon, &item.Color, &item.Status, &item.CreatedAt,
		)
		if err != nil {
			http.Error(w, `{"error":"Счёт не найден или не удалось сохранить изменения"}`, http.StatusNotFound)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось сохранить изменения счёта"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(item)

	case http.MethodDelete:
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать удаление счёта"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())

		// Recurring workers lock the schedule before the account. Keep the
		// same order here to avoid a schedule/account lock cycle.
		recurringRows, err := tx.Query(r.Context(), "SELECT id FROM recurring_operations WHERE account_id=$1 AND user_id=$2 ORDER BY id FOR UPDATE", accountID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось заблокировать регулярные операции счёта"}`, http.StatusInternalServerError)
			return
		}
		for recurringRows.Next() {
			var recurringID int64
			if err := recurringRows.Scan(&recurringID); err != nil {
				recurringRows.Close()
				http.Error(w, `{"error":"Не удалось прочитать регулярные операции счёта"}`, http.StatusInternalServerError)
				return
			}
		}
		recurringRows.Close()
		if err := recurringRows.Err(); err != nil {
			http.Error(w, `{"error":"Не удалось прочитать регулярные операции счёта"}`, http.StatusInternalServerError)
			return
		}

		// Lock the account so a concurrent transaction cannot attach to it
		// between the history check and the delete.
		var lockedAccountID int64
		if err := tx.QueryRow(r.Context(), "SELECT id FROM accounts WHERE id = $1 AND user_id = $2 FOR UPDATE", accountID, userID).Scan(&lockedAccountID); err != nil {
			http.Error(w, `{"error":"Счёт не найден"}`, http.StatusNotFound)
			return
		}

		var hasTransactions bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM transactions WHERE user_id = $1 AND (account_id = $2 OR transfer_account_id = $2)) OR EXISTS (SELECT 1 FROM cash_wallet_movements WHERE user_id = $1 AND account_id = $2)", userID, accountID).Scan(&hasTransactions); err != nil {
			http.Error(w, `{"error":"Не удалось проверить историю операций счёта"}`, http.StatusInternalServerError)
			return
		}
		if hasTransactions {
			http.Error(w, `{"error":"Нельзя удалить счёт, пока с ним связана история операций или движения наличных."}`, http.StatusConflict)
			return
		}
		var hasOpeningBalance bool
		if err := tx.QueryRow(r.Context(), "SELECT initial_balance <> 0 FROM accounts WHERE id=$1 AND user_id=$2", accountID, userID).Scan(&hasOpeningBalance); err != nil {
			http.Error(w, `{"error":"Не удалось проверить начальный баланс счёта"}`, http.StatusInternalServerError)
			return
		}
		if hasOpeningBalance {
			http.Error(w, `{"error":"Нельзя удалить счёт с ненулевым начальным балансом."}`, http.StatusConflict)
			return
		}
		var hasProductBalances bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM account_products WHERE account_id=$1 AND user_id=$2 AND (initial_balance <> 0 OR credit_debt <> 0))", accountID, userID).Scan(&hasProductBalances); err != nil {
			http.Error(w, `{"error":"Не удалось проверить балансы продуктов счёта"}`, http.StatusInternalServerError)
			return
		}
		if hasProductBalances {
			http.Error(w, `{"error":"Нельзя удалить счёт: у одного из продуктов есть начальный баланс или задолженность."}`, http.StatusConflict)
			return
		}
		var hasProductSchedules bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM recurring_operations WHERE user_id=$1 AND account_id=$2 AND product_id IS NOT NULL AND status <> 'deleted')", userID, accountID).Scan(&hasProductSchedules); err != nil {
			http.Error(w, `{"error":"Не удалось проверить регулярные операции продуктов"}`, http.StatusInternalServerError)
			return
		}
		if hasProductSchedules {
			http.Error(w, `{"error":"Сначала удалите регулярные операции, связанные с продуктами этого счёта."}`, http.StatusConflict)
			return
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM account_products WHERE account_id=$1 AND user_id=$2", accountID, userID); err != nil {
			http.Error(w, `{"error":"Не удалось удалить продукты счёта"}`, http.StatusConflict)
			return
		}

		_, err = tx.Exec(r.Context(), "UPDATE recurring_operations SET status = 'paused', account_id = NULL, updated_at = NOW() WHERE account_id = $1 AND user_id = $2 AND status = 'active'", accountID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось приостановить регулярные операции"}`, http.StatusInternalServerError)
			return
		}
		tag, err := tx.Exec(r.Context(), "DELETE FROM accounts WHERE id = $1 AND user_id = $2", accountID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось удалить счёт"}`, http.StatusInternalServerError)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, `{"error":"Счёт не найден"}`, http.StatusNotFound)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить удаление счёта"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
	}
}
