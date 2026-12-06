package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type recurringPayload struct {
	Title     string `json:"title"`
	Type      string `json:"type"`
	Amount    string `json:"amount"`
	Category  string `json:"category"`
	AccountID int64  `json:"accountId"`
	ProductID int64  `json:"productId"`
	Frequency string `json:"frequency"`
	NextDate  string `json:"nextDate"`
	EndDate   string `json:"endDate"`
	Status    string `json:"status"`
}
type recurringResponse struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Type      string  `json:"type"`
	Amount    string  `json:"amount"`
	Category  string  `json:"category"`
	AccountID *int64  `json:"accountId,omitempty"`
	ProductID *int64 `json:"productId,omitempty"`
	Frequency string  `json:"frequency"`
	NextDate  string  `json:"nextDate"`
	EndDate   *string `json:"endDate,omitempty"`
	Status    string  `json:"status"`
}
type recurringOccurrence struct {
	ID          int64  `json:"id"`
	RecurringID int64  `json:"recurringId"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	Amount      string `json:"amount"`
	Category    string `json:"category"`
	AccountID   *int64 `json:"accountId,omitempty"`
	ProductID   *int64 `json:"productId,omitempty"`
	Date        string `json:"date"`
}

func nextRecurringDate(d time.Time, frequency string, anchors ...int) time.Time {
	anchorDay := d.Day()
	anchorMonth := int(d.Month())
	if len(anchors) > 0 && anchors[0] >= 1 && anchors[0] <= 31 {
		anchorDay = anchors[0]
	}
	if len(anchors) > 1 && anchors[1] >= 1 && anchors[1] <= 12 {
		anchorMonth = anchors[1]
	}
	switch frequency {
	case "daily":
		return d.AddDate(0, 0, 1)
	case "weekly":
		return d.AddDate(0, 0, 7)
	case "monthly":
		first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		last := first.AddDate(0, 1, -1).Day()
		day := anchorDay
		if day > last {
			day = last
		}
		return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
	case "yearly":
		first := time.Date(d.Year()+1, time.Month(anchorMonth), 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1).Day()
		day := anchorDay
		if day > last {
			day = last
		}
		return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
	default:
		return d
	}
}
func recurringPayloadDate(v string) (time.Time, error) { return time.Parse("2006-01-02", v) }

func validateRecurringAccount(ctx context.Context, tx pgx.Tx, userID, accountID, productID int64, kind, amount string) (*int64, error) {
	var structure, currency string
	if err := tx.QueryRow(ctx, `SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' FOR UPDATE`, accountID, userID).Scan(&structure, &currency); err != nil {
		return nil, fmt.Errorf("активный счёт не найден")
	}
	if currency != "RUB" {
		return nil, fmt.Errorf("регулярные операции доступны только для рублёвых счетов")
	}
	var selectedProduct *int64
	if structure == "savings" {
		return nil, fmt.Errorf("Накопительный счёт нельзя использовать для регулярных доходов и расходов")
	}
	if structure == "ordinary" {
		if productID <= 0 {
			return nil, fmt.Errorf("выберите дебетовую карту")
		}
		var isDebit bool
		if err := tx.QueryRow(ctx, `SELECT product_type='debit_card' FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 FOR UPDATE`, productID, accountID, userID).Scan(&isDebit); err != nil || !isDebit {
			return nil, fmt.Errorf("выберите дебетовый продукт выбранного счёта")
		}
		selectedProduct = &productID
	} else if structure != "ordinary" {
		return nil, fmt.Errorf("для регулярной операции выберите обычный счёт и дебетовую карту")
	}
	if message := validateTransactionEndpoints(ctx, tx, userID, accountID, selectedProduct, nil, nil, kind, amount, "0"); message != "" {
		return nil, fmt.Errorf("%s", message)
	}
	if message := validateProductOperationType(ctx, tx, userID, kind, selectedProduct, nil); message != "" {
		return nil, fmt.Errorf("%s", message)
	}
	return selectedProduct, nil
}

