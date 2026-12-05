package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type creditProductPayload struct {
	Name           string `json:"name"`
	ProductType    string `json:"productType"`
	BankName       string `json:"bankName"`
	Principal      string `json:"principal"`
	Debt           string `json:"debt"`
	MonthlyPayment string `json:"monthlyPayment"`
	OverdueAmount  string `json:"overdueAmount"`
	PenaltyAmount  string `json:"penaltyAmount"`
	InterestAmount string `json:"interestAmount"`
}
type creditProductResponse struct {
	ID             int64     `json:"id"`
	AccountID      int64     `json:"accountId"`
	DebtID         int64     `json:"debtId"`
	Name           string    `json:"name"`
	ProductType    string    `json:"productType"`
	BankName       string    `json:"bankName"`
	Principal      string    `json:"principal"`
	Debt           string    `json:"debt"`
	MonthlyPayment string    `json:"monthlyPayment"`
	OverdueAmount  string    `json:"overdueAmount"`
	PenaltyAmount  string    `json:"penaltyAmount"`
	InterestAmount string    `json:"interestAmount"`
	PaidAmount     string    `json:"paidAmount"`
	CreatedAt      time.Time `json:"createdAt"`
}

const creditProductSelect = `SELECT cp.id,cp.account_id,cp.debt_id,a.name,cp.product_type,cp.bank_name,cp.principal::text,
 GREATEST(0,d.initial_amount-COALESCE((SELECT SUM(dp.amount) FROM debt_payments dp WHERE dp.debt_id=d.id AND dp.user_id=d.user_id),0))::text,
 cp.monthly_payment::text,cp.overdue_amount::text,cp.penalty_amount::text,cp.interest_amount::text,
 GREATEST(0,cp.principal-GREATEST(0,d.initial_amount-COALESCE((SELECT SUM(dp.amount) FROM debt_payments dp WHERE dp.debt_id=d.id AND dp.user_id=d.user_id),0)))::text,cp.created_at
 FROM credit_products cp JOIN accounts a ON a.id=cp.account_id AND a.user_id=cp.user_id
 JOIN debts d ON d.id=cp.debt_id AND d.user_id=cp.user_id`

