package main

import (
 "encoding/json"
 "math/big"
 "net/http"
 "strconv"
 "strings"
 "time"

 "github.com/jackc/pgx/v5/pgxpool"
)

type productPayload struct {
 AccountID int64 `json:"accountId"`
 Name string `json:"name"`
 Type string `json:"type"`
 InitialBalance string `json:"initialBalance"`
 CreditLimit string `json:"creditLimit"`
 CreditDebt string `json:"creditDebt"`
 Icon string `json:"icon"`
 Color string `json:"color"`
}

type productResponse struct {
 ID int64 `json:"id"`
 AccountID int64 `json:"accountId"`
 Name string `json:"name"`
 Type string `json:"type"`
 InitialBalance string `json:"initialBalance"`
 CurrentBalance string `json:"currentBalance"`
 CreditLimit string `json:"creditLimit"`
 CreditDebt string `json:"creditDebt"`
 AvailableCredit string `json:"availableCredit"`
 Icon string `json:"icon"`
 Color string `json:"color"`
 CreatedAt time.Time `json:"createdAt"`
}

const productSelect = "SELECT p.id, p.account_id, p.name, p.product_type, p.initial_balance::text, " +
 "CASE WHEN p.product_type='credit_card' THEN '0' ELSE " +
 "(p.initial_balance + COALESCE((SELECT SUM(CASE " +
 "WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount " +
 "WHEN t.operation_type='expense' AND t.product_id=p.id THEN -t.amount " +
 "WHEN t.operation_type='debt_payment' AND t.product_id=p.id THEN -t.amount " +
 "WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount " +
 "WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount - t.bank_fee " +
 "WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount " +
 "WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount " +
 "ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0) + " +
 "COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0))::text END, " +
 "p.credit_limit::text, " +
  "GREATEST(0, p.credit_debt + CASE WHEN p.product_type='credit_card' THEN COALESCE((SELECT SUM(CASE WHEN t.operation_type='expense' AND t.product_id=p.id THEN t.amount WHEN t.operation_type='income' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.transfer_product_id=p.id THEN -t.amount ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0) ELSE 0 END)::text, " +
  "LEAST(p.credit_limit, GREATEST(0, p.credit_limit - p.credit_debt - CASE WHEN p.product_type='credit_card' THEN COALESCE((SELECT SUM(CASE WHEN t.operation_type='expense' AND t.product_id=p.id THEN t.amount WHEN t.operation_type='income' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.transfer_product_id=p.id THEN -t.amount ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0) ELSE 0 END))::text, " +
 "p.icon, p.color, p.created_at FROM account_products p "

func scanProduct(row interface{ Scan(...any) error }) (productResponse, error) {
 var item productResponse
 err := row.Scan(&item.ID, &item.AccountID, &item.Name, &item.Type, &item.InitialBalance, &item.CurrentBalance,
  &item.CreditLimit, &item.CreditDebt, &item.AvailableCredit, &item.Icon, &item.Color, &item.CreatedAt)
 return item, err
}

func creditDebtWithinLimit(baseDebt, creditLimit, transactionNet string) bool {
	debt, ok := new(big.Rat).SetString(baseDebt)
	if !ok {
		return false
	}
	limit, ok := new(big.Rat).SetString(creditLimit)
	if !ok {
		return false
	}
	net, ok := new(big.Rat).SetString(transactionNet)
	if !ok {
		return false
	}
	debt.Add(debt, net)
	return debt.Sign() >= 0 && debt.Cmp(limit) <= 0
}

func validateProduct(input *productPayload) string {
 input.Name = strings.TrimSpace(input.Name)
 if input.AccountID <= 0 || input.Name == "" || len([]rune(input.Name)) > 100 { return "Проверьте счёт и название продукта" }
 if input.Type != "debit_card" && input.Type != "credit_card" { return "Неизвестный тип продукта" }
 input.InitialBalance = strings.TrimSpace(input.InitialBalance)
 input.CreditLimit = strings.TrimSpace(input.CreditLimit)
 input.CreditDebt = strings.TrimSpace(input.CreditDebt)
 if input.InitialBalance == "" { input.InitialBalance = "0" }
 if input.CreditLimit == "" { input.CreditLimit = "0" }
 if input.CreditDebt == "" { input.CreditDebt = "0" }
 isZeroAmount := func(value string) bool { return strings.Trim(value, "0.") == "" }
 for _, amount := range []string{input.InitialBalance, input.CreditLimit, input.CreditDebt} {
  if !accountAmountPattern.MatchString(amount) || strings.HasPrefix(amount, "-") { return "Суммы должны быть неотрицательными числами с точностью до двух знаков" }
 }
 if input.Type == "debit_card" && (!isZeroAmount(input.CreditLimit) || !isZeroAmount(input.CreditDebt)) { return "У дебетовой карты не может быть кредитного лимита или задолженности" }
 if input.Type == "credit_card" && !isZeroAmount(input.InitialBalance) { return "У кредитной карты начальный денежный баланс должен быть равен нулю" }
 if input.Type == "credit_card" {
  limit, _ := new(big.Rat).SetString(input.CreditLimit)
  debt, _ := new(big.Rat).SetString(input.CreditDebt)
  if debt.Cmp(limit) > 0 { return "Задолженность не может превышать кредитный лимит" }
 }
 if !isZeroAmount(input.CreditDebt) && input.Type != "credit_card" { return "Задолженность доступна только для кредитной карты" }
 if input.Icon == "" { input.Icon = "credit-card" }
 if input.Color == "" { input.Color = "#64748b" }
 return ""
}

func productsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
 w.Header().Set("Content-Type", "application/json")
 w.Header().Set("Cache-Control", "no-store")
 userID, err := authenticatedUserID(r, database)
 if err != nil { http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized); return }

 if r.URL.Path == "/api/products" {
  switch r.Method {
  case http.MethodGet:
   accountID, parseErr := strconv.ParseInt(r.URL.Query().Get("accountId"), 10, 64)
   if parseErr != nil || accountID <= 0 { http.Error(w, `{"error":"Укажите счёт"}`, http.StatusBadRequest); return }
   rows, err := database.Query(r.Context(), productSelect+" WHERE p.user_id=$1 AND p.account_id=$2 ORDER BY p.created_at,p.id", userID, accountID)
   if err != nil { http.Error(w, `{"error":"Не удалось загрузить продукты"}`, http.StatusInternalServerError); return }
   defer rows.Close()
   items := make([]productResponse, 0)
   for rows.Next() {
    item, scanErr := scanProduct(rows)
    if scanErr != nil { http.Error(w, `{"error":"Не удалось прочитать продукты"}`, http.StatusInternalServerError); return }
    items = append(items, item)
   }
   if rows.Err() != nil { http.Error(w, `{"error":"Ошибка чтения продуктов"}`, http.StatusInternalServerError); return }
   _ = json.NewEncoder(w).Encode(items)
  case http.MethodPost:
   r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
   var input productPayload
   if err := json.NewDecoder(r.Body).Decode(&input); err != nil { http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest); return }
   if message := validateProduct(&input); message != "" { http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest); return }
   tx, err := database.Begin(r.Context())
   if err != nil { http.Error(w, `{"error":"Не удалось начать создание продукта"}`, http.StatusInternalServerError); return }
   defer tx.Rollback(r.Context())
   var lockedAccountID int64
   err = tx.QueryRow(r.Context(), "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 AND structure_type='ordinary' AND status='active' FOR UPDATE", input.AccountID, userID).Scan(&lockedAccountID)
   if err != nil { http.Error(w, `{"error":"Обычный счёт не найден"}`, http.StatusBadRequest); return }
   var count int
   if err := tx.QueryRow(r.Context(), "SELECT COUNT(*) FROM account_products WHERE account_id=$1 AND user_id=$2", input.AccountID, userID).Scan(&count); err != nil { http.Error(w, `{"error":"Не удалось проверить лимит продуктов"}`, http.StatusInternalServerError); return }
   if count >= 5 { http.Error(w, `{"error":"В одном счёте может быть не более 5 продуктов"}`, http.StatusConflict); return }
   var item productResponse
   err = tx.QueryRow(r.Context(), "INSERT INTO account_products (user_id,account_id,name,product_type,initial_balance,credit_limit,credit_debt,icon,color) VALUES ($1,$2,$3,$4,$5::numeric,$6::numeric,$7::numeric,$8,$9) RETURNING id,account_id,name,product_type,initial_balance::text,initial_balance::text,credit_limit::text,credit_debt::text,(credit_limit-credit_debt)::text,icon,color,created_at",
    userID,input.AccountID,input.Name,input.Type,input.InitialBalance,input.CreditLimit,input.CreditDebt,input.Icon,input.Color).Scan(
    &item.ID,&item.AccountID,&item.Name,&item.Type,&item.InitialBalance,&item.CurrentBalance,&item.CreditLimit,&item.CreditDebt,&item.AvailableCredit,&item.Icon,&item.Color,&item.CreatedAt)
   if err != nil { http.Error(w, `{"error":"Не удалось создать продукт"}`, http.StatusInternalServerError); return }
   if err := tx.Commit(r.Context()); err != nil { http.Error(w, `{"error":"Не удалось сохранить продукт"}`, http.StatusInternalServerError); return }
   w.WriteHeader(http.StatusCreated)
   _ = json.NewEncoder(w).Encode(item)
  default:
   w.Header().Set("Allow","GET, POST")
   http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
  }
  return
 }

 if r.Method != http.MethodPatch && r.Method != http.MethodDelete {
  w.Header().Set("Allow","PATCH, DELETE")
  http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
  return
 }
 rawID := strings.TrimPrefix(r.URL.Path,"/api/products/")
 id, err := strconv.ParseInt(rawID,10,64)
 if err != nil || id<=0 || strings.Contains(rawID,"/") { http.Error(w, `{"error":"Некорректный идентификатор продукта"}`, http.StatusBadRequest); return }
 if r.Method == http.MethodDelete {
  tx, err := database.Begin(r.Context())
  if err != nil { http.Error(w, `{"error":"Не удалось начать удаление продукта"}`, http.StatusInternalServerError); return }
  defer tx.Rollback(r.Context())
  var accountID int64
  if err := tx.QueryRow(r.Context(), "SELECT account_id FROM account_products WHERE id=$1 AND user_id=$2", id, userID).Scan(&accountID); err != nil {
   http.Error(w, `{"error":"Продукт не найден"}`, http.StatusNotFound); return
  }
  recurringRows, err := tx.Query(r.Context(), "SELECT id FROM recurring_operations WHERE product_id=$1 AND user_id=$2 ORDER BY id FOR UPDATE", id, userID)
  if err != nil { http.Error(w, `{"error":"Не удалось заблокировать регулярные операции продукта"}`, http.StatusInternalServerError); return }
  for recurringRows.Next() {
   var recurringID int64
   if err := recurringRows.Scan(&recurringID); err != nil {
    recurringRows.Close()
    http.Error(w, `{"error":"Не удалось прочитать регулярные операции продукта"}`, http.StatusInternalServerError)
    return
   }
  }
  recurringRows.Close()
  if err := recurringRows.Err(); err != nil { http.Error(w, `{"error":"Не удалось прочитать регулярные операции продукта"}`, http.StatusInternalServerError); return }
  var hasRecurring bool
  if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM recurring_operations WHERE product_id=$1 AND user_id=$2 AND status<>'deleted')", id, userID).Scan(&hasRecurring); err != nil {
   http.Error(w, `{"error":"Не удалось проверить регулярные операции продукта"}`, http.StatusInternalServerError); return
  }
  if hasRecurring {
   http.Error(w, `{"error":"Сначала удалите или переназначьте регулярные операции, использующие этот продукт"}`, http.StatusConflict); return
  }
  var lockedAccountID int64
  if err := tx.QueryRow(r.Context(), "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 FOR UPDATE", accountID, userID).Scan(&lockedAccountID); err != nil {
   http.Error(w, `{"error":"Счёт продукта не найден"}`, http.StatusNotFound); return
  }
  var lockedProductID int64
  if err := tx.QueryRow(r.Context(), "SELECT id FROM account_products WHERE id=$1 AND user_id=$2 FOR UPDATE", id, userID).Scan(&lockedProductID); err != nil {
   http.Error(w, `{"error":"Продукт не найден"}`, http.StatusNotFound); return
  }
  var hasFunds bool
  err = tx.QueryRow(r.Context(), `
   SELECT EXISTS (
    SELECT 1 FROM account_products p WHERE p.id=$1 AND p.user_id=$2 AND (
     p.initial_balance + COALESCE((SELECT SUM(CASE
      WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
      WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
      WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
      WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount - t.bank_fee
      WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
      WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
      ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
     + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0) <> 0
     OR p.credit_debt <> 0
     OR EXISTS (SELECT 1 FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id))
     OR EXISTS (SELECT 1 FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id)
    )
   )
  `,id,userID).Scan(&hasFunds)
  if err != nil { http.Error(w, `{"error":"Не удалось проверить остаток продукта"}`, http.StatusInternalServerError); return }
  if hasFunds { http.Error(w, `{"error":"Нельзя удалить продукт с остатком, задолженностью или историей операций."}`, http.StatusConflict); return }
  tag, err := tx.Exec(r.Context(),"DELETE FROM account_products WHERE id=$1 AND user_id=$2",id,userID)
  if err != nil { http.Error(w, `{"error":"Нельзя удалить продукт, пока с ним связана история операций"}`, http.StatusConflict); return }
  if tag.RowsAffected()==0 { http.Error(w, `{"error":"Продукт не найден"}`, http.StatusNotFound); return }
  if err := tx.Commit(r.Context()); err != nil { http.Error(w, `{"error":"Не удалось завершить удаление продукта"}`, http.StatusInternalServerError); return }
  _ = json.NewEncoder(w).Encode(map[string]bool{"success":true})
  return
 }
 r.Body = http.MaxBytesReader(w,r.Body,16<<10)
 var input productPayload
 if err := json.NewDecoder(r.Body).Decode(&input); err != nil { http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest); return }
 if message := validateProduct(&input); message != "" { http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest); return }
 tx, err := database.Begin(r.Context())
 if err != nil { http.Error(w, `{"error":"Не удалось начать изменение продукта"}`, http.StatusInternalServerError); return }
 defer tx.Rollback(r.Context())
 var accountID int64
 if err := tx.QueryRow(r.Context(),"SELECT account_id FROM account_products WHERE id=$1 AND user_id=$2",id,userID).Scan(&accountID); err != nil {
  http.Error(w, `{"error":"Продукт не найден"}`, http.StatusNotFound); return
 }
 var lockedAccountID int64
 if err := tx.QueryRow(r.Context(),"SELECT id FROM accounts WHERE id=$1 AND user_id=$2 FOR UPDATE",accountID,userID).Scan(&lockedAccountID); err != nil {
  http.Error(w, `{"error":"Счёт продукта не найден"}`, http.StatusNotFound); return
 }
 var existingType string
 if err := tx.QueryRow(r.Context(),"SELECT product_type FROM account_products WHERE id=$1 AND user_id=$2 FOR UPDATE",id,userID).Scan(&existingType); err != nil {
  http.Error(w, `{"error":"Продукт не найден"}`, http.StatusNotFound); return
 }
 if input.Type != existingType {
  http.Error(w, `{"error":"Тип банковского продукта задаётся при создании и не может быть изменён"}`, http.StatusConflict); return
 }
 if existingType == "debit_card" {
  var ledgerDelta string
  err := tx.QueryRow(r.Context(), `
   SELECT (
    COALESCE((SELECT SUM(CASE
     WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
     WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
     WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
     WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
     WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
     WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
     ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
    + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0)
   )::text
   FROM account_products p WHERE p.id=$1 AND p.user_id=$2
  `, id, userID).Scan(&ledgerDelta)
  if err != nil {
   http.Error(w, `{"error":"Не удалось проверить текущий остаток продукта"}`, http.StatusInternalServerError); return
  }
  if !accountBalanceNonNegative(input.InitialBalance, ledgerDelta) {
   http.Error(w, `{"error":"Начальный баланс не может приводить к отрицательному остатку с учётом истории операций"}`, http.StatusConflict); return
  }
 }
 if existingType == "credit_card" {
  var transactionNet string
  err := tx.QueryRow(r.Context(), `
   SELECT COALESCE(SUM(CASE
    WHEN t.operation_type='expense' AND t.product_id=p.id THEN t.amount
    WHEN t.operation_type='income' AND t.product_id=p.id THEN -t.amount
    WHEN t.operation_type='debt_payment' AND t.transfer_product_id=p.id THEN -t.amount
    ELSE 0 END),0)::text
   FROM account_products p
   LEFT JOIN transactions t ON t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)
   WHERE p.id=$1 AND p.user_id=$2
  `, id, userID).Scan(&transactionNet)
  if err != nil {
   http.Error(w, `{"error":"Не удалось проверить текущую задолженность"}`, http.StatusInternalServerError); return
  }
  if !creditDebtWithinLimit(input.CreditDebt, input.CreditLimit, transactionNet) {
   http.Error(w, `{"error":"Новая задолженность с учётом истории операций не может превышать кредитный лимит"}`, http.StatusConflict); return
  }
 }
 var item productResponse
 _, err = tx.Exec(r.Context(),"UPDATE account_products SET name=$3,initial_balance=$4::numeric,credit_limit=$5::numeric,credit_debt=$6::numeric,icon=$7,color=$8,updated_at=NOW() WHERE id=$1 AND user_id=$2",
  id,userID,input.Name,input.InitialBalance,input.CreditLimit,input.CreditDebt,input.Icon,input.Color)
 if err != nil { http.Error(w, `{"error":"Продукт не найден или данные некорректны"}`, http.StatusNotFound); return }
 err = tx.QueryRow(r.Context(), productSelect+" WHERE p.id=$1 AND p.user_id=$2", id, userID).Scan(
  &item.ID,&item.AccountID,&item.Name,&item.Type,&item.InitialBalance,&item.CurrentBalance,&item.CreditLimit,&item.CreditDebt,&item.AvailableCredit,&item.Icon,&item.Color,&item.CreatedAt)
 if err != nil { http.Error(w, `{"error":"Не удалось обновить данные продукта"}`, http.StatusInternalServerError); return }
 if err := tx.Commit(r.Context()); err != nil { http.Error(w, `{"error":"Не удалось сохранить изменения продукта"}`, http.StatusInternalServerError); return }
 _ = json.NewEncoder(w).Encode(item)
}
