package main

import (
 "encoding/json"
 "net/http"
 "regexp"
 "strings"
 "time"

 "github.com/jackc/pgx/v5/pgtype"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgxpool"
)

type foreignCashPayload struct {
 Type string `json:"type"`
 Currency string `json:"currency"`
 AccountID int64 `json:"accountId"`
 Amount string `json:"amount"`
 Date string `json:"date"`
 Title string `json:"title"`
 IdempotencyKey string `json:"idempotencyKey"`
}
type foreignCashMovement struct {
 ID int64 `json:"id"`
 Type string `json:"type"`
 Currency string `json:"currency"`
 AccountID *int64 `json:"accountId,omitempty"`
 Amount string `json:"amount"`
 Date string `json:"date"`
 Title string `json:"title"`
 CreatedAt time.Time `json:"createdAt"`
}
var foreignCashAmountPattern=regexp.MustCompile(`^(?:0|[1-9][0-9]{0,17})(?:\.[0-9]{1,2})?$`)

func foreignCashHandler(w http.ResponseWriter,r *http.Request,database *pgxpool.Pool) {
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Cache-Control","no-store")
 userID,err:=authenticatedUserID(r,database)
 if err!=nil {http.Error(w,`{"error":"Пользователь не авторизован"}`,401);return}
 if r.Method==http.MethodGet {
  rows,err:=database.Query(r.Context(),`SELECT cw.currency,(cw.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text FROM cash_wallet_currency_wallets cw LEFT JOIN cash_wallet_movements m ON m.user_id=cw.user_id AND m.currency=cw.currency WHERE cw.user_id=$1 GROUP BY cw.user_id,cw.currency,cw.initial_balance ORDER BY cw.currency`,userID)
  if err!=nil {http.Error(w,`{"error":"Не удалось загрузить валютные наличные"}`,500);return}
  balances:=map[string]string{"USD":"0","EUR":"0","JPY":"0","CNY":"0"}
  for rows.Next(){var code,value string;if err:=rows.Scan(&code,&value);err!=nil{rows.Close();http.Error(w,`{"error":"Не удалось прочитать валютные наличные"}`,500);return};balances[code]=value}
  if rows.Err()!=nil{rows.Close();http.Error(w,`{"error":"Ошибка чтения валютных наличных"}`,500);return};rows.Close()
  movements,err:=database.Query(r.Context(),`SELECT id,movement_type,currency,account_id,amount::text,operation_date,title,created_at FROM cash_wallet_movements WHERE user_id=$1 AND currency<>'RUB' ORDER BY operation_date DESC,id DESC`,userID)
  if err!=nil{http.Error(w,`{"error":"Не удалось загрузить историю валютных наличных"}`,500);return}
  defer movements.Close()
  items:=make([]foreignCashMovement,0)
  for movements.Next(){var x foreignCashMovement;var accountID pgtype.Int8;var date time.Time;if err:=movements.Scan(&x.ID,&x.Type,&x.Currency,&accountID,&x.Amount,&date,&x.Title,&x.CreatedAt);err!=nil{http.Error(w,`{"error":"Не удалось прочитать историю валютных наличных"}`,500);return};if accountID.Valid{v:=accountID.Int64;x.AccountID=&v};x.Date=date.Format("2006-01-02");items=append(items,x)}
  if movements.Err()!=nil{http.Error(w,`{"error":"Ошибка чтения истории валютных наличных"}`,500);return}
  _=json.NewEncoder(w).Encode(map[string]any{"balances":balances,"movements":items});return
 }
 if r.Method!=http.MethodPost{w.Header().Set("Allow","GET, POST");http.Error(w,`{"error":"Метод не поддерживается"}`,405);return}
 r.Body=http.MaxBytesReader(w,r.Body,16<<10)
 var in foreignCashPayload
 if err:=json.NewDecoder(r.Body).Decode(&in);err!=nil{http.Error(w,`{"error":"Некорректные данные"}`,400);return}
 in.Type=strings.TrimSpace(in.Type);in.Currency=strings.ToUpper(strings.TrimSpace(in.Currency));in.Amount=strings.TrimSpace(in.Amount);in.Title=strings.TrimSpace(in.Title);in.IdempotencyKey=strings.TrimSpace(in.IdempotencyKey)
 if (in.Type!="withdrawal"&&in.Type!="deposit")||(in.Currency!="USD"&&in.Currency!="EUR"&&in.Currency!="JPY"&&in.Currency!="CNY")||in.AccountID<=0||!foreignCashAmountPattern.MatchString(in.Amount)||strings.Trim(in.Amount,"0.")==""||in.Title==""||len([]rune(in.Title))>160||in.IdempotencyKey==""||len(in.IdempotencyKey)>100||(in.Currency=="JPY"&&strings.Contains(in.Amount,".")){http.Error(w,`{"error":"Проверьте валюту, сумму, счёт и название операции"}`,400);return}
 date,err:=time.Parse("2006-01-02",in.Date);if err!=nil{http.Error(w,`{"error":"Укажите корректную дату"}`,400);return}
 tx,err:=database.Begin(r.Context());if err!=nil{http.Error(w,`{"error":"Не удалось начать движение валютных наличных"}`,500);return};defer tx.Rollback(r.Context())
 var accountCurrency,structure string
 if err:=tx.QueryRow(r.Context(),`SELECT currency,structure_type FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE`,in.AccountID,userID).Scan(&accountCurrency,&structure);err!=nil||structure!="foreign"||accountCurrency!=in.Currency{http.Error(w,`{"error":"Выберите активный иностранный счёт в той же валюте"}`,400);return}
 if _,err:=tx.Exec(r.Context(),`INSERT INTO cash_wallet_currency_wallets(user_id,currency) VALUES($1,$2) ON CONFLICT(user_id,currency) DO NOTHING`,userID,in.Currency);err!=nil{http.Error(w,`{"error":"Не удалось открыть валютный кошелёк"}`,500);return}
 var walletLock int64
 if err:=tx.QueryRow(r.Context(),`SELECT user_id FROM cash_wallet_currency_wallets WHERE user_id=$1 AND currency=$2 FOR UPDATE`,userID,in.Currency).Scan(&walletLock);err!=nil{http.Error(w,`{"error":"Не удалось заблокировать валютный кошелёк"}`,500);return}
 var existing foreignCashMovement
 var existingAccount pgtype.Int8
 var existingDate time.Time
 err=tx.QueryRow(r.Context(),`SELECT id,movement_type,currency,account_id,amount::text,operation_date,title,created_at FROM cash_wallet_movements WHERE user_id=$1 AND idempotency_key=$2`,userID,in.IdempotencyKey).Scan(&existing.ID,&existing.Type,&existing.Currency,&existingAccount,&existing.Amount,&existingDate,&existing.Title,&existing.CreatedAt)
 if err==nil {
  var same bool
  if e:=tx.QueryRow(r.Context(),`SELECT account_id=$3 AND movement_type=$4 AND currency=$5 AND amount=$6::numeric AND operation_date=$7::date AND title=$8 FROM cash_wallet_movements WHERE user_id=$1 AND idempotency_key=$2`,userID,in.IdempotencyKey,in.AccountID,in.Type,in.Currency,in.Amount,date,in.Title).Scan(&same);e!=nil||!same{http.Error(w,`{"error":"Ключ идемпотентности уже использован для другого движения"}`,409);return}
  if existingAccount.Valid{v:=existingAccount.Int64;existing.AccountID=&v};existing.Date=existingDate.Format("2006-01-02")
  if err:=tx.Commit(r.Context());err!=nil{http.Error(w,`{"error":"Не удалось завершить повтор движения"}`,500);return};_=json.NewEncoder(w).Encode(existing);return
 }
 if err!=pgxNoRows(){http.Error(w,`{"error":"Не удалось проверить повтор движения"}`,500);return}
 var walletBalance string
 if err:=tx.QueryRow(r.Context(),`SELECT (cw.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text FROM cash_wallet_currency_wallets cw LEFT JOIN cash_wallet_movements m ON m.user_id=cw.user_id AND m.currency=cw.currency WHERE cw.user_id=$1 AND cw.currency=$2 GROUP BY cw.user_id,cw.currency,cw.initial_balance`,userID,in.Currency).Scan(&walletBalance);err!=nil{http.Error(w,`{"error":"Не удалось рассчитать валютные наличные"}`,500);return}
 var accountBalance string
 if err:=tx.QueryRow(r.Context(),`SELECT (a.initial_balance+COALESCE((SELECT SUM(CASE WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)+COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0))::text FROM accounts a WHERE a.id=$1 AND a.user_id=$2`,in.AccountID,userID).Scan(&accountBalance);err!=nil{http.Error(w,`{"error":"Не удалось проверить баланс иностранного счёта"}`,500);return}
 var enough bool
 checkValue:=walletBalance;if in.Type=="withdrawal"{checkValue=accountBalance}
 if err:=tx.QueryRow(r.Context(),"SELECT $1::numeric >= $2::numeric",checkValue,in.Amount).Scan(&enough);err!=nil||!enough{http.Error(w,`{"error":"Недостаточно средств для движения наличных"}`,409);return}
 var x foreignCashMovement
 var accountID pgtype.Int8
 err=tx.QueryRow(r.Context(),`INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key,currency) VALUES($1,$2,$3,$4::numeric,$5,$6,$7,$8) RETURNING id,movement_type,currency,account_id,amount::text,operation_date,title,created_at`,userID,in.AccountID,in.Type,in.Amount,date,in.Title,in.IdempotencyKey,in.Currency).Scan(&x.ID,&x.Type,&x.Currency,&accountID,&x.Amount,&date,&x.Title,&x.CreatedAt)
 if err!=nil{http.Error(w,`{"error":"Не удалось сохранить движение валютных наличных"}`,409);return}
 if accountID.Valid{v:=accountID.Int64;x.AccountID=&v};x.Date=date.Format("2006-01-02")
 if err:=tx.Commit(r.Context());err!=nil{http.Error(w,`{"error":"Не удалось завершить движение валютных наличных"}`,500);return}
 w.WriteHeader(201);_=json.NewEncoder(w).Encode(x)
}

func pgxNoRows() error { return pgx.ErrNoRows }