func normalizeRussianBankName(value string) string {
	value = strings.ToLower(strings.ReplaceAll(value, "ё", "е"))
	return strings.Map(func(r rune) rune {
		if r >= 'а' && r <= 'я' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, value)
}

var canonicalRussianBanks = []string{
	"СберБанк", "Т-Банк", "ВТБ", "Альфа-Банк", "ПСБ",
	"Газпромбанк", "Россельхозбанк", "Совкомбанк", "Почта Банк",
	"ОТП Банк", "Уралсиб", "Райффайзенбанк", "Ренессанс Банк",
	"OZON Банк", "Яндекс Банк",
}
var russianBankAliases = map[string]string{
	"сбербанк": "СберБанк", "сбербанкроссии": "СберБанк", "sberbank": "СберБанк", "sber": "СберБанк",
	"втб": "ВТБ", "втббанк": "ВТБ", "vtb": "ВТБ",
	"тбанк": "Т-Банк", "тинькофф": "Т-Банк", "тинькоффбанк": "Т-Банк", "tbank": "Т-Банк", "tinkoff": "Т-Банк",
	"альфа": "Альфа-Банк", "альфабанк": "Альфа-Банк", "alfa": "Альфа-Банк", "alfabank": "Альфа-Банк",
	"псб": "ПСБ", "промсвязьбанк": "ПСБ", "промсвязь": "ПСБ", "psb": "ПСБ",
	"газпромбанк": "Газпромбанк", "газпром": "Газпромбанк", "gazprombank": "Газпромбанк",
	"россельхозбанк": "Россельхозбанк", "россельхоз": "Россельхозбанк", "rshb": "Россельхозбанк",
	"совкомбанк": "Совкомбанк", "совком": "Совкомбанк", "sovcombank": "Совкомбанк",
	"почтабанк": "Почта Банк", "почта": "Почта Банк", "postbank": "Почта Банк",
	"отпбанк": "ОТП Банк", "отп": "ОТП Банк", "otpbank": "ОТП Банк",
	"уралсиб": "Уралсиб", "uralsib": "Уралсиб",
	"райффайзенбанк": "Райффайзенбанк", "райффайзен": "Райффайзенбанк", "raiffeisen": "Райффайзенбанк",
	"ренессансбанк": "Ренессанс Банк", "ренессанс": "Ренессанс Банк", "renaissance": "Ренессанс Банк",
	"ozonбанк": "OZON Банк", "ozon": "OZON Банк", "озонбанк": "OZON Банк", "озон": "OZON Банк",
	"яндексбанк": "Яндекс Банк", "яндекс": "Яндекс Банк", "yandexbank": "Яндекс Банк",
}

func canonicalRussianBankName(value string) string {
	return russianBankAliases[normalizeRussianBankName(value)]
}
func isSupportedRussianBank(value string) bool { return canonicalRussianBankName(value) != "" }

func creditProductsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	if r.Method == http.MethodGet {
		rows, err := database.Query(r.Context(), creditProductSelect+" WHERE cp.user_id=$1 AND a.deleted_at IS NULL ORDER BY cp.created_at DESC,cp.id DESC", userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить кредитные продукты"}`, 500)
			return
		}
		defer rows.Close()
		items := make([]creditProductResponse, 0)
		for rows.Next() {
			var x creditProductResponse
			if err := rows.Scan(&x.ID, &x.AccountID, &x.DebtID, &x.Name, &x.ProductType, &x.BankName, &x.Principal, &x.Debt, &x.MonthlyPayment, &x.OverdueAmount, &x.PenaltyAmount, &x.InterestAmount, &x.PaidAmount, &x.CreatedAt); err != nil {
				http.Error(w, `{"error":"Не удалось прочитать кредитные продукты"}`, 500)
				return
			}
			items = append(items, x)
		}
		if rows.Err() != nil {
			http.Error(w, `{"error":"Ошибка чтения кредитных продуктов"}`, 500)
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
	var in creditProductPayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, `{"error":"Некорректные данные"}`, 400)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.ProductType = strings.TrimSpace(in.ProductType)
	in.BankName = canonicalRussianBankName(in.BankName)
	allowed := map[string]bool{"cash_loan": true, "credit_card": true, "refinancing": true, "mortgage": true, "auto_loan": true, "education_loan": true, "pos_installment": true, "secured_real_estate": true, "overdraft": true, "microloan": true}
	if !allowed[in.ProductType] || !isSupportedRussianBank(in.BankName) || len([]rune(in.Name)) > 100 {
		http.Error(w, `{"error":"Выберите банк из списка популярных банков России"}`, 400)
		return
	}
	labels := map[string]string{"cash_loan": "Кредит наличными", "credit_card": "Кредитная карта", "refinancing": "Рефинансирование", "mortgage": "Ипотека", "auto_loan": "Автокредит", "education_loan": "Образовательный кредит", "pos_installment": "POS-кредит / рассрочка", "secured_real_estate": "Кредит под залог недвижимости", "overdraft": "Овердрафт", "microloan": "Микрозайм"}
	displayName := in.Name
	if displayName == "" {
		displayName = labels[in.ProductType]
	}
	if strings.TrimSpace(in.Debt) == "" {
		in.Debt = in.Principal
	}
	amounts := []*string{&in.Principal, &in.Debt, &in.MonthlyPayment, &in.OverdueAmount, &in.PenaltyAmount, &in.InterestAmount}
	for _, v := range amounts {
		*v = strings.TrimSpace(*v)
		if *v == "" {
			*v = "0"
		}
		if !accountAmountPattern.MatchString(*v) || strings.HasPrefix(*v, "-") {
			http.Error(w, `{"error":"Проверьте суммы кредита, задолженности и платежей"}`, 400)
			return
		}
	}
	if strings.Trim(in.Principal, "0.") == "" || strings.Trim(in.Debt, "0.") == "" || strings.Trim(in.MonthlyPayment, "0.") == "" {
		http.Error(w, `{"error":"Сумма кредита, задолженность и ежемесячный платёж должны быть больше нуля"}`, 400)
		return
	}
	tx, err := database.Begin(r.Context())
	if err != nil {
		http.Error(w, `{"error":"Не удалось начать создание кредитного продукта"}`, 500)
		return
	}
	defer tx.Rollback(r.Context())
	var locked int64
	var tier string
	if err := tx.QueryRow(r.Context(), "SELECT id,subscription_tier FROM users WHERE id=$1 FOR UPDATE", userID).Scan(&locked, &tier); err != nil {
		http.Error(w, `{"error":"Пользователь не найден"}`, 401)
		return
	}
	limits := accountLimitsForTier(tier)
	var accountCount int
	if err := tx.QueryRow(r.Context(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1 AND status='active' AND deleted_at IS NULL", userID).Scan(&accountCount); err != nil {
		http.Error(w, `{"error":"Не удалось проверить лимит счетов"}`, 500)
		return
	}
	if accountCount >= limits.Total {
		http.Error(w, `{"error":"Достигнут общий лимит счетов для вашего тарифа"}`, 409)
		return
	}
	var debtID, accountID, productID int64
	if err := tx.QueryRow(r.Context(), `INSERT INTO debts(user_id,name,direction,initial_amount,comment) VALUES($1,$2,'i_owe',$3::numeric,'Кредитный продукт') RETURNING id`, userID, displayName, in.Debt).Scan(&debtID); err != nil {
		http.Error(w, `{"error":"Не удалось создать запись задолженности"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `INSERT INTO accounts(user_id,name,account_type,initial_balance,structure_type,currency,icon,color,bank_name) VALUES($1,$2,'credit',0,'credit','RUB','landmark','#ef4444',$3) RETURNING id`, userID, displayName, in.BankName).Scan(&accountID); err != nil {
		http.Error(w, `{"error":"Не удалось создать кредитный счёт"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `INSERT INTO credit_products(user_id,account_id,debt_id,product_type,bank_name,principal,monthly_payment,overdue_amount,penalty_amount,interest_amount) VALUES($1,$2,$3,$4,$5,$6::numeric,$7::numeric,$8::numeric,$9::numeric,$10::numeric) RETURNING id`, userID, accountID, debtID, in.ProductType, in.BankName, in.Principal, in.MonthlyPayment, in.OverdueAmount, in.PenaltyAmount, in.InterestAmount).Scan(&productID); err != nil {
		http.Error(w, `{"error":"Не удалось сохранить параметры кредитного продукта"}`, 500)
		return
	}
	if in.ProductType == "cash_loan" {
		if _, err := tx.Exec(r.Context(), "INSERT INTO cash_wallets(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING", userID); err != nil {
			http.Error(w, `{"error":"Не удалось открыть кошелёк наличных"}`, 500)
			return
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key) VALUES($1,$2,'withdrawal',$3::numeric,CURRENT_DATE,'Получение кредита наличными',$4)`, userID, accountID, in.Principal, "credit-disbursement:"+time.Now().UTC().Format("20060102150405.000000")); err != nil {
			http.Error(w, `{"error":"Не удалось зачислить кредитные средства в наличные"}`, 500)
			return
		}
	}
	var out creditProductResponse
	err = tx.QueryRow(r.Context(), creditProductSelect+" WHERE cp.id=$1 AND cp.user_id=$2", productID, userID).Scan(&out.ID, &out.AccountID, &out.DebtID, &out.Name, &out.ProductType, &out.BankName, &out.Principal, &out.Debt, &out.MonthlyPayment, &out.OverdueAmount, &out.PenaltyAmount, &out.InterestAmount, &out.PaidAmount, &out.CreatedAt)
	if err != nil {
		http.Error(w, `{"error":"Не удалось прочитать созданный кредитный продукт"}`, 500)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, `{"error":"Не удалось завершить создание кредитного продукта"}`, 500)
		return
	}
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(out)
}
