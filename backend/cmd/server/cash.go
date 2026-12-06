package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type cashMovementPayload struct {
	Type string `json:"type"`
	AccountID int64 `json:"accountId"`
	ProductID int64 `json:"productId"`
	Amount string `json:"amount"`
	Date string `json:"date"`
	Title string `json:"title"`
	IdempotencyKey string `json:"idempotencyKey"`
}

type cashMovementResponse struct {
	ID int64 `json:"id"`
	Type string `json:"type"`
	Currency string `json:"currency"`
	AccountID *int64 `json:"accountId,omitempty"`
	ProductID *int64 `json:"productId,omitempty"`
	Amount string `json:"amount"`
	Date string `json:"date"`
	Title string `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
}

var cashAmountPattern = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,17})(?:\.[0-9]{1,2})?$`)

func nullableCashProduct(productID int64) any {
	if productID > 0 { return productID }
	return nil
}

func cashWalletHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil { http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized); return }

	if r.Method == http.MethodGet {
		_, err := database.Exec(r.Context(), "INSERT INTO cash_wallets(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING", userID)
		if err != nil { http.Error(w, `{"error":"Не удалось открыть кошелёк наличных"}`, http.StatusInternalServerError); return }
		var balance string
		err = database.QueryRow(r.Context(), `
			SELECT (w.initial_balance + COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text
			FROM cash_wallets w LEFT JOIN cash_wallet_movements m ON m.user_id=w.user_id AND m.currency='RUB'
			WHERE w.user_id=$1 GROUP BY w.user_id,w.initial_balance
		`, userID).Scan(&balance)
		if err != nil { http.Error(w, `{"error":"Не удалось рассчитать наличные"}`, http.StatusInternalServerError); return }
		rows, err := database.Query(r.Context(), `
			SELECT id,movement_type,currency,account_id,product_id,amount::text,operation_date,title,created_at
			FROM cash_wallet_movements WHERE user_id=$1 AND currency='RUB' ORDER BY operation_date DESC,id DESC
		`, userID)
		if err != nil { http.Error(w, `{"error":"Не удалось загрузить движения наличных"}`, http.StatusInternalServerError); return }
		defer rows.Close()
		items := make([]cashMovementResponse,0)
		for rows.Next() {
			var item cashMovementResponse
			var accountID, productID pgtype.Int8
			var date time.Time
			if err := rows.Scan(&item.ID,&item.Type,&item.Currency,&accountID,&productID,&item.Amount,&date,&item.Title,&item.CreatedAt); err != nil {
				http.Error(w, `{"error":"Не удалось прочитать движения наличных"}`, http.StatusInternalServerError); return
			}
			if accountID.Valid { value:=accountID.Int64; item.AccountID=&value }
			if productID.Valid { value:=productID.Int64; item.ProductID=&value }
			item.Date=date.Format("2006-01-02")
			items=append(items,item)
		}
		if rows.Err()!=nil { http.Error(w, `{"error":"Ошибка чтения движений наличных"}`, http.StatusInternalServerError); return }
		_ = json.NewEncoder(w).Encode(map[string]any{"balance":balance,"movements":items})
		return
	}

	if r.Method != http.MethodPost { w.Header().Set("Allow","GET, POST"); http.Error(w,`{"error":"Метод не поддерживается"}`,http.StatusMethodNotAllowed); return }
	r.Body=http.MaxBytesReader(w,r.Body,16<<10)
	var input cashMovementPayload
	if err:=json.NewDecoder(r.Body).Decode(&input); err!=nil { http.Error(w,`{"error":"Некорректные данные"}`,http.StatusBadRequest); return }
	input.Type=strings.TrimSpace(input.Type); input.Amount=strings.TrimSpace(input.Amount); input.Title=strings.TrimSpace(input.Title); input.IdempotencyKey=strings.TrimSpace(input.IdempotencyKey)
	if (input.Type!="withdrawal" && input.Type!="deposit") || input.AccountID<=0 || !cashAmountPattern.MatchString(input.Amount) || strings.Trim(input.Amount,"0.")=="" || input.Title=="" || len([]rune(input.Title))>160 || input.IdempotencyKey=="" || len(input.IdempotencyKey)>100 {
		http.Error(w,`{"error":"Проверьте тип операции, счёт, название и положительную сумму"}`,http.StatusBadRequest); return
	}
	date,err:=time.Parse("2006-01-02",input.Date)
	if err!=nil { http.Error(w,`{"error":"Укажите корректную дату"}`,http.StatusBadRequest); return }
	tx,err:=database.Begin(r.Context())
	if err!=nil { http.Error(w,`{"error":"Не удалось начать движение наличных"}`,http.StatusInternalServerError); return }
	defer tx.Rollback(r.Context())
	_,err=tx.Exec(r.Context(),"INSERT INTO cash_wallets(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING",userID)
	if err!=nil { http.Error(w,`{"error":"Не удалось открыть кошелёк наличных"}`,http.StatusInternalServerError); return }
	var currency,structure string
	if err:=tx.QueryRow(r.Context(),"SELECT currency,structure_type FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE",input.AccountID,userID).Scan(&currency,&structure); err!=nil {
		http.Error(w,`{"error":"Счёт не найден"}`,http.StatusBadRequest); return
	}
	if currency!="RUB" { http.Error(w,`{"error":"Кошелёк наличных работает только с рублёвыми счетами"}`,http.StatusBadRequest); return }
	if structure=="foreign" { http.Error(w,`{"error":"Нельзя перемещать валюту иностранного счёта в рублёвый кошелёк наличных без конвертации"}`,http.StatusBadRequest); return }
	if structure=="savings" { http.Error(w,`{"error":"Накопительный счёт можно пополнять и снимать только переводами между собственными счетами"}`,http.StatusBadRequest); return }
	if structure=="ordinary" {
		if input.ProductID<=0 { http.Error(w,`{"error":"Выберите дебетовую карту"}`,http.StatusBadRequest); return }
		var lockedProductID int64
		if err:=tx.QueryRow(r.Context(),"SELECT id FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND product_type='debit_card' AND deleted_at IS NULL FOR UPDATE",input.ProductID,input.AccountID,userID).Scan(&lockedProductID); err!=nil {
			http.Error(w,`{"error":"Для наличных выберите дебетовый продукт этого счёта"}`,http.StatusBadRequest); return
		}
	} else if input.ProductID!=0 { http.Error(w,`{"error":"У накопительного счёта нет продуктов"}`,http.StatusBadRequest); return }

	var lockedWalletUserID int64
	if err:=tx.QueryRow(r.Context(),"SELECT user_id FROM cash_wallets WHERE user_id=$1 FOR UPDATE",userID).Scan(&lockedWalletUserID); err!=nil {
		http.Error(w,`{"error":"Не удалось заблокировать кошелёк наличных"}`,http.StatusInternalServerError); return
	}
	var existing cashMovementResponse
	var existingAccountID, existingProductID pgtype.Int8
	var existingDate time.Time
	err = tx.QueryRow(r.Context(), `
		SELECT id,movement_type,currency,account_id,product_id,amount::text,operation_date,title,created_at
		FROM cash_wallet_movements WHERE user_id=$1 AND idempotency_key=$2
	`, userID, input.IdempotencyKey).Scan(&existing.ID,&existing.Type,&existing.Currency,&existingAccountID,&existingProductID,&existing.Amount,&existingDate,&existing.Title,&existing.CreatedAt)
	if err == nil {
		var samePayload bool
		err = tx.QueryRow(r.Context(), `
			SELECT account_id=$3 AND product_id IS NOT DISTINCT FROM $4::bigint
				AND movement_type=$5 AND amount=$6::numeric AND operation_date=$7::date AND title=$8
			FROM cash_wallet_movements WHERE user_id=$1 AND idempotency_key=$2
		`, userID,input.IdempotencyKey,input.AccountID,nullableCashProduct(input.ProductID),input.Type,input.Amount,date,input.Title).Scan(&samePayload)
		if err != nil {
			http.Error(w,`{"error":"Не удалось проверить повтор движения наличных"}`,http.StatusInternalServerError); return
		}
		if !samePayload {
			http.Error(w,`{"error":"Ключ идемпотентности уже использован для другого движения"}`,http.StatusConflict); return
		}
		if existingAccountID.Valid { value:=existingAccountID.Int64; existing.AccountID=&value }
		if existingProductID.Valid { value:=existingProductID.Int64; existing.ProductID=&value }
		existing.Date=existingDate.Format("2006-01-02")
		if err:=tx.Commit(r.Context()); err!=nil { http.Error(w,`{"error":"Не удалось завершить повтор движения наличных"}`,http.StatusInternalServerError); return }
		_ = json.NewEncoder(w).Encode(existing)
		return
	}
	if err != pgx.ErrNoRows {
		http.Error(w,`{"error":"Не удалось проверить ключ движения наличных"}`,http.StatusInternalServerError); return
	}

	var walletBalance string
	err=tx.QueryRow(r.Context(),`
		SELECT (w.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text
		FROM cash_wallets w LEFT JOIN cash_wallet_movements m ON m.user_id=w.user_id AND m.currency='RUB'
		WHERE w.user_id=$1 GROUP BY w.user_id,w.initial_balance
	`,userID).Scan(&walletBalance)
	if err!=nil { http.Error(w,`{"error":"Не удалось проверить баланс наличных"}`,http.StatusInternalServerError); return }

	var available string
	if structure=="ordinary" {
		err=tx.QueryRow(r.Context(),`
			SELECT (p.initial_balance+COALESCE((SELECT SUM(CASE WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount WHEN t.operation_type='expense' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)+COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0))::text
			FROM account_products p WHERE p.id=$1 AND p.user_id=$2
		`,input.ProductID,userID).Scan(&available)
	} else {
		err=tx.QueryRow(r.Context(),`
			SELECT (a.initial_balance+COALESCE((SELECT SUM(CASE WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount WHEN t.operation_type='expense' AND t.account_id=a.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.account_id=a.id THEN -t.amount WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)+COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0))::text
			FROM accounts a WHERE a.id=$1 AND a.user_id=$2
		`,input.AccountID,userID).Scan(&available)
	}
	if err!=nil { http.Error(w,`{"error":"Не удалось проверить баланс счёта"}`,http.StatusInternalServerError); return }
	if input.Type=="withdrawal" && input.ProductID>0 {
		// Credit products are excluded above; the available debit balance must cover the withdrawal.
	}
	if input.Type=="withdrawal" {
		var enough bool
		err=tx.QueryRow(r.Context(),"SELECT $1::numeric >= $2::numeric",available,input.Amount).Scan(&enough)
		if err!=nil || !enough { http.Error(w,`{"error":"Недостаточно средств на выбранном счёте"}`,http.StatusConflict); return }
	} else {
		var enough bool
		err=tx.QueryRow(r.Context(),"SELECT $1::numeric >= $2::numeric",walletBalance,input.Amount).Scan(&enough)
		if err!=nil || !enough { http.Error(w,`{"error":"В кошельке недостаточно наличных"}`,http.StatusConflict); return }
	}
	var item cashMovementResponse
	var accountID, productID pgtype.Int8
	var productArg any
	if input.ProductID>0 { productArg=input.ProductID }
	err=tx.QueryRow(r.Context(),`
		INSERT INTO cash_wallet_movements(user_id,account_id,product_id,movement_type,amount,operation_date,title,idempotency_key)
		VALUES($1,$2,$3,$4,$5::numeric,$6,$7,$8)
		ON CONFLICT(user_id,idempotency_key) DO NOTHING
		RETURNING id,movement_type,currency,account_id,product_id,amount::text,operation_date,title,created_at
	`,userID,input.AccountID,productArg,input.Type,input.Amount,date,input.Title,input.IdempotencyKey).Scan(&item.ID,&item.Type,&item.Currency,&accountID,&productID,&item.Amount,&date,&item.Title,&item.CreatedAt)
	if err!=nil { http.Error(w,`{"error":"Не удалось сохранить движение наличных или ключ уже использован"}`,http.StatusConflict); return }
	if accountID.Valid { value:=accountID.Int64; item.AccountID=&value }
	if productID.Valid { value:=productID.Int64; item.ProductID=&value }
	item.Date=date.Format("2006-01-02")
	if err:=tx.Commit(r.Context()); err!=nil { http.Error(w,`{"error":"Не удалось завершить движение наличных"}`,http.StatusInternalServerError); return }
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(item)
}