func existingRecurringTransaction(ctx context.Context, tx pgx.Tx, userID, accountID, productID int64, title, kind, amount, category string, date time.Time, comment, key string) (int64, bool, error) {
	var id int64
	var samePayload bool
	err := tx.QueryRow(ctx, `SELECT id,
		title=$3 AND operation_type=$4 AND amount=$5::numeric AND category=$6
		AND operation_date=$7::date AND account_id=$8 AND comment=$9
		AND product_id IS NOT DISTINCT FROM $10::bigint
		FROM transactions WHERE user_id=$1 AND idempotency_key=$2`,
		userID, key, title, kind, amount, category, date, accountID, comment, nullableCashProduct(productID)).Scan(&id, &samePayload)
	if err == pgx.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !samePayload {
		return 0, false, fmt.Errorf("idempotency key %q is already used for a different transaction", key)
	}
	return id, true, nil
}

func insertRecurringTransaction(ctx context.Context, tx pgx.Tx, userID, accountID int64, productID int64, title, kind, amount, category string, date time.Time, comment, key string) (int64, error) {
	if id, found, err := existingRecurringTransaction(ctx, tx, userID, accountID, productID, title, kind, amount, category, date, comment, key); err != nil {
		return 0, err
	} else if found {
		return id, nil
	}
	selectedProduct, err := validateRecurringAccount(ctx, tx, userID, accountID, productID, kind, amount)
	if err != nil {
		return 0, err
	}
	// Recheck after acquiring the account/product locks so concurrent retries
	// cannot be mistaken for an overdraft after the first request commits.
	if id, found, err := existingRecurringTransaction(ctx, tx, userID, accountID, productID, title, kind, amount, category, date, comment, key); err != nil {
		return 0, err
	} else if found {
		return id, nil
	}
	if kind == "expense" {
		if err := validateExchangeSourceBalance(ctx, tx, userID, accountID, selectedProduct, amount, "0", 0); err != nil {
			return 0, fmt.Errorf("недостаточно средств на выбранном счёте")
		}
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO transactions(user_id,account_id,product_id,title,operation_type,amount,category,operation_date,comment,idempotency_key)
  VALUES($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10)
  ON CONFLICT(user_id,idempotency_key) DO NOTHING RETURNING id`,
		userID, accountID, nullableCashProduct(productID), title, kind, amount, category, date, comment, key).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != pgx.ErrNoRows {
		return 0, err
	}
	if existingID, found, lookupErr := existingRecurringTransaction(ctx, tx, userID, accountID, productID, title, kind, amount, category, date, comment, key); lookupErr != nil {
		return 0, lookupErr
	} else if found {
		return existingID, nil
	}
	return 0, fmt.Errorf("idempotency key %q is already used for a different transaction", key)
}
func recurringHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.URL.Path != "/api/recurring" {
		recurringItemHandler(w, r, database)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, err := database.Query(r.Context(), `SELECT id,title,operation_type,amount::text,category,account_id,product_id,frequency,next_date::text,end_date::text,status FROM recurring_operations WHERE user_id=$1 ORDER BY next_date,id`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить регулярные операции"}`, 500)
			return
		}
		defer rows.Close()
		items := make([]recurringResponse, 0)
		for rows.Next() {
			var x recurringResponse
			var account, product pgtype.Int8
			var end *string
			if err := rows.Scan(&x.ID, &x.Title, &x.Type, &x.Amount, &x.Category, &account, &product, &x.Frequency, &x.NextDate, &end, &x.Status); err != nil {
				http.Error(w, `{"error":"Ошибка чтения расписания"}`, 500)
				return
			}
			if account.Valid {
				v := account.Int64
				x.AccountID = &v
			}
			if product.Valid {
				v := product.Int64
				x.ProductID = &v
			}
			x.EndDate = end
			items = append(items, x)
		}
		missedRows, err := database.Query(r.Context(), `SELECT o.id,o.recurring_id,r.title,r.operation_type,r.amount::text,r.category,r.account_id,r.product_id,o.occurrence_date::text FROM recurring_occurrences o JOIN recurring_operations r ON r.id=o.recurring_id WHERE o.user_id=$1 AND o.status='pending' AND r.status<>'deleted' ORDER BY o.occurrence_date,o.id`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить пропущенные даты"}`, 500)
			return
		}
		defer missedRows.Close()
		missed := make([]recurringOccurrence, 0)
		for missedRows.Next() {
			var x recurringOccurrence
			var account, product pgtype.Int8
			if err := missedRows.Scan(&x.ID, &x.RecurringID, &x.Title, &x.Type, &x.Amount, &x.Category, &account, &product, &x.Date); err != nil {
				http.Error(w, `{"error":"Ошибка чтения пропущенных дат"}`, 500)
				return
			}
			if account.Valid {
				v := account.Int64
				x.AccountID = &v
			}
			if product.Valid {
				v := product.Int64
				x.ProductID = &v
			}
			missed = append(missed, x)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "missed": missed})
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 24<<10)
		var in recurringPayload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, 400)
			return
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Type = strings.TrimSpace(in.Type)
		in.Amount = strings.TrimSpace(in.Amount)
		in.Category = strings.TrimSpace(in.Category)
		next, err := recurringPayloadDate(in.NextDate)
		var endDate any
		var endValue time.Time
		if in.EndDate != "" {
			parsedEnd, endErr := recurringPayloadDate(in.EndDate)
			if endErr != nil {
				http.Error(w, `{"error":"Некорректная дата завершения"}`, 400)
				return
			}
			endDate = parsedEnd
			endValue = parsedEnd
		}
		if in.Title == "" || len([]rune(in.Title)) > 160 || (in.Type != "income" && in.Type != "expense") || !accountAmountPattern.MatchString(in.Amount) || strings.HasPrefix(in.Amount, "-") || strings.Trim(in.Amount, "0.") == "" || in.Category == "" || len([]rune(in.Category)) > 80 || in.AccountID <= 0 || err != nil || (in.EndDate != "" && (endDate == nil || endValue.Before(next))) {
			http.Error(w, `{"error":"Проверьте параметры регулярной операции"}`, 400)
			return
		}
		if in.Frequency != "daily" && in.Frequency != "weekly" && in.Frequency != "monthly" && in.Frequency != "yearly" {
			http.Error(w, `{"error":"Неизвестная периодичность"}`, 400)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать создание расписания"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		if _, err := validateRecurringAccount(r.Context(), tx, userID, in.AccountID, in.ProductID, in.Type, in.Amount); err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, 400)
			return
		}
		var item recurringResponse
		err = tx.QueryRow(r.Context(), `INSERT INTO recurring_operations(user_id,account_id,product_id,title,operation_type,amount,category,frequency,next_date,end_date,anchor_day,anchor_month) VALUES($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10,EXTRACT(DAY FROM $9::date)::smallint,EXTRACT(MONTH FROM $9::date)::smallint) RETURNING id,title,operation_type,amount::text,category,account_id,product_id,frequency,next_date::text,end_date::text,status`, userID, in.AccountID, nullableCashProduct(in.ProductID), in.Title, in.Type, in.Amount, in.Category, in.Frequency, next, endDate).Scan(&item.ID, &item.Title, &item.Type, &item.Amount, &item.Category, &item.AccountID, &item.ProductID, &item.Frequency, &item.NextDate, &item.EndDate, &item.Status)
		if err != nil {
			http.Error(w, `{"error":"Не удалось создать расписание"}`, 500)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось сохранить расписание"}`, 500)
			return
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
	}
}
func recurringItemHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/recurring/"), "/"), "/")
	if len(parts) == 3 && parts[0] == "occurrences" {
		occurrenceAction(w, r, database, userID, parts[1], parts[2])
		return
	}
	if len(parts) == 3 && parts[1] == "occurrences" {
		occurrenceAction(w, r, database, userID, parts[0], parts[2])
		return
	}
	if len(parts) == 2 && parts[1] == "history" {
		recurringHistoryHandler(w, r, database, userID, parts[0])
		return
	}
	if len(parts) != 1 {
		http.Error(w, `{"error":"Некорректный адрес"}`, 400)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, `{"error":"Некорректный идентификатор"}`, 400)
		return
	}
	switch r.Method {
	case http.MethodDelete:
		tag, err := database.Exec(r.Context(), `UPDATE recurring_operations SET status='deleted',updated_at=NOW() WHERE id=$1 AND user_id=$2 AND status<>'deleted'`, id, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось удалить расписание"}`, 500)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, `{"error":"Расписание не найдено"}`, 404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
	case http.MethodPatch:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var in recurringPayload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, 400)
			return
		}
		if in.Status != "active" && in.Status != "paused" {
			http.Error(w, `{"error":"Статус должен быть active или paused"}`, 400)
			return
		}
		if in.Title == "" {
			tx, err := database.Begin(r.Context())
			if err != nil {
				http.Error(w, `{"error":"Не удалось начать обновление расписания"}`, 500)
				return
			}
			defer tx.Rollback(r.Context())
			var currentAccount, currentProduct pgtype.Int8
			if err := tx.QueryRow(r.Context(), `SELECT account_id,product_id FROM recurring_operations WHERE id=$1 AND user_id=$2 AND status<>'deleted' FOR UPDATE`, id, userID).Scan(&currentAccount, &currentProduct); err != nil {
				http.Error(w, `{"error":"Расписание не найдено"}`, 404)
				return
			}
			accountID, productID := int64(0), int64(0)
			if currentAccount.Valid { accountID = currentAccount.Int64 }
			if currentProduct.Valid { productID = currentProduct.Int64 }
			if in.AccountID > 0 {
				if in.AccountID != accountID { productID = in.ProductID }
				accountID = in.AccountID
				if in.ProductID > 0 { productID = in.ProductID }
			}
			if in.Status == "active" || in.AccountID > 0 {
				if accountID <= 0 {
					http.Error(w, `{"error":"Для возобновления выберите активный счёт"}`, 400)
					return
				}
				if _, err := validateRecurringAccount(r.Context(), tx, userID, accountID, productID, "income", "1"); err != nil {
					http.Error(w, `{"error":"`+err.Error()+`"}`, 400)
					return
				}
			}
			_, err = tx.Exec(r.Context(), `UPDATE recurring_operations SET status=$3,account_id=NULLIF($4,0),product_id=NULLIF($5,0),updated_at=NOW() WHERE id=$1 AND user_id=$2 AND status<>'deleted'`, id, userID, in.Status, accountID, productID)
			if err != nil {
				http.Error(w, `{"error":"Не удалось обновить расписание"}`, 500)
				return
			}
			if err := tx.Commit(r.Context()); err != nil {
				http.Error(w, `{"error":"Не удалось завершить обновление расписания"}`, 500)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
			return
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Type = strings.TrimSpace(in.Type)
		in.Amount = strings.TrimSpace(in.Amount)
		in.Category = strings.TrimSpace(in.Category)
		nextDate, err := recurringPayloadDate(in.NextDate)
		if err != nil {
			http.Error(w, `{"error":"Некорректная следующая дата"}`, 400)
			return
		}
		var endDate any
		var endValue time.Time
		if in.EndDate != "" {
			v, e := recurringPayloadDate(in.EndDate)
			if e != nil {
				http.Error(w, `{"error":"Некорректная дата завершения"}`, 400)
				return
			}
			endDate = v
			endValue = v
		}
		if in.Title == "" || len([]rune(in.Title)) > 160 || (in.Type != "income" && in.Type != "expense") || !accountAmountPattern.MatchString(in.Amount) || strings.HasPrefix(in.Amount, "-") || strings.Trim(in.Amount, "0.") == "" || in.Category == "" || len([]rune(in.Category)) > 80 || in.AccountID <= 0 || (in.Frequency != "daily" && in.Frequency != "weekly" && in.Frequency != "monthly" && in.Frequency != "yearly") || (in.EndDate != "" && endValue.Before(nextDate)) {
			http.Error(w, `{"error":"Проверьте поля регулярной операции"}`, 400)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать изменение расписания"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		var lockedRecurringID int64
		if err := tx.QueryRow(r.Context(), `SELECT id FROM recurring_operations WHERE id=$1 AND user_id=$2 AND status<>'deleted' FOR UPDATE`, id, userID).Scan(&lockedRecurringID); err != nil {
			http.Error(w, `{"error":"Расписание не найдено"}`, 404)
			return
		}
		if _, err := validateRecurringAccount(r.Context(), tx, userID, in.AccountID, in.ProductID, in.Type, in.Amount); err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, 400)
			return
		}
		tag, err := tx.Exec(r.Context(), `UPDATE recurring_operations SET title=$3,operation_type=$4,amount=$5::numeric,category=$6,account_id=$7,product_id=NULLIF($8,0),frequency=$9,next_date=$10,end_date=$11,anchor_day=EXTRACT(DAY FROM $10::date)::smallint,anchor_month=EXTRACT(MONTH FROM $10::date)::smallint,status=$12,updated_at=NOW() WHERE id=$1 AND user_id=$2 AND status<>'deleted'`, id, userID, in.Title, in.Type, in.Amount, in.Category, in.AccountID, in.ProductID, in.Frequency, nextDate, endDate, in.Status)
		if err != nil {
			http.Error(w, `{"error":"Не удалось изменить регулярную операцию"}`, 500)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, `{"error":"Расписание не найдено"}`, 404)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить изменение расписания"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
	}
}
func occurrenceAction(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool, userID int64, rawID, action string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
		return
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 || (action != "confirm" && action != "skip") {
		http.Error(w, `{"error":"Некорректное действие"}`, 400)
		return
	}
	tx, err := database.Begin(r.Context())
	if err != nil {
		http.Error(w, `{"error":"Не удалось обработать дату"}`, 500)
		return
	}
	defer tx.Rollback(r.Context())
	var recurringID int64
	if err := tx.QueryRow(r.Context(), `SELECT recurring_id FROM recurring_occurrences WHERE id=$1 AND user_id=$2`, id, userID).Scan(&recurringID); err != nil {
		http.Error(w, `{"error":"Пропущенная дата не найдена"}`, 404)
		return
	}
	var lockedRecurringID int64
	if err := tx.QueryRow(r.Context(), `SELECT id FROM recurring_operations WHERE id=$1 AND user_id=$2 FOR UPDATE`, recurringID, userID).Scan(&lockedRecurringID); err != nil {
		http.Error(w, `{"error":"Расписание не найдено"}`, 404)
		return
	}
	var accountID, productID pgtype.Int8
	var title, kind, amount, category, date string
	var status, recurringStatus string
	err = tx.QueryRow(r.Context(), `SELECT o.recurring_id,r.account_id,r.product_id,r.title,r.operation_type,r.amount::text,r.category,o.occurrence_date::text,o.status,r.status FROM recurring_occurrences o JOIN recurring_operations r ON r.id=o.recurring_id WHERE o.id=$1 AND o.user_id=$2 FOR UPDATE OF o`, id, userID).Scan(&recurringID, &accountID, &productID, &title, &kind, &amount, &category, &date, &status, &recurringStatus)
	if err != nil {
		http.Error(w, `{"error":"Пропущенная дата не найдена"}`, 404)
		return
	}
	if recurringStatus == "deleted" {
		http.Error(w, `{"error":"Расписание удалено. История доступна только для просмотра."}`, 409)
		return
	}
	if status != "pending" {
		http.Error(w, `{"error":"Эта дата уже обработана"}`, 409)
		return
	}
	var transactionID any
	if action == "confirm" {
		if !accountID.Valid || accountID.Int64 <= 0 {
			http.Error(w, `{"error":"Сначала назначьте счёт регулярной операции"}`, 409)
			return
		}
		parsed, _ := time.Parse("2006-01-02", date)
		var idValue int64
		productValue := int64(0)
		if productID.Valid { productValue = productID.Int64 }
		idValue, err = insertRecurringTransaction(r.Context(), tx, userID, accountID.Int64, productValue, title, kind, amount, category, parsed, "Автоматическая регулярная операция", "recurring:"+strconv.FormatInt(recurringID, 10)+":"+date)
		if err != nil {
			http.Error(w, `{"error":"Ключ регулярной операции уже занят другой финансовой записью или не удалось создать операцию"}`, 409)
			return
		}
		transactionID = idValue
	}
	newStatus := "skipped"
	if action == "confirm" {
		newStatus = "confirmed"
	}
	_, err = tx.Exec(r.Context(), `UPDATE recurring_occurrences SET status=$2,transaction_id=$3,resolved_at=NOW() WHERE id=$1`, id, newStatus, transactionID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось отметить дату"}`, 500)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, `{"error":"Не удалось завершить действие"}`, 500)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

func processRecurringDue(database *pgxpool.Pool) {
	ctx := context.Background()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	rows, err := database.Query(ctx, `SELECT id FROM recurring_operations WHERE status='active' AND next_date<=CURRENT_DATE ORDER BY id LIMIT 500`)
	if err != nil {
		log.Printf("recurring scheduler: %v", err)
		return
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		processOneRecurring(ctx, database, id, today)
	}
}
func processOneRecurring(ctx context.Context, database *pgxpool.Pool, id int64, today time.Time) {
	tx, err := database.Begin(ctx)
	if err != nil {
		log.Printf("recurring begin: %v", err)
		return
	}
	defer tx.Rollback(ctx)
	var userID int64
	var accountID, productID pgtype.Int8
	var title, kind, amount, category, frequency string
	var next time.Time
	var end *time.Time
	var anchorDay, anchorMonth int
	err = tx.QueryRow(ctx, `SELECT user_id,account_id,product_id,title,operation_type,amount::text,category,frequency,next_date,end_date,anchor_day,anchor_month FROM recurring_operations WHERE id=$1 AND status='active' FOR UPDATE`, id).Scan(&userID, &accountID, &productID, &title, &kind, &amount, &category, &frequency, &next, &end, &anchorDay, &anchorMonth)
	if err != nil {
		return
	}
	next = next.UTC()
	if end != nil {
		v := end.UTC()
		end = &v
	}
	missedCount := 0
	processedDates := 0
	for next.Before(today) && processedDates < 500 {
		if end != nil && next.After(*end) {
			if missedCount > 0 {
				_, _ = tx.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'recurring_missed','Есть пропущенные регулярные операции',$2,'recurring',$3)`, userID, title+" · пропущено дат: "+strconv.Itoa(missedCount), id)
			}
			_, _ = tx.Exec(ctx, `UPDATE recurring_operations SET status='completed',updated_at=NOW() WHERE id=$1`, id)
			_ = tx.Commit(ctx)
			return
		}
		tag, err := tx.Exec(ctx, `INSERT INTO recurring_occurrences(recurring_id,user_id,occurrence_date) VALUES($1,$2,$3) ON CONFLICT(recurring_id,occurrence_date) DO NOTHING`, id, userID, next)
		if err != nil {
			log.Printf("recurring missed date: %v", err)
			return
		}
		if tag.RowsAffected() > 0 {
			missedCount++
		}
		processedDates++
		next = nextRecurringDate(next, frequency, anchorDay, anchorMonth)
	}
	if processedDates == 500 && next.Before(today) {
		if missedCount > 0 {
			_, _ = tx.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'recurring_missed','Есть пропущенные регулярные операции',$2,'recurring',$3)`, userID, title+" · пропущено дат: "+strconv.Itoa(missedCount), id)
		}
		if _, err := tx.Exec(ctx, `UPDATE recurring_operations SET next_date=$2,updated_at=NOW() WHERE id=$1`, id, next); err != nil {
			log.Printf("recurring backlog checkpoint: %v", err)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			log.Printf("recurring backlog checkpoint commit: %v", err)
		}
		return
	}
	if missedCount > 0 {
		_, _ = tx.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'recurring_missed','Есть пропущенные регулярные операции',$2,'recurring',$3)`, userID, title+" · пропущено дат: "+strconv.Itoa(missedCount), id)
	}
	if next.Equal(today) {
		if end != nil && next.After(*end) {
			_, _ = tx.Exec(ctx, `UPDATE recurring_operations SET status='completed',updated_at=NOW() WHERE id=$1`, id)
			_ = tx.Commit(ctx)
			return
		}
		key := "recurring:" + strconv.FormatInt(id, 10) + ":" + next.Format("2006-01-02")
		accountValue, productValue := int64(0), int64(0)
		if accountID.Valid { accountValue = accountID.Int64 }
		if productID.Valid { productValue = productID.Int64 }
		var transactionID int64
		var insertErr error
		if accountValue > 0 {
			transactionID, insertErr = insertRecurringTransaction(ctx, tx, userID, accountValue, productValue, title, kind, amount, category, next, "Автоматическая регулярная операция", key)
		} else {
			insertErr = fmt.Errorf("активный счёт для регулярной операции не выбран")
		}
		if insertErr != nil {
			log.Printf("recurring create transaction: %v", insertErr)
			_, _ = tx.Exec(ctx, `INSERT INTO recurring_occurrences(recurring_id,user_id,occurrence_date,status) VALUES($1,$2,$3,'pending') ON CONFLICT(recurring_id,occurrence_date) DO NOTHING`, id, userID, next)
			_, _ = tx.Exec(ctx, `UPDATE recurring_operations SET status='paused',updated_at=NOW() WHERE id=$1`, id)
			_ = tx.Commit(ctx)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO recurring_occurrences(recurring_id,user_id,occurrence_date,status,transaction_id,resolved_at)
   VALUES($1,$2,$3,'confirmed',$4,NOW())
   ON CONFLICT(recurring_id,occurrence_date) DO UPDATE SET status='confirmed',transaction_id=EXCLUDED.transaction_id,resolved_at=NOW()`, id, userID, next, transactionID)
		if err != nil {
			log.Printf("recurring history: %v", err)
			return
		}
		_, _ = tx.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'recurring_created','Создана регулярная операция',$2,'recurring',$3)`, userID, title+" · "+next.Format("02.01.2006"), id)
		next = nextRecurringDate(next, frequency, anchorDay, anchorMonth)
	}
	status := "active"
	if end != nil && next.After(*end) {
		status = "completed"
	}
	_, err = tx.Exec(ctx, `UPDATE recurring_operations SET next_date=$2,status=$3,updated_at=NOW() WHERE id=$1`, id, next, status)
	if err != nil {
		log.Printf("recurring update schedule: %v", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("recurring commit: %v", err)
	}
}
func startRecurringScheduler(database *pgxpool.Pool) {
	go func() {
		processRecurringDue(database)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			processRecurringDue(database)
		}
	}()
}

type recurringHistoryItem struct {
	ID            int64     `json:"id"`
	Date          string    `json:"date"`
	Status        string    `json:"status"`
	TransactionID *int64    `json:"transactionId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

func recurringHistoryHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool, userID int64, rawID string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
		return
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, `{"error":"Некорректное расписание"}`, 400)
		return
	}
	rows, err := database.Query(r.Context(), `SELECT id,occurrence_date::text,status,transaction_id,created_at FROM recurring_occurrences WHERE recurring_id=$1 AND user_id=$2 ORDER BY occurrence_date DESC,id DESC`, id, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось загрузить историю расписания"}`, 500)
		return
	}
	defer rows.Close()
	items := make([]recurringHistoryItem, 0)
	for rows.Next() {
		var x recurringHistoryItem
		var transactionID pgtype.Int8
		if err := rows.Scan(&x.ID, &x.Date, &x.Status, &transactionID, &x.CreatedAt); err != nil {
			http.Error(w, `{"error":"Ошибка чтения истории"}`, 500)
			return
		}
		if transactionID.Valid {
			v := transactionID.Int64
			x.TransactionID = &v
		}
		items = append(items, x)
	}
	_ = json.NewEncoder(w).Encode(items)
}
