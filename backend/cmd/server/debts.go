package main

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type debtPayload struct {
	Name          string `json:"name"`
	Direction     string `json:"direction"`
	InitialAmount string `json:"initialAmount"`
	DueDate       string `json:"dueDate"`
	Comment       string `json:"comment"`
	Status        string `json:"status"`
}
type debtResponse struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Direction       string    `json:"direction"`
	InitialAmount   string    `json:"initialAmount"`
	RemainingAmount string    `json:"remainingAmount"`
	DueDate         *string   `json:"dueDate,omitempty"`
	Comment         string    `json:"comment"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"createdAt"`
}
type debtPaymentPayload struct {
	Amount         string `json:"amount"`
	AccountID      int64  `json:"accountId"`
	ProductID      int64  `json:"productId"`
	Date           string `json:"date"`
	Comment        string `json:"comment"`
	IdempotencyKey string `json:"idempotencyKey"`

	PaymentMethod string `json:"paymentMethod"`
}
type debtPaymentResponse struct {
	ID            int64     `json:"id"`
	Amount        string    `json:"amount"`
	AccountID     *int64    `json:"accountId,omitempty"`
	TransactionID *int64    `json:"transactionId,omitempty"`
	Date          string    `json:"date"`
	Comment       string    `json:"comment"`
	CreatedAt     time.Time `json:"createdAt"`
}

func debtsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.URL.Path != "/api/debts" {
		debtItemHandler(w, r, database)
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
		rows, err := database.Query(r.Context(), `SELECT d.id,d.name,d.direction,COALESCE(cp.principal,d.initial_amount)::text,(d.initial_amount-COALESCE(SUM(p.amount),0))::text,d.due_date::text,d.comment,d.status,d.created_at FROM debts d LEFT JOIN credit_products cp ON cp.debt_id=d.id AND cp.user_id=d.user_id LEFT JOIN debt_payments p ON p.debt_id=d.id AND p.user_id=d.user_id WHERE d.user_id=$1 AND (cp.id IS NULL OR EXISTS(SELECT 1 FROM accounts a WHERE a.id=cp.account_id AND a.user_id=cp.user_id AND a.deleted_at IS NULL)) GROUP BY d.id,cp.principal ORDER BY d.created_at DESC,d.id DESC`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить долги"}`, 500)
			return
		}
		defer rows.Close()
		items := make([]debtResponse, 0)
		for rows.Next() {
			var x debtResponse
			var due *string
			if err := rows.Scan(&x.ID, &x.Name, &x.Direction, &x.InitialAmount, &x.RemainingAmount, &due, &x.Comment, &x.Status, &x.CreatedAt); err != nil {
				http.Error(w, `{"error":"Ошибка чтения долгов"}`, 500)
				return
			}
			x.DueDate = due
			items = append(items, x)
		}
		if rows.Err() != nil {
			http.Error(w, `{"error":"Ошибка чтения долгов"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(items)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var in debtPayload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, 400)
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		in.Direction = strings.TrimSpace(in.Direction)
		in.InitialAmount = strings.TrimSpace(in.InitialAmount)
		in.Comment = strings.TrimSpace(in.Comment)
		if in.Name == "" || len([]rune(in.Name)) > 160 || (in.Direction != "i_owe" && in.Direction != "owed_to_me") || !accountAmountPattern.MatchString(in.InitialAmount) || strings.HasPrefix(in.InitialAmount, "-") || strings.Trim(in.InitialAmount, "0.") == "" || len([]rune(in.Comment)) > 1000 {
			http.Error(w, `{"error":"Проверьте название, направление и сумму долга"}`, 400)
			return
		}
		var due any
		if in.DueDate != "" {
			d, e := time.Parse("2006-01-02", in.DueDate)
			if e != nil {
				http.Error(w, `{"error":"Некорректная дата возврата"}`, 400)
				return
			}
			due = d
		}
		var x debtResponse
		var dueText *string
		err = database.QueryRow(r.Context(), `INSERT INTO debts(user_id,name,direction,initial_amount,due_date,comment) VALUES($1,$2,$3,$4::numeric,$5,$6) RETURNING id,name,direction,initial_amount::text,initial_amount::text,due_date::text,comment,status,created_at`, userID, in.Name, in.Direction, in.InitialAmount, due, in.Comment).Scan(&x.ID, &x.Name, &x.Direction, &x.InitialAmount, &x.RemainingAmount, &dueText, &x.Comment, &x.Status, &x.CreatedAt)
		if err != nil {
			http.Error(w, `{"error":"Не удалось создать долг"}`, 500)
			return
		}
		x.DueDate = dueText
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(x)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
	}
}
func debtItemHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/debts/"), "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, `{"error":"Некорректный идентификатор долга"}`, 400)
		return
	}
	if len(parts) == 2 && parts[1] == "payments" {
		debtPaymentsHandler(w, r, database, userID, id)
		return
	}
	if len(parts) != 1 {
		http.Error(w, `{"error":"Некорректный адрес"}`, 400)
		return
	}
	switch r.Method {
	case http.MethodDelete:
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать удаление долга"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		var lockedID int64
		err = tx.QueryRow(r.Context(), `SELECT id FROM debts WHERE id=$1 AND user_id=$2 FOR UPDATE`, id, userID).Scan(&lockedID)
		if err == pgx.ErrNoRows {
			http.Error(w, `{"error":"Долг не найден"}`, 404)
			return
		}
		if err != nil {
			http.Error(w, `{"error":"Не удалось проверить долг"}`, 500)
			return
		}
		var linkedCredit bool
		if err:=tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM credit_products WHERE debt_id=$1 AND user_id=$2)`,id,userID).Scan(&linkedCredit);err!=nil { http.Error(w, `{"error":"Не удалось проверить связь с кредитным продуктом"}`,500);return }
		if linkedCredit { http.Error(w, `{"error":"Кредит удаляется вместе со связанным кредитным счётом в разделе «Счета»"}`,http.StatusConflict);return }
		var hasPayments bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM debt_payments WHERE debt_id=$1 AND user_id=$2)`, id, userID).Scan(&hasPayments); err != nil {
			http.Error(w, `{"error":"Не удалось проверить историю платежей"}`, 500)
			return
		}
		if hasPayments {
			http.Error(w, `{"error":"Нельзя удалить долг с историей платежей. Закройте долг, чтобы сохранить финансовую историю."}`, http.StatusConflict)
			return
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM debts WHERE id=$1 AND user_id=$2`, id, userID); err != nil {
			http.Error(w, `{"error":"Не удалось удалить долг"}`, 500)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить удаление долга"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
	case http.MethodPatch:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var in debtPayload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, 400)
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		in.Comment = strings.TrimSpace(in.Comment)
		if in.Name == "" || len([]rune(in.Name)) > 160 || (in.Status != "open" && in.Status != "closed") || len([]rune(in.Comment)) > 1000 {
			http.Error(w, `{"error":"Проверьте поля долга"}`, 400)
			return
		}
		var due any
		if in.DueDate != "" {
			d, e := time.Parse("2006-01-02", in.DueDate)
			if e != nil {
				http.Error(w, `{"error":"Некорректная дата возврата"}`, 400)
				return
			}
			due = d
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать обновление долга"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		var initialAmount string
		err = tx.QueryRow(r.Context(), `SELECT initial_amount::text FROM debts WHERE id=$1 AND user_id=$2 FOR UPDATE`, id, userID).Scan(&initialAmount)
		if err == pgx.ErrNoRows {
			http.Error(w, `{"error":"Долг не найден"}`, 404)
			return
		}
		if err != nil {
			http.Error(w, `{"error":"Не удалось проверить долг"}`, 500)
			return
		}
		var hasOutstanding bool
		if err := tx.QueryRow(r.Context(), `SELECT $1::numeric>COALESCE(SUM(amount),0) FROM debt_payments WHERE debt_id=$2 AND user_id=$3`, initialAmount, id, userID).Scan(&hasOutstanding); err != nil {
			http.Error(w, `{"error":"Не удалось проверить остаток долга"}`, 500)
			return
		}
		if in.Status == "open" && !hasOutstanding {
			http.Error(w, `{"error":"Полностью погашенный долг нельзя снова открыть"}`, 409)
			return
		}
		tag, err := tx.Exec(r.Context(), `UPDATE debts SET name=$3,due_date=$4,comment=$5,status=$6,updated_at=NOW() WHERE id=$1 AND user_id=$2`, id, userID, in.Name, due, in.Comment, in.Status)
		if err != nil {
			http.Error(w, `{"error":"Не удалось обновить долг"}`, 500)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, `{"error":"Долг не найден"}`, 404)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить обновление долга"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
	}
}
func debtPaymentsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool, userID, debtID int64) {
	var debtExists bool
	if err := database.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM debts WHERE id=$1 AND user_id=$2)`, debtID, userID).Scan(&debtExists); err != nil {
		http.Error(w, `{"error":"Не удалось проверить долг"}`, 500)
		return
	}
	if !debtExists {
		http.Error(w, `{"error":"Долг не найден"}`, 404)
		return
	}
	if r.Method == http.MethodGet {
		rows, err := database.Query(r.Context(), `SELECT id,amount::text,account_id,transaction_id,payment_date::text,comment,created_at FROM debt_payments WHERE debt_id=$1 AND user_id=$2 ORDER BY payment_date DESC,id DESC`, debtID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить платежи"}`, 500)
			return
		}
		defer rows.Close()
		items := make([]debtPaymentResponse, 0)
		for rows.Next() {
			var x debtPaymentResponse
			var accountID, txID pgtype.Int8
			if err := rows.Scan(&x.ID, &x.Amount, &accountID, &txID, &x.Date, &x.Comment, &x.CreatedAt); err != nil {
				http.Error(w, `{"error":"Ошибка чтения платежей"}`, 500)
				return
			}
			if accountID.Valid {
				v := accountID.Int64
				x.AccountID = &v
			}
			if txID.Valid {
				v := txID.Int64
				x.TransactionID = &v
			}
			items = append(items, x)
		}
		if rows.Err() != nil {
			http.Error(w, `{"error":"Ошибка чтения платежей"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var in debtPaymentPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, `{"error":"Некорректные данные"}`, 400)
		return
	}
	in.Amount = strings.TrimSpace(in.Amount)
	in.Comment = strings.TrimSpace(in.Comment)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	date, err := time.Parse("2006-01-02", in.Date)
	if !accountAmountPattern.MatchString(in.Amount) || strings.HasPrefix(in.Amount, "-") || strings.Trim(in.Amount, "0.") == "" || (in.PaymentMethod != "cash_atm" && in.AccountID <= 0) || (in.PaymentMethod != "" && in.PaymentMethod != "account" && in.PaymentMethod != "cash_atm") || len([]rune(in.Comment)) > 500 || in.IdempotencyKey == "" || len(in.IdempotencyKey) > 60 || err != nil {
		http.Error(w, `{"error":"Проверьте сумму, счёт, дату и ключ платежа"}`, 400)
		return
	}
	tx, err := database.Begin(r.Context())
	if err != nil {
		http.Error(w, `{"error":"Не удалось начать платёж"}`, 500)
		return
	}
	defer tx.Rollback(r.Context())
	var name, direction, status string
	var initial string
	err = tx.QueryRow(r.Context(), `SELECT name,direction,initial_amount::text,status FROM debts WHERE id=$1 AND user_id=$2 FOR UPDATE`, debtID, userID).Scan(&name, &direction, &initial, &status)
	if err != nil {
		http.Error(w, `{"error":"Долг не найден"}`, 404)
		return
	}
	var existing debtPaymentResponse
	var existingAccountID, existingTxID pgtype.Int8
	err = tx.QueryRow(r.Context(), `SELECT id,amount::text,account_id,transaction_id,payment_date::text,comment,created_at FROM debt_payments WHERE user_id=$1 AND idempotency_key=$2`, userID, in.IdempotencyKey).Scan(&existing.ID, &existing.Amount, &existingAccountID, &existingTxID, &existing.Date, &existing.Comment, &existing.CreatedAt)
	if err == nil {
		var samePayload bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM debt_payments dp LEFT JOIN transactions t ON t.id=dp.transaction_id WHERE dp.id=$1 AND dp.debt_id=$2 AND dp.amount=$3::numeric AND dp.account_id IS NOT DISTINCT FROM $4::bigint AND dp.payment_date=$5::date AND dp.comment=$6 AND ((dp.transaction_id IS NULL AND $7::text='cash_atm') OR (dp.transaction_id IS NOT NULL AND $7::text<>'cash_atm' AND t.product_id IS NOT DISTINCT FROM $8::bigint)))`, existing.ID, debtID, in.Amount, nullableCashProduct(in.AccountID), date, in.Comment, in.PaymentMethod, nullableCashProduct(in.ProductID)).Scan(&samePayload); e != nil {
			http.Error(w, `{"error":"Не удалось проверить повтор платежа"}`, 500)
			return
		}
		if !samePayload {
			http.Error(w, `{"error":"Ключ идемпотентности уже использован для другого платежа"}`, 409)
			return
		}
		if existingAccountID.Valid {
			v := existingAccountID.Int64
			existing.AccountID = &v
		}
		if existingTxID.Valid {
			v := existingTxID.Int64
			existing.TransactionID = &v
		}
		if e := tx.Commit(r.Context()); e != nil {
			http.Error(w, `{"error":"Не удалось завершить платёж"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(existing)
		return
	}
	if err != pgx.ErrNoRows {
		http.Error(w, `{"error":"Не удалось проверить повтор платежа"}`, 500)
		return
	}
	if status != "open" {
		http.Error(w, `{"error":"Долг уже закрыт"}`, 409)
		return
	}
	if in.PaymentMethod == "cash_atm" {
		var creditAccountID int64
		var creditType string
		if err := tx.QueryRow(r.Context(), `SELECT cp.account_id,cp.product_type FROM credit_products cp WHERE cp.debt_id=$1 AND cp.user_id=$2 FOR UPDATE`, debtID, userID).Scan(&creditAccountID,&creditType); err != nil || creditType != "cash_loan" { http.Error(w, `{"error":"Погашение через ATM доступно только для кредита наличными"}`, 400); return }
		if _,err:=tx.Exec(r.Context(), `INSERT INTO cash_wallets(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING`,userID);err!=nil { http.Error(w, `{"error":"Не удалось открыть кошелёк наличных"}`,500);return }
		var walletLock int64
		if err:=tx.QueryRow(r.Context(), `SELECT user_id FROM cash_wallets WHERE user_id=$1 FOR UPDATE`,userID).Scan(&walletLock);err!=nil { http.Error(w, `{"error":"Не удалось заблокировать кошелёк наличных"}`,500);return }
		var walletBalance string
		if err:=tx.QueryRow(r.Context(), `SELECT (w.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text FROM cash_wallets w LEFT JOIN cash_wallet_movements m ON m.user_id=w.user_id WHERE w.user_id=$1 GROUP BY w.user_id,w.initial_balance`,userID).Scan(&walletBalance);err!=nil { http.Error(w, `{"error":"Не удалось проверить баланс наличных"}`,500);return }
		var enough bool
		if err:=tx.QueryRow(r.Context(),"SELECT $1::numeric >= $2::numeric",walletBalance,in.Amount).Scan(&enough);err!=nil||!enough { http.Error(w, `{"error":"В кошельке недостаточно наличных для погашения"}`,409);return }
		if err:=tx.QueryRow(r.Context(), `SELECT d.initial_amount-COALESCE((SELECT SUM(amount) FROM debt_payments WHERE debt_id=d.id AND user_id=d.user_id),0)>=$2::numeric FROM debts d WHERE d.id=$1 AND d.user_id=$3`,debtID,in.Amount,userID).Scan(&enough);err!=nil||!enough { http.Error(w, `{"error":"Платёж превышает остаток задолженности"}`,409);return }
		if _,err:=tx.Exec(r.Context(), `INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key) VALUES($1,$2,'deposit',$3::numeric,$4,'Погашение задолженности ATM (Пополнение наличными)',$5)`,userID,creditAccountID,in.Amount,date,"credit-atm:"+strconv.FormatInt(userID,10)+":"+in.IdempotencyKey);err!=nil { http.Error(w, `{"error":"Не удалось записать пополнение кредита через ATM"}`,500);return }
		var payment debtPaymentResponse
		var nullAccount,nullTx pgtype.Int8
		err=tx.QueryRow(r.Context(), `INSERT INTO debt_payments(debt_id,user_id,amount,account_id,transaction_id,payment_date,comment,idempotency_key) VALUES($1,$2,$3::numeric,NULL,NULL,$4,$5,$6) RETURNING id,amount::text,account_id,transaction_id,payment_date::text,comment,created_at`,debtID,userID,in.Amount,date,in.Comment,in.IdempotencyKey).Scan(&payment.ID,&payment.Amount,&nullAccount,&nullTx,&payment.Date,&payment.Comment,&payment.CreatedAt)
		if err!=nil { http.Error(w, `{"error":"Не удалось сохранить историю погашения"}`,500);return }
		_,_=tx.Exec(r.Context(), `UPDATE debts SET status=CASE WHEN initial_amount-COALESCE((SELECT SUM(amount) FROM debt_payments WHERE debt_id=$1),0)<=0 THEN 'closed' ELSE status END,updated_at=NOW() WHERE id=$1`,debtID)
		if err:=tx.Commit(r.Context());err!=nil { http.Error(w, `{"error":"Не удалось завершить погашение"}`,500);return }
		w.WriteHeader(201);_=json.NewEncoder(w).Encode(payment);return
	}
	var structure, currency string
	if err := tx.QueryRow(r.Context(), `SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' FOR UPDATE`, in.AccountID, userID).Scan(&structure, &currency); err != nil {
		http.Error(w, `{"error":"Активный счёт не найден"}`, 400)
		return
	}
	if currency != "RUB" {
		http.Error(w, `{"error":"Платежи по долгам доступны только с рублёвых счетов"}`, 400)
		return
	}
	var productID *int64
	if structure == "ordinary" {
		if in.ProductID <= 0 {
			http.Error(w, `{"error":"Выберите дебетовую карту"}`, 400)
			return
		}
		var isDebit bool
		if err := tx.QueryRow(r.Context(), `SELECT product_type='debit_card' FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 FOR UPDATE`, in.ProductID, in.AccountID, userID).Scan(&isDebit); err != nil || !isDebit {
			http.Error(w, `{"error":"Выберите дебетовый продукт выбранного счёта"}`, 400)
			return
		}
		productID = &in.ProductID
	} else if structure != "savings" || in.ProductID != 0 {
		http.Error(w, `{"error":"Для платежа выберите накопительный счёт или дебетовую карту"}`, 400)
		return
	}
	txType := "expense"
	if direction == "owed_to_me" {
		txType = "income"
	}
	if message := validateTransactionEndpoints(r.Context(), tx, userID, in.AccountID, productID, nil, nil, txType, in.Amount, "0"); message != "" {
		http.Error(w, `{"error":"`+message+`"}`, 400)
		return
	}
	if message := validateProductOperationType(r.Context(), tx, userID, txType, productID, nil); message != "" {
		http.Error(w, `{"error":"`+message+`"}`, 400)
		return
	}
	if txType == "expense" {
		if err := validateExchangeSourceBalance(r.Context(), tx, userID, in.AccountID, productID, in.Amount, "0", 0); err != nil {
			http.Error(w, `{"error":"Недостаточно средств на выбранном счёте"}`, http.StatusConflict)
			return
		}
	}
	var enough bool
	err = tx.QueryRow(r.Context(), `SELECT d.initial_amount-COALESCE(SUM(p.amount),0)>=$2::numeric FROM debts d LEFT JOIN debt_payments p ON p.debt_id=d.id WHERE d.id=$1 GROUP BY d.id`, debtID, in.Amount).Scan(&enough)
	if err != nil || !enough {
		http.Error(w, `{"error":"Платёж превышает остаток долга"}`, 409)
		return
	}
	transactionKey := "debt-payment:" + strconv.FormatInt(userID, 10) + ":" + in.IdempotencyKey
	var transactionID int64
	err = tx.QueryRow(r.Context(), `INSERT INTO transactions(user_id,account_id,product_id,title,operation_type,amount,category,operation_date,comment,idempotency_key) VALUES($1,$2,$3,$4,$5,$6::numeric,'Долги',$7,$8,$9) RETURNING id`, userID, in.AccountID, nullableCashProduct(in.ProductID), "Платёж по долгу: "+name, txType, in.Amount, date, in.Comment, transactionKey).Scan(&transactionID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось записать финансовую операцию"}`, 500)
		return
	}
	var payment debtPaymentResponse
	var paymentAccountID, paymentTxID pgtype.Int8
	err = tx.QueryRow(r.Context(), `INSERT INTO debt_payments(debt_id,user_id,amount,account_id,transaction_id,payment_date,comment,idempotency_key) VALUES($1,$2,$3::numeric,$4,$5,$6,$7,$8) RETURNING id,amount::text,account_id,transaction_id,payment_date::text,comment,created_at`, debtID, userID, in.Amount, in.AccountID, transactionID, date, in.Comment, in.IdempotencyKey).Scan(&payment.ID, &payment.Amount, &paymentAccountID, &paymentTxID, &payment.Date, &payment.Comment, &payment.CreatedAt)
	if err != nil {
		http.Error(w, `{"error":"Не удалось сохранить историю платежа"}`, 500)
		return
	}
	if paymentAccountID.Valid {
		v := paymentAccountID.Int64
		payment.AccountID = &v
	}
	if paymentTxID.Valid {
		v := paymentTxID.Int64
		payment.TransactionID = &v
	}
	_, err = tx.Exec(r.Context(), `UPDATE debts SET status=CASE WHEN initial_amount-COALESCE((SELECT SUM(amount) FROM debt_payments WHERE debt_id=$1),0)<=0 THEN 'closed' ELSE status END,updated_at=NOW() WHERE id=$1`, debtID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось обновить остаток долга"}`, 500)
		return
	}
	_, _ = tx.Exec(r.Context(), `INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'debt_payment','Записан платёж по долгу',$2,'debt',$3)`, userID, in.Amount+" ₽", debtID)
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, `{"error":"Не удалось завершить платёж"}`, 500)
		return
	}
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(payment)
}
