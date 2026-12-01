package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func assertExchangeDecimal(t *testing.T, got, want string) {
	t.Helper()
	gotRat, ok := new(big.Rat).SetString(got)
	if !ok {
		t.Fatalf("invalid decimal returned: %q", got)
	}
	wantRat, ok := new(big.Rat).SetString(want)
	if !ok {
		t.Fatalf("invalid expected decimal: %q", want)
	}
	if gotRat.Cmp(wantRat) != 0 {
		t.Fatalf("decimal = %s, want %s", got, want)
	}
}

func exchangeIntegrationRequest(t *testing.T, database *pgxpool.Pool, token, method, path string, input *transactionPayload) *httptest.ResponseRecorder {
	t.Helper()
	var body *bytes.Reader
	if input == nil {
		body = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, body)
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	transactionsHandler(response, request, database)
	return response
}

func exchangeIntegrationBalances(t *testing.T, database *pgxpool.Pool, token string, rubAccountID, rubProductID, usdAccountID int64) (string, string, string) {
	t.Helper()
	accountRequest := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	accountRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	accountRecorder := httptest.NewRecorder()
	accountsHandler(accountRecorder, accountRequest, database)
	if accountRecorder.Code != http.StatusOK {
		t.Fatalf("GET /api/accounts: status %d, body %s", accountRecorder.Code, accountRecorder.Body.String())
	}
	var accounts []accountResponse
	if err := json.Unmarshal(accountRecorder.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	var rubBalance, usdBalance string
	for _, account := range accounts {
		switch account.ID {
		case rubAccountID:
			rubBalance = account.CurrentBalance
		case usdAccountID:
			usdBalance = account.CurrentBalance
		}
	}
	productRequest := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/products?accountId=%d", rubAccountID), nil)
	productRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	productResponseRecorder := httptest.NewRecorder()
	productsHandler(productResponseRecorder, productRequest, database)
	if productResponseRecorder.Code != http.StatusOK {
		t.Fatalf("GET /api/products: status %d, body %s", productResponseRecorder.Code, productResponseRecorder.Body.String())
	}
	var products []productResponse
	if err := json.Unmarshal(productResponseRecorder.Body.Bytes(), &products); err != nil {
		t.Fatal(err)
	}
	var rubProductBalance string
	for _, product := range products {
		if product.ID == rubProductID {
			rubProductBalance = product.CurrentBalance
		}
	}
	if rubBalance == "" || usdBalance == "" || rubProductBalance == "" {
		t.Fatalf("missing balances: RUB account=%q RUB product=%q USD account=%q", rubBalance, rubProductBalance, usdBalance)
	}
	return rubBalance, rubProductBalance, usdBalance
}


func cashIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, input cashMovementPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil { t.Fatal(err) }
	request := httptest.NewRequest(http.MethodPost, "/api/cash-wallet", bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	cashWalletHandler(response, request, database)
	return response
}

func debtPaymentIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, debtID int64, input debtPaymentPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/debts/%d/payments", debtID), bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	debtItemHandler(response, request, database)
	return response
}

func goalEntryIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, goalID int64, input goalEntryPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/goals/%d/entries", goalID), bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	goalsHandler(response, request, database)
	return response
}

func recurringIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, input recurringPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/recurring", bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	recurringHandler(response, request, database)
	return response
}

func familyGoalEntryIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, userID, goalID int64, input familyGoalEntryPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/family/goals/%d/entries", goalID), bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	familyGoalsHandler(response, request, database, userID)
	return response
}

func recurringOccurrenceActionIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, occurrenceID int64, action string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/recurring/occurrences/%d/%s", occurrenceID, action), nil)
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	recurringHandler(response, request, database)
	return response
}

func accountIntegrationRequest(t *testing.T, database *pgxpool.Pool, token string, method, path string, input accountPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	accountsHandler(response, request, database)
	return response
}

func TestExchangeAPIIntegration(t *testing.T) {
	if os.Getenv("FLUXORA_INTEGRATION_TESTS") != "1" {
		t.Skip("set FLUXORA_INTEGRATION_TESTS=1 after applying database migrations")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required for exchange integration tests")
	}
	database, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	rateValue := "80,00"
	cbrServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<ValCurs Date="%s">
			<Valute><CharCode>USD</CharCode><Nominal>1</Nominal><Value>%s</Value></Valute>
			<Valute><CharCode>EUR</CharCode><Nominal>1</Nominal><Value>100,00</Value></Valute>
			<Valute><CharCode>JPY</CharCode><Nominal>100</Nominal><Value>50,00</Value></Valute>
			<Valute><CharCode>CNY</CharCode><Nominal>1</Nominal><Value>11,00</Value></Valute>
		</ValCurs>`, time.Now().Format("02.01.2006"), rateValue)
	}))
	defer cbrServer.Close()
	previousCBRURL := cbrDailyRatesURL
	cbrDailyRatesURL = cbrServer.URL
	defer func() { cbrDailyRatesURL = previousCBRURL }()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	registerForIdentityTest := func(input RegisterRequest) *httptest.ResponseRecorder {
		payload, err := json.Marshal(input)
		if err != nil { t.Fatal(err) }
		request := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(payload))
		response := httptest.NewRecorder()
		registerHandler(response, request, database)
		return response
	}
	identityUser := RegisterRequest{
		FirstName: "Case", LastName: "Check",
		Username: "caseuser" + suffix, Email: "caseuser" + suffix + "@example.com",
		Password: "FluxoraStrong123!",
	}
	if response := registerForIdentityTest(identityUser); response.Code != http.StatusCreated {
		t.Fatalf("register identity test user: status %d, body %s", response.Code, response.Body.String())
	}
	caseVariant := identityUser
	caseVariant.Username = strings.ToUpper(identityUser.Username)
	caseVariant.Email = "another-" + suffix + "@example.com"
	if response := registerForIdentityTest(caseVariant); response.Code != http.StatusConflict {
		t.Fatalf("case-insensitive username duplicate: status %d, body %s", response.Code, response.Body.String())
	}
	emailVariant := identityUser
	emailVariant.Username = "another-" + suffix
	emailVariant.Email = strings.ToUpper(identityUser.Email)
	if response := registerForIdentityTest(emailVariant); response.Code != http.StatusConflict {
		t.Fatalf("case-insensitive email duplicate: status %d, body %s", response.Code, response.Body.String())
	}

	var identityUserID int64
	if err := database.QueryRow(context.Background(), "SELECT id FROM users WHERE LOWER(username)=LOWER($1)", identityUser.Username).Scan(&identityUserID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", identityUserID)
	}()
	targetIdentity := RegisterRequest{
		FirstName: "Target", LastName: "Identity",
		Username: "targetuser" + suffix, Email: "targetemail" + suffix + "@example.com",
		Password: "FluxoraStrong123!",
	}
	if response := registerForIdentityTest(targetIdentity); response.Code != http.StatusCreated {
		t.Fatalf("register target identity user: status %d, body %s", response.Code, response.Body.String())
	}
	var targetUserID int64
	if err := database.QueryRow(context.Background(), "SELECT id FROM users WHERE LOWER(username)=LOWER($1)", targetIdentity.Username).Scan(&targetUserID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", targetUserID)
	}()
	identityToken := "identity-integration-token-" + suffix
	identityTokenHash := sha256.Sum256([]byte(identityToken))
	if _, err := database.Exec(context.Background(), "INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)", identityUserID, hex.EncodeToString(identityTokenHash[:]), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	profilePayload := []byte(fmt.Sprintf(`{"username":%q}`, targetIdentity.Email))
	profileRequest := httptest.NewRequest(http.MethodPatch, "/api/profile", bytes.NewReader(profilePayload))
	profileRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: identityToken})
	profileResponse := httptest.NewRecorder()
	profileHandler(profileResponse, profileRequest, database)
	if profileResponse.Code != http.StatusConflict {
		t.Fatalf("username must not collide with another user's email: status %d, body %s", profileResponse.Code, profileResponse.Body.String())
	}

	pendingEmailToken := "pending-email-token-" + suffix
	pendingEmailHash := sha256.Sum256([]byte(pendingEmailToken))
	if _, err := database.Exec(context.Background(), `
		INSERT INTO email_change_requests(user_id,new_email,token_hash,expires_at)
		VALUES($1,$2,$3,NOW()+INTERVAL '30 minutes')
	`, identityUserID, targetIdentity.Username, hex.EncodeToString(pendingEmailHash[:])); err != nil {
		t.Fatal(err)
	}
	confirmRequest := httptest.NewRequest(http.MethodPost, "/api/account/email/confirm", bytes.NewBufferString(fmt.Sprintf(`{"token":%q}`, pendingEmailToken)))
	confirmRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: identityToken})
	confirmResponse := httptest.NewRecorder()
	emailChangeHandler(confirmResponse, confirmRequest, database)
	if confirmResponse.Code != http.StatusConflict {
		t.Fatalf("email must not collide with another user's username: status %d, body %s", confirmResponse.Code, confirmResponse.Body.String())
	}
	var userID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('Exchange','Integration',$1,$2,'test-hash') RETURNING id
	`, "exchange_test_"+suffix, "exchange_test_"+suffix+"@example.test").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", userID)
	}()

	token := "exchange-integration-token-" + suffix
	tokenHash := sha256.Sum256([]byte(token))
	if _, err := database.Exec(context.Background(), "INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)", userID, hex.EncodeToString(tokenHash[:]), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	var archivedAccountID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,status)
		VALUES($1,'Archived test account','savings',1000,'RUB','savings','archived') RETURNING id
	`, userID).Scan(&archivedAccountID); err != nil {
		t.Fatal(err)
	}
	archivedIncome := transactionPayload{
		Title: "Income to archived account", Type: "income", Amount: "100",
		Category: "Salary", Date: time.Now().Format("2006-01-02"),
		AccountID: archivedAccountID, IdempotencyKey: "archived-income-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &archivedIncome); response.Code != http.StatusBadRequest {
		t.Fatalf("income to archived account: status %d, body %s", response.Code, response.Body.String())
	}

	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,'Archived historical income','income',100,'Salary','2000-01-01',$3)
	`, userID, archivedAccountID, "archived-history-"+suffix); err != nil {
		t.Fatal(err)
	}
	analyticsRequest := httptest.NewRequest(http.MethodGet, "/api/analytics?period=custom&from=2000-01-01&to=2000-01-01&currency=RUB", nil)
	analyticsRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	analyticsRecorder := httptest.NewRecorder()
	analyticsHandler(analyticsRecorder, analyticsRequest, database)
	if analyticsRecorder.Code != http.StatusOK {
		t.Fatalf("analytics for archived account history: status %d, body %s", analyticsRecorder.Code, analyticsRecorder.Body.String())
	}
	var archivedAnalytics analyticsResponse
	if err := json.Unmarshal(analyticsRecorder.Body.Bytes(), &archivedAnalytics); err != nil {
		t.Fatal(err)
	}
	if len(archivedAnalytics.BalanceTrend) != 1 {
		t.Fatalf("archived account balance trend points = %d, want 1", len(archivedAnalytics.BalanceTrend))
	}
	assertExchangeDecimal(t, archivedAnalytics.BalanceTrend[0].Balance, "0")

	var rubAccountID, usdAccountID, jpyAccountID, rubProductID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'RUB test account','bank',0,'RUB','ordinary') RETURNING id
	`, userID).Scan(&rubAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'RUB debit','debit_card',100000) RETURNING id
	`, userID, rubAccountID).Scan(&rubProductID); err != nil {
		t.Fatal(err)
	}

	// Debt tracker payments must use a real debit product and obey its balance.
	var debtAccountID, debtProductID, secondDebtProductID, debtID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'Debt payment account','bank',0,'RUB','ordinary') RETURNING id
	`, userID).Scan(&debtAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'Debt debit','debit_card',100) RETURNING id
	`, userID, debtAccountID).Scan(&debtProductID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'Second debt debit','debit_card',100) RETURNING id
	`, userID, debtAccountID).Scan(&secondDebtProductID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO debts(user_id,name,direction,initial_amount)
		VALUES($1,'Debt payment integration','i_owe',200) RETURNING id
	`, userID).Scan(&debtID); err != nil {
		t.Fatal(err)
	}
	overdraftPayment := debtPaymentPayload{
		Amount: "101", AccountID: debtAccountID, ProductID: debtProductID,
		Date: time.Now().Format("2006-01-02"), IdempotencyKey: "debt-overdraft-" + suffix,
	}
	if response := debtPaymentIntegrationRequest(t, database, token, debtID, overdraftPayment); response.Code != http.StatusConflict {
		t.Fatalf("debt payment overdraft: status %d, body %s", response.Code, response.Body.String())
	}
	validDebtPayment := overdraftPayment
	validDebtPayment.Amount = "50"
	validDebtPayment.IdempotencyKey = "debt-valid-" + suffix
	validPaymentResponse := debtPaymentIntegrationRequest(t, database, token, debtID, validDebtPayment)
	if validPaymentResponse.Code != http.StatusCreated {
		t.Fatalf("valid debt payment: status %d, body %s", validPaymentResponse.Code, validPaymentResponse.Body.String())
	}
	debitProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, debtProductID))
	if err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, debitProduct.CurrentBalance, "50")
	negativeProductEdit := productPayload{
		AccountID: debtAccountID, Name: "Debt debit", Type: "debit_card",
		InitialBalance: "40", CreditLimit: "0", CreditDebt: "0",
	}
	negativeProductBody, err := json.Marshal(negativeProductEdit)
	if err != nil {
		t.Fatal(err)
	}
	negativeProductRequest := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/products/%d", debtProductID), bytes.NewReader(negativeProductBody))
	negativeProductRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	negativeProductResponse := httptest.NewRecorder()
	productsHandler(negativeProductResponse, negativeProductRequest, database)
	if negativeProductResponse.Code != http.StatusConflict {
		t.Fatalf("debit product edit causing overdraft: status %d, body %s", negativeProductResponse.Code, negativeProductResponse.Body.String())
	}
	debitProduct, err = scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, debtProductID))
	if err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, debitProduct.CurrentBalance, "50")
	if response := debtPaymentIntegrationRequest(t, database, token, debtID, validDebtPayment); response.Code != http.StatusOK {
		t.Fatalf("idempotent debt payment retry: status %d, body %s", response.Code, response.Body.String())
	}
	conflictingDebtRetry := validDebtPayment
	conflictingDebtRetry.ProductID = secondDebtProductID
	if response := debtPaymentIntegrationRequest(t, database, token, debtID, conflictingDebtRetry); response.Code != http.StatusConflict {
		t.Fatalf("debt payment key reused for another product: status %d, body %s", response.Code, response.Body.String())
	}
	archivedDebtPayment := validDebtPayment
	archivedDebtPayment.AccountID = archivedAccountID
	archivedDebtPayment.ProductID = 0
	archivedDebtPayment.IdempotencyKey = "debt-archived-" + suffix
	if response := debtPaymentIntegrationRequest(t, database, token, debtID, archivedDebtPayment); response.Code != http.StatusBadRequest {
		t.Fatalf("debt payment to archived account: status %d, body %s", response.Code, response.Body.String())
	}

	var goalID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO goals(user_id,title,target_amount,starting_amount,priority,status)
		VALUES($1,'Goal entry integration',1000,0,'medium','active') RETURNING id
	`, userID).Scan(&goalID); err != nil {
		t.Fatal(err)
	}
	overdraftGoalEntry := goalEntryPayload{
		Type: "contribution", Amount: "101", AccountID: debtAccountID,
		ProductID: secondDebtProductID, IdempotencyKey: "goal-overdraft-" + suffix,
	}
	if response := goalEntryIntegrationRequest(t, database, token, goalID, overdraftGoalEntry); response.Code != http.StatusConflict {
		t.Fatalf("goal contribution overdraft: status %d, body %s", response.Code, response.Body.String())
	}
	validGoalEntry := overdraftGoalEntry
	validGoalEntry.Amount = "25"
	validGoalEntry.IdempotencyKey = "goal-valid-" + suffix
	if response := goalEntryIntegrationRequest(t, database, token, goalID, validGoalEntry); response.Code != http.StatusCreated {
		t.Fatalf("valid goal contribution: status %d, body %s", response.Code, response.Body.String())
	}
	goalDebitProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, secondDebtProductID))
	if err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, goalDebitProduct.CurrentBalance, "75")
	if response := goalEntryIntegrationRequest(t, database, token, goalID, validGoalEntry); response.Code != http.StatusOK {
		t.Fatalf("idempotent goal contribution retry: status %d, body %s", response.Code, response.Body.String())
	}
	conflictingGoalRetry := validGoalEntry
	conflictingGoalRetry.ProductID = debtProductID
	if response := goalEntryIntegrationRequest(t, database, token, goalID, conflictingGoalRetry); response.Code != http.StatusConflict {
		t.Fatalf("goal entry key reused for another product: status %d, body %s", response.Code, response.Body.String())
	}
	archivedGoalEntry := validGoalEntry
	archivedGoalEntry.AccountID = archivedAccountID
	archivedGoalEntry.ProductID = 0
	archivedGoalEntry.IdempotencyKey = "goal-archived-" + suffix
	if response := goalEntryIntegrationRequest(t, database, token, goalID, archivedGoalEntry); response.Code != http.StatusBadRequest {
		t.Fatalf("goal contribution to archived account: status %d, body %s", response.Code, response.Body.String())
	}

	var familyID, familyGoalID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO families(name,owner_id) VALUES('Family goal integration',$1) RETURNING id
	`, userID).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO family_members(family_id,user_id,role) VALUES($1,$2,'owner')
	`, familyID, userID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO family_goals(family_id,created_by,title,target_amount,starting_amount,priority,status)
		VALUES($1,$2,'Family goal payment integration',1000,0,'medium','active') RETURNING id
	`, familyID, userID).Scan(&familyGoalID); err != nil {
		t.Fatal(err)
	}
	overdraftFamilyEntry := familyGoalEntryPayload{
		Amount: "100", EntryType: "contribution", AccountID: debtAccountID,
		ProductID: debtProductID, IdempotencyKey: "family-overdraft-" + suffix,
	}
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, overdraftFamilyEntry); response.Code != http.StatusConflict {
		t.Fatalf("family goal contribution overdraft: status %d, body %s", response.Code, response.Body.String())
	}
	validFamilyEntry := overdraftFamilyEntry
	validFamilyEntry.Amount = "25"
	validFamilyEntry.IdempotencyKey = "family-valid-" + suffix
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, validFamilyEntry); response.Code != http.StatusCreated {
		t.Fatalf("valid family goal contribution: status %d, body %s", response.Code, response.Body.String())
	}
	familyDebitProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, debtProductID))
	if err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, familyDebitProduct.CurrentBalance, "25")
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, validFamilyEntry); response.Code != http.StatusOK {
		t.Fatalf("idempotent family goal retry: status %d, body %s", response.Code, response.Body.String())
	}
	conflictingFamilyRetry := validFamilyEntry
	conflictingFamilyRetry.ProductID = secondDebtProductID
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, conflictingFamilyRetry); response.Code != http.StatusConflict {
		t.Fatalf("family goal key reused for another product: status %d, body %s", response.Code, response.Body.String())
	}
	archivedFamilyEntry := validFamilyEntry
	archivedFamilyEntry.AccountID = archivedAccountID
	archivedFamilyEntry.ProductID = 0
	archivedFamilyEntry.IdempotencyKey = "family-archived-" + suffix
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, archivedFamilyEntry); response.Code != http.StatusBadRequest {
		t.Fatalf("family goal contribution to archived account: status %d, body %s", response.Code, response.Body.String())
	}
	recurringDate := time.Now().UTC().Format("2006-01-02")
	recurring := recurringPayload{
		Title: "Recurring debit test", Type: "expense", Amount: "25",
		Category: "Regular", AccountID: debtAccountID, ProductID: secondDebtProductID,
		Frequency: "daily", NextDate: recurringDate, Status: "active",
	}
	recurringResponseRecorder := recurringIntegrationRequest(t, database, token, recurring)
	if recurringResponseRecorder.Code != http.StatusCreated {
		t.Fatalf("create recurring debit operation: status %d, body %s", recurringResponseRecorder.Code, recurringResponseRecorder.Body.String())
	}
	var recurringItem recurringResponse
	if err := json.Unmarshal(recurringResponseRecorder.Body.Bytes(), &recurringItem); err != nil {
		t.Fatal(err)
	}
	processOneRecurring(context.Background(), database, recurringItem.ID, time.Now().UTC().Truncate(24*time.Hour))

	var recurringTransactionID int64
	if err := database.QueryRow(context.Background(), "SELECT transaction_id FROM recurring_occurrences WHERE recurring_id=$1 AND status='confirmed' AND transaction_id IS NOT NULL ORDER BY occurrence_date DESC LIMIT 1", recurringItem.ID).Scan(&recurringTransactionID); err != nil {
		t.Fatal(err)
	}
	deleteRecurringTransactionRequest := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/transactions/%d", recurringTransactionID), nil)
	deleteRecurringTransactionRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	deleteRecurringTransactionResponse := httptest.NewRecorder()
	transactionItemHandler(deleteRecurringTransactionResponse, deleteRecurringTransactionRequest, database)
	if deleteRecurringTransactionResponse.Code != http.StatusOK {
		t.Fatalf("delete recurring transaction: status %d, body %s", deleteRecurringTransactionResponse.Code, deleteRecurringTransactionResponse.Body.String())
	}
	var skippedOccurrence bool
	if err := database.QueryRow(context.Background(), "SELECT status='skipped' AND transaction_id IS NULL FROM recurring_occurrences WHERE recurring_id=$1 ORDER BY occurrence_date DESC LIMIT 1", recurringItem.ID).Scan(&skippedOccurrence); err != nil {
		t.Fatal(err)
	}
	if !skippedOccurrence {
		t.Fatal("deleting a recurring transaction did not mark its occurrence skipped")
	}
	recurringProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, secondDebtProductID))
	if err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, recurringProduct.CurrentBalance, "75")
	overdraftRecurring := recurring
	overdraftRecurring.Title = "Recurring overdraft test"
	overdraftRecurring.Amount = "150"
	overdraftRecurring.NextDate = recurringDate
	overdraftRecurringResponse := recurringIntegrationRequest(t, database, token, overdraftRecurring)
	if overdraftRecurringResponse.Code != http.StatusCreated {
		t.Fatalf("create overdraft recurring schedule: status %d, body %s", overdraftRecurringResponse.Code, overdraftRecurringResponse.Body.String())
	}
	var overdraftRecurringItem recurringResponse
	if err := json.Unmarshal(overdraftRecurringResponse.Body.Bytes(), &overdraftRecurringItem); err != nil {
		t.Fatal(err)
	}
	processOneRecurring(context.Background(), database, overdraftRecurringItem.ID, time.Now().UTC().Truncate(24*time.Hour))
	var recurringStatus string
	if err := database.QueryRow(context.Background(), "SELECT status FROM recurring_operations WHERE id=$1", overdraftRecurringItem.ID).Scan(&recurringStatus); err != nil {
		t.Fatal(err)
	}
	if recurringStatus != "paused" {
		t.Fatalf("overdraft recurring status = %q, want paused", recurringStatus)
	}
	var pendingOccurrence bool
	if err := database.QueryRow(context.Background(), "SELECT EXISTS(SELECT 1 FROM recurring_occurrences WHERE recurring_id=$1 AND status='pending')", overdraftRecurringItem.ID).Scan(&pendingOccurrence); err != nil {
		t.Fatal(err)
	}
	if !pendingOccurrence {
		t.Fatal("overdraft recurring operation did not preserve a pending occurrence")
	}

	var pendingOccurrenceID int64
	if err := database.QueryRow(context.Background(), "SELECT id FROM recurring_occurrences WHERE recurring_id=$1 AND status='pending'", overdraftRecurringItem.ID).Scan(&pendingOccurrenceID); err != nil {
		t.Fatal(err)
	}
	// Refill the debit product, confirm the pending date, then let the scheduler
	// revisit it. Both paths must resolve to one idempotent transaction.
	refilledProduct := productPayload{
		AccountID: debtAccountID, Name: "Second debt debit", Type: "debit_card",
		InitialBalance: "200", CreditLimit: "0", CreditDebt: "0",
	}
	refilledBody, err := json.Marshal(refilledProduct)
	if err != nil {
		t.Fatal(err)
	}
	refillRequest := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/products/%d", secondDebtProductID), bytes.NewReader(refilledBody))
	refillRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	refillResponse := httptest.NewRecorder()
	productsHandler(refillResponse, refillRequest, database)
	if refillResponse.Code != http.StatusOK {
		t.Fatalf("refill recurring debit product: status %d, body %s", refillResponse.Code, refillResponse.Body.String())
	}
	if response := recurringOccurrenceActionIntegrationRequest(t, database, token, pendingOccurrenceID, "confirm"); response.Code != http.StatusOK {
		t.Fatalf("confirm pending recurring occurrence: status %d, body %s", response.Code, response.Body.String())
	}
	resumeBody := []byte(fmt.Sprintf(`{"status":"active","accountId":%d,"productId":%d}`, debtAccountID, secondDebtProductID))
	resumeRequest := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/recurring/%d", overdraftRecurringItem.ID), bytes.NewReader(resumeBody))
	resumeRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	resumeResponse := httptest.NewRecorder()
	recurringHandler(resumeResponse, resumeRequest, database)
	if resumeResponse.Code != http.StatusOK {
		t.Fatalf("resume recurring schedule: status %d, body %s", resumeResponse.Code, resumeResponse.Body.String())
	}
	processOneRecurring(context.Background(), database, overdraftRecurringItem.ID, time.Now().UTC().Truncate(24*time.Hour))
	var recurringTransactionCount int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM transactions WHERE user_id=$1 AND title='Recurring overdraft test'", userID).Scan(&recurringTransactionCount); err != nil {
		t.Fatal(err)
	}
	if recurringTransactionCount != 1 {
		t.Fatalf("recurring confirm/scheduler created %d transactions, want 1", recurringTransactionCount)
	}
	archivedRecurring := recurring
	archivedRecurring.Title = "Archived recurring test"
	archivedRecurring.AccountID = archivedAccountID
	archivedRecurring.ProductID = 0
	if response := recurringIntegrationRequest(t, database, token, archivedRecurring); response.Code != http.StatusBadRequest {
		t.Fatalf("create recurring operation on archived account: status %d, body %s", response.Code, response.Body.String())
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'USD test account','bank',2000,'USD','foreign') RETURNING id
	`, userID).Scan(&usdAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'JPY test account','bank',2000,'JPY','foreign') RETURNING id
	`, userID).Scan(&jpyAccountID); err != nil {
		t.Fatal(err)
	}

	fractionalJPYAccount := accountPayload{
		Name: "Fractional JPY", Type: "bank", InitialBalance: "10.5",
		StructureType: "foreign", Currency: "JPY",
	}
	if response := accountIntegrationRequest(t, database, token, http.MethodPost, "/api/accounts", fractionalJPYAccount); response.Code != http.StatusBadRequest {
		t.Fatalf("create fractional JPY account: status %d, body %s", response.Code, response.Body.String())
	}
	fractionalJPYEdit := accountPayload{
		Name: "JPY test account", Type: "bank", InitialBalance: "2000.5",
		StructureType: "foreign", Currency: "JPY",
	}
	if response := accountIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/accounts/%d", jpyAccountID), fractionalJPYEdit); response.Code != http.StatusBadRequest {
		t.Fatalf("edit JPY account with fractional balance: status %d, body %s", response.Code, response.Body.String())
	}

	operationDate := time.Now().Format("2006-01-02")
	rubToUSD := transactionPayload{
		Title: "RUB to USD", Type: "exchange", Amount: "100000", BankFee: "500",
		Category: "Exchange", Date: operationDate, AccountID: rubAccountID,
		TransferAccountID: usdAccountID, ProductID: rubProductID, IdempotencyKey: "rub-usd-" + suffix,
	}
	created := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &rubToUSD)
	if created.Code != http.StatusCreated {
		t.Fatalf("RUB to USD POST: status %d, body %s", created.Code, created.Body.String())
	}
	var first transactionResponse
	if err := json.Unmarshal(created.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, first.SourceAmount, "100000")
	assertExchangeDecimal(t, first.DestinationAmount, "1243.75")
	assertExchangeDecimal(t, first.ExchangeRate, "0.0125")
	assertExchangeDecimal(t, first.ExchangeSourceRateRUB, "1")
	assertExchangeDecimal(t, first.ExchangeDestinationRateRUB, "80")
	if first.ExchangeRateDate == "" {
		t.Fatal("exchange rate date was not saved")
	}

	duplicate := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &rubToUSD)
	if duplicate.Code != http.StatusOK {
		t.Fatalf("idempotent POST: status %d, body %s", duplicate.Code, duplicate.Body.String())
	}
	var duplicateItem transactionResponse
	if err := json.Unmarshal(duplicate.Body.Bytes(), &duplicateItem); err != nil {
		t.Fatal(err)
	}
	if duplicateItem.ID != first.ID {
		t.Fatalf("idempotent POST created a second transaction: first=%d duplicate=%d", first.ID, duplicateItem.ID)
	}
	conflictingRetry := rubToUSD
	conflictingRetry.Amount = "99999"
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &conflictingRetry); response.Code != http.StatusConflict {
		t.Fatalf("idempotency key reused with different payload: status %d, body %s", response.Code, response.Body.String())
	}

	rateValue = "90,00"
	rubToUSD.Title = "RUB to USD edited"
	rubToUSD.Amount = "50000"
	rubToUSD.IdempotencyKey = ""
	updated := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", first.ID), &rubToUSD)
	if updated.Code != http.StatusOK {
		t.Fatalf("same-pair PATCH: status %d, body %s", updated.Code, updated.Body.String())
	}
	var edited transactionResponse
	if err := json.Unmarshal(updated.Body.Bytes(), &edited); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, edited.ExchangeRate, "0.0125")
	assertExchangeDecimal(t, edited.ExchangeSourceRateRUB, "1")
	assertExchangeDecimal(t, edited.ExchangeDestinationRateRUB, "80")
	assertExchangeDecimal(t, edited.DestinationAmount, "618.75")
	if edited.ExchangeRateDate != first.ExchangeRateDate {
		t.Fatalf("same-pair PATCH changed rate date: %s -> %s", first.ExchangeRateDate, edited.ExchangeRateDate)
	}
	_, rubProductBalance, usdBalance := exchangeIntegrationBalances(t, database, token, rubAccountID, rubProductID, usdAccountID)
	assertExchangeDecimal(t, rubProductBalance, "50000")
	assertExchangeDecimal(t, usdBalance, "2618.75")

	// Changing the currency pair must fetch a fresh official rate.
	switchPair := transactionPayload{
		Title: "USD to RUB pair switch", Type: "exchange", Amount: "100", BankFee: "500",
		Category: "Exchange", Date: operationDate, AccountID: usdAccountID,
		TransferAccountID: rubAccountID, TransferProductID: rubProductID,
	}
	pairUpdated := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", first.ID), &switchPair)
	if pairUpdated.Code != http.StatusOK {
		t.Fatalf("currency-pair PATCH: status %d, body %s", pairUpdated.Code, pairUpdated.Body.String())
	}
	var switched transactionResponse
	if err := json.Unmarshal(pairUpdated.Body.Bytes(), &switched); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, switched.ExchangeRate, "90")
	assertExchangeDecimal(t, switched.DestinationAmount, "8500")
	_, rubProductBalance, usdBalance = exchangeIntegrationBalances(t, database, token, rubAccountID, rubProductID, usdAccountID)
	assertExchangeDecimal(t, rubProductBalance, "108500")
	assertExchangeDecimal(t, usdBalance, "1900")

	deleted := exchangeIntegrationRequest(t, database, token, http.MethodDelete, fmt.Sprintf("/api/transactions/%d", first.ID), nil)
	if deleted.Code != http.StatusOK {
		t.Fatalf("DELETE exchange: status %d, body %s", deleted.Code, deleted.Body.String())
	}
	_, rubProductBalance, usdBalance = exchangeIntegrationBalances(t, database, token, rubAccountID, rubProductID, usdAccountID)
	assertExchangeDecimal(t, rubProductBalance, "100000")
	assertExchangeDecimal(t, usdBalance, "2000")

	// Reverse direction: the RUB fee is deducted after converting USD to RUB.
	rateValue = "80,00"
	usdToRUB := transactionPayload{
		Title: "USD to RUB", Type: "exchange", Amount: "100", BankFee: "500",
		Category: "Exchange", Date: operationDate, AccountID: usdAccountID,
		TransferAccountID: rubAccountID, TransferProductID: rubProductID, IdempotencyKey: "usd-rub-" + suffix,
	}
	reverseCreated := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &usdToRUB)
	if reverseCreated.Code != http.StatusCreated {
		t.Fatalf("USD to RUB POST: status %d, body %s", reverseCreated.Code, reverseCreated.Body.String())
	}
	var reverse transactionResponse
	if err := json.Unmarshal(reverseCreated.Body.Bytes(), &reverse); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, reverse.DestinationAmount, "7500")

	// Editing amount on the same pair must retain the saved rate even if CBR changes.
	rateValue = "90,00"
	usdToRUB.Amount = "200"
	usdToRUB.Title = "USD to RUB edited"
	updatedReverse := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", reverse.ID), &usdToRUB)
	if updatedReverse.Code != http.StatusOK {
		t.Fatalf("USD to RUB PATCH: status %d, body %s", updatedReverse.Code, updatedReverse.Body.String())
	}
	var reverseEdited transactionResponse
	if err := json.Unmarshal(updatedReverse.Body.Bytes(), &reverseEdited); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, reverseEdited.ExchangeRate, "80")
	assertExchangeDecimal(t, reverseEdited.DestinationAmount, "15500")
	_, rubProductBalance, usdBalance = exchangeIntegrationBalances(t, database, token, rubAccountID, rubProductID, usdAccountID)
	assertExchangeDecimal(t, rubProductBalance, "115500")
	assertExchangeDecimal(t, usdBalance, "1800")

	if response := exchangeIntegrationRequest(t, database, token, http.MethodDelete, fmt.Sprintf("/api/transactions/%d", reverse.ID), nil); response.Code != http.StatusOK {
		t.Fatalf("DELETE reverse exchange: status %d, body %s", response.Code, response.Body.String())
	}
	_, rubProductBalance, usdBalance = exchangeIntegrationBalances(t, database, token, rubAccountID, rubProductID, usdAccountID)
	assertExchangeDecimal(t, rubProductBalance, "100000")
	assertExchangeDecimal(t, usdBalance, "2000")

	// Foreign-to-foreign exchange uses both CBR rates from one daily snapshot.
	usdToJPY := transactionPayload{
		Title: "USD to JPY", Type: "exchange", Amount: "100", BankFee: "80",
		Category: "Exchange", Date: operationDate, AccountID: usdAccountID,
		TransferAccountID: jpyAccountID, IdempotencyKey: "usd-jpy-" + suffix,
	}
	crossCreated := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &usdToJPY)
	if crossCreated.Code != http.StatusCreated {
		t.Fatalf("USD to JPY exchange: status %d, body %s", crossCreated.Code, crossCreated.Body.String())
	}
	var crossItem transactionResponse
	if err := json.Unmarshal(crossCreated.Body.Bytes(), &crossItem); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, crossItem.DestinationAmount, "17840")
	assertExchangeDecimal(t, crossItem.ExchangeRate, "180")
	assertExchangeDecimal(t, crossItem.ExchangeSourceRateRUB, "90")
	assertExchangeDecimal(t, crossItem.ExchangeDestinationRateRUB, "0.5")
	if crossItem.SourceCurrency != "USD" || crossItem.DestinationCurrency != "JPY" || crossItem.ExchangeRateDate == "" {
		t.Fatalf("incomplete foreign exchange snapshot: %#v", crossItem)
	}
	var storedSourceRate, storedDestinationRate, storedCrossRate string
	if err := database.QueryRow(context.Background(), `
		SELECT exchange_source_rate_rub::text, exchange_destination_rate_rub::text, exchange_rate::text
		FROM transactions WHERE id=$1
	`, crossItem.ID).Scan(&storedSourceRate, &storedDestinationRate, &storedCrossRate); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, storedSourceRate, "90")
	assertExchangeDecimal(t, storedDestinationRate, "0.5")
	assertExchangeDecimal(t, storedCrossRate, "180")

	// Editing the amount on the same pair must retain the original rate snapshot.
	rateValue = "100,00"
	usdToJPY.Amount = "50"
	usdToJPY.IdempotencyKey = ""
	crossUpdated := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", crossItem.ID), &usdToJPY)
	if crossUpdated.Code != http.StatusOK {
		t.Fatalf("same-pair foreign exchange PATCH: status %d, body %s", crossUpdated.Code, crossUpdated.Body.String())
	}
	var crossEdited transactionResponse
	if err := json.Unmarshal(crossUpdated.Body.Bytes(), &crossEdited); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, crossEdited.DestinationAmount, "8840")
	assertExchangeDecimal(t, crossEdited.ExchangeRate, "180")
	assertExchangeDecimal(t, crossEdited.ExchangeSourceRateRUB, "90")
	assertExchangeDecimal(t, crossEdited.ExchangeDestinationRateRUB, "0.5")
	if crossEdited.ExchangeRateDate != crossItem.ExchangeRateDate {
		t.Fatalf("same-pair foreign PATCH changed rate date: %s -> %s", crossItem.ExchangeRateDate, crossEdited.ExchangeRateDate)
	}

	fractionalJPY := transactionPayload{
		Title: "Invalid JPY amount", Type: "exchange", Amount: "10.5", BankFee: "0",
		Category: "Exchange", Date: operationDate, AccountID: jpyAccountID, TransferAccountID: rubAccountID,
		TransferProductID: rubProductID, IdempotencyKey: "fractional-jpy-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &fractionalJPY); response.Code != http.StatusBadRequest {
		t.Fatalf("fractional JPY source amount: status %d, body %s", response.Code, response.Body.String())
	}

	insufficient := rubToUSD
	insufficient.Amount = "150000"
	insufficient.BankFee = "0"
	insufficient.IdempotencyKey = "insufficient-" + suffix
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &insufficient); response.Code != http.StatusConflict {
		t.Fatalf("insufficient source balance: status %d, body %s", response.Code, response.Body.String())
	}

	// Cash withdrawals must use the same balance calculation as account/product
	// views, including transfer fees and both sides of currency exchanges.
	var savingsAccountID int64
	if err := database.QueryRow(context.Background(), "INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type) VALUES($1,'RUB savings test','savings',0,'RUB','savings') RETURNING id", userID).Scan(&savingsAccountID); err != nil { t.Fatal(err) }
	if _, err := database.Exec(context.Background(), "INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type) VALUES($1,'Second savings test','savings',0,'RUB','savings')", userID); err == nil {
		t.Fatal("database accepted a second active savings account")
	}

	// Savings accounts are transfer-only: no direct income/expense, exchange,
	// debt repayment, cash-wallet movement or recurring operation is allowed.
	for _, forbidden := range []transactionPayload{
		{Title: "Savings income", Type: "income", Amount: "10", Category: "Income", Date: operationDate, AccountID: savingsAccountID, IdempotencyKey: "savings-income-" + suffix},
		{Title: "Savings expense", Type: "expense", Amount: "10", Category: "Expense", Date: operationDate, AccountID: savingsAccountID, IdempotencyKey: "savings-expense-" + suffix},
		{Title: "Savings exchange", Type: "exchange", Amount: "10", Category: "Exchange", Date: operationDate, AccountID: savingsAccountID, TransferAccountID: usdAccountID, IdempotencyKey: "savings-exchange-" + suffix},
	} {
		if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &forbidden); response.Code != http.StatusBadRequest {
			t.Fatalf("savings account accepted forbidden %s: status %d, body %s", forbidden.Type, response.Code, response.Body.String())
		}
	}
	cashRejected := cashIntegrationRequest(t, database, token, cashMovementPayload{
		Type: "withdrawal", AccountID: savingsAccountID, Amount: "10", Date: operationDate,
		Title: "Savings cash withdrawal", IdempotencyKey: "savings-cash-" + suffix,
	})
	if cashRejected.Code != http.StatusBadRequest {
		t.Fatalf("savings account accepted cash-wallet movement: status %d, body %s", cashRejected.Code, cashRejected.Body.String())
	}
	recurringRejected := recurringIntegrationRequest(t, database, token, recurringPayload{
		Title: "Savings recurring expense", Type: "expense", Amount: "10", Category: "Bills",
		AccountID: savingsAccountID, Frequency: "monthly", NextDate: operationDate,
	})
	if recurringRejected.Code != http.StatusBadRequest {
		t.Fatalf("savings account accepted recurring operation: status %d, body %s", recurringRejected.Code, recurringRejected.Body.String())
	}

	// PostgreSQL guards must also reject writes that bypass the HTTP handlers.
	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,'Direct savings income','income',10,'Income',$3,$4)
	`, userID, savingsAccountID, operationDate, "savings-db-income-"+suffix); err == nil {
		t.Fatal("database trigger accepted direct income on a savings account")
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key)
		VALUES($1,$2,'withdrawal',10,$3,'Direct savings cash','savings-db-cash-' || $4)
	`, userID, savingsAccountID, operationDate, suffix); err == nil {
		t.Fatal("database trigger accepted direct cash movement on a savings account")
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'Forbidden savings product','debit_card',0)
	`, userID, savingsAccountID); err == nil {
		t.Fatal("database trigger accepted a product on a savings account")
	}
	feeTransfer := transactionPayload{
		Title: "Transfer with fee", Type: "transfer", Amount: "10000", BankFee: "500",
		Category: "Transfer", Date: operationDate, AccountID: rubAccountID,
		TransferAccountID: savingsAccountID, ProductID: rubProductID, IdempotencyKey: "cash-fee-transfer-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &feeTransfer); response.Code != http.StatusCreated {
		t.Fatalf("fee-bearing transfer: status %d, body %s", response.Code, response.Body.String())
	}

	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,transfer_account_id,product_id,title,operation_type,amount,bank_fee,category,operation_date,idempotency_key)
		VALUES($1,$2,$3,$4,'Analytics fee','transfer',100,5,'Transfer','2001-01-01',$5)
	`, userID, rubAccountID, savingsAccountID, rubProductID, "analytics-fee-"+suffix); err != nil {
		t.Fatal(err)
	}

	savingsTransferOut := transactionPayload{
		Title: "Transfer out of savings", Type: "transfer", Amount: "100", BankFee: "0",
		Category: "Transfer", Date: operationDate, AccountID: savingsAccountID,
		TransferAccountID: rubAccountID, TransferProductID: rubProductID,
		IdempotencyKey: "savings-transfer-out-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &savingsTransferOut); response.Code != http.StatusCreated {
		t.Fatalf("savings account rejected transfer to own ordinary account: status %d, body %s", response.Code, response.Body.String())
	}
	feeAnalyticsRequest := httptest.NewRequest(http.MethodGet, "/api/analytics?period=custom&from=2001-01-01&to=2001-01-01&currency=RUB", nil)
	feeAnalyticsRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	feeAnalyticsRecorder := httptest.NewRecorder()
	analyticsHandler(feeAnalyticsRecorder, feeAnalyticsRequest, database)
	if feeAnalyticsRecorder.Code != http.StatusOK {
		t.Fatalf("analytics bank fee: status %d, body %s", feeAnalyticsRecorder.Code, feeAnalyticsRecorder.Body.String())
	}
	var feeAnalytics analyticsResponse
	if err := json.Unmarshal(feeAnalyticsRecorder.Body.Bytes(), &feeAnalytics); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, feeAnalytics.Income, "0")
	assertExchangeDecimal(t, feeAnalytics.Expense, "5")
	assertExchangeDecimal(t, feeAnalytics.Net, "-5")
	assertExchangeDecimal(t, feeAnalytics.AverageExpense, "5")
	if len(feeAnalytics.Categories) != 1 || feeAnalytics.Categories[0].Name != "Банковская комиссия" {
		t.Fatalf("bank fee analytics category: %#v", feeAnalytics.Categories)
	}
	assertExchangeDecimal(t, feeAnalytics.Categories[0].Amount, "5")
	if len(feeAnalytics.Trend) != 1 {
		t.Fatalf("bank fee trend points = %d, want 1", len(feeAnalytics.Trend))
	}
	assertExchangeDecimal(t, feeAnalytics.Trend[0].Expense, "5")
	if len(feeAnalytics.Largest) != 1 || feeAnalytics.Largest[0].Title != "Analytics fee · комиссия банка" {
		t.Fatalf("bank fee largest expenses: %#v", feeAnalytics.Largest)
	}
	assertExchangeDecimal(t, feeAnalytics.Largest[0].Amount, "5")

	budgetPayload, _ := json.Marshal(map[string]string{"category": "Банковская комиссия", "amount": "10000"})
	budgetRequest := httptest.NewRequest(http.MethodPost, "/api/budgets", bytes.NewReader(budgetPayload))
	budgetRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	budgetResponse := httptest.NewRecorder()
	budgetsHandler(budgetResponse, budgetRequest, database)
	if budgetResponse.Code != http.StatusCreated {
		t.Fatalf("create bank fee budget: status %d, body %s", budgetResponse.Code, budgetResponse.Body.String())
	}
	var feeBudget categoryBudget
	if err := json.Unmarshal(budgetResponse.Body.Bytes(), &feeBudget); err != nil {
		t.Fatal(err)
	}
	if feeBudget.Spent == "" || feeBudget.Spent == "0" || feeBudget.Spent == "0.00" {
		t.Fatalf("bank commissions were not included in category budget spending: %#v", feeBudget)
	}
	cashExchange := transactionPayload{
		Title: "Exchange before cash withdrawal", Type: "exchange", Amount: "10000", BankFee: "500",
		Category: "Exchange", Date: operationDate, AccountID: rubAccountID,
		TransferAccountID: usdAccountID, ProductID: rubProductID, IdempotencyKey: "cash-fx-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &cashExchange); response.Code != http.StatusCreated {
		t.Fatalf("exchange before cash withdrawal: status %d, body %s", response.Code, response.Body.String())
	}
	cashWithdrawal := cashMovementPayload{
		Type: "withdrawal", AccountID: rubAccountID, ProductID: rubProductID,
		Amount: "79501", Date: operationDate, Title: "Must be rejected", IdempotencyKey: "cash-overdraw-" + suffix,
	}
	if response := cashIntegrationRequest(t, database, token, cashWithdrawal); response.Code != http.StatusConflict {
		t.Fatalf("cash withdrawal exceeded post-fee and post-exchange balance: status %d, body %s", response.Code, response.Body.String())
	}

	// Expenses and transfers must not overdraw the source. Transfer fees are
	// part of the required source funds, and PATCH excludes the old row.
	oversizedExpense := transactionPayload{
		Title: "Oversized debit expense", Type: "expense", Amount: "999999",
		Category: "Shopping", Date: operationDate, AccountID: rubAccountID,
		ProductID: rubProductID, IdempotencyKey: "oversized-expense-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &oversizedExpense); response.Code != http.StatusConflict {
		t.Fatalf("oversized debit expense should be rejected: status %d, body %s", response.Code, response.Body.String())
	}

	feeWouldOverdraw := feeTransfer
	feeWouldOverdraw.Title = "Transfer fee exceeds available funds"
	feeWouldOverdraw.Amount = "79000"
	feeWouldOverdraw.BankFee = "1000"
	feeWouldOverdraw.IdempotencyKey = "fee-overdraw-" + suffix
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &feeWouldOverdraw); response.Code != http.StatusConflict {
		t.Fatalf("transfer amount plus fee should be rejected: status %d, body %s", response.Code, response.Body.String())
	}

	editableTransfer := feeTransfer
	editableTransfer.Title = "Editable transfer"
	editableTransfer.Amount = "1000"
	editableTransfer.BankFee = "0"
	editableTransfer.IdempotencyKey = "editable-transfer-" + suffix
	createdTransfer := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &editableTransfer)
	if createdTransfer.Code != http.StatusCreated {
		t.Fatalf("create editable transfer: status %d, body %s", createdTransfer.Code, createdTransfer.Body.String())
	}
	var editable transactionResponse
	if err := json.Unmarshal(createdTransfer.Body.Bytes(), &editable); err != nil { t.Fatal(err) }

	var replacementSavingsAccountID, replacementSavingsProductID int64
	if err := database.QueryRow(context.Background(), "INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type) VALUES($1,'Replacement ordinary test','bank',0,'RUB','ordinary') RETURNING id", userID).Scan(&replacementSavingsAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), "INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance) VALUES($1,$2,'Replacement debit','debit_card',0) RETURNING id", userID, replacementSavingsAccountID).Scan(&replacementSavingsProductID); err != nil { t.Fatal(err) }
	replacementTransfer := transactionPayload{
		Title: "Replacement transfer", Type: "transfer", Amount: "100", BankFee: "0",
		Category: "Transfer", Date: operationDate, AccountID: rubAccountID,
		TransferAccountID: replacementSavingsAccountID, ProductID: rubProductID, TransferProductID: replacementSavingsProductID,
		IdempotencyKey: "replacement-transfer-" + suffix,
	}
	replacementTransferResponse := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &replacementTransfer)
	if replacementTransferResponse.Code != http.StatusCreated {
		t.Fatalf("create replacement transfer: status %d, body %s", replacementTransferResponse.Code, replacementTransferResponse.Body.String())
	}
	var replacementTransferItem transactionResponse
	if err := json.Unmarshal(replacementTransferResponse.Body.Bytes(), &replacementTransferItem); err != nil {
		t.Fatal(err)
	}
	replacementExpense := transactionPayload{
		Title: "Spend transferred funds", Type: "expense", Amount: "100",
		Category: "Shopping", Date: operationDate, AccountID: replacementSavingsAccountID, ProductID: replacementSavingsProductID,
		IdempotencyKey: "replacement-expense-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &replacementExpense); response.Code != http.StatusCreated {
		t.Fatalf("spend transferred funds: status %d, body %s", response.Code, response.Body.String())
	}
	replacementTransfer.Amount = "50"
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", replacementTransferItem.ID), &replacementTransfer); response.Code != http.StatusConflict {
		t.Fatalf("editing transfer must preserve destination balance: status %d, body %s", response.Code, response.Body.String())
	}
	editableTransfer.Amount = "999999"
	updatedTransfer := exchangeIntegrationRequest(t, database, token, http.MethodPatch, fmt.Sprintf("/api/transactions/%d", editable.ID), &editableTransfer)
	if updatedTransfer.Code != http.StatusConflict {
		t.Fatalf("PATCH must reject a transfer that overdraws its source: status %d, body %s", updatedTransfer.Code, updatedTransfer.Body.String())
	}

	// Deleting an incoming operation must not leave later spending uncovered.
	var deletionSavingsID, deletionSavingsProductID int64
	if err := database.QueryRow(context.Background(), "INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type) VALUES($1,'Deletion balance test','bank',0,'RUB','ordinary') RETURNING id", userID).Scan(&deletionSavingsID); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance) VALUES($1,$2,'Deletion debit','debit_card',0) RETURNING id", userID, deletionSavingsID).Scan(&deletionSavingsProductID); err != nil { t.Fatal(err) }
	seedIncome := transactionPayload{
		Title: "Income funding later expense", Type: "income", Amount: "1000",
		Category: "Salary", Date: operationDate, AccountID: deletionSavingsID, ProductID: deletionSavingsProductID,
		IdempotencyKey: "delete-seed-income-" + suffix,
	}
	incomeResponse := exchangeIntegrationRequest(t,database,token,http.MethodPost,"/api/transactions",&seedIncome)
	if incomeResponse.Code != http.StatusCreated { t.Fatalf("create seed income: status %d, body %s",incomeResponse.Code,incomeResponse.Body.String()) }
	var seed transactionResponse
	if err := json.Unmarshal(incomeResponse.Body.Bytes(),&seed); err != nil { t.Fatal(err) }
	laterExpense := transactionPayload{
		Title: "Expense funded by income", Type: "expense", Amount: "1000",
		Category: "Shopping", Date: operationDate, AccountID: deletionSavingsID, ProductID: deletionSavingsProductID,
		IdempotencyKey: "delete-later-expense-" + suffix,
	}
	if response := exchangeIntegrationRequest(t,database,token,http.MethodPost,"/api/transactions",&laterExpense); response.Code != http.StatusCreated {
		t.Fatalf("create expense funded by income: status %d, body %s",response.Code,response.Body.String())
	}
	if response := exchangeIntegrationRequest(t,database,token,http.MethodDelete,fmt.Sprintf("/api/transactions/%d",seed.ID),nil); response.Code != http.StatusConflict {
		t.Fatalf("deleting income must not create a negative account balance: status %d, body %s",response.Code,response.Body.String())
	}
	foreignBudgetCategory := "Foreign only " + suffix
	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,'Foreign budget test','expense',100,$3,CURRENT_DATE,$4)
	`, userID, usdAccountID, foreignBudgetCategory, "foreign-budget-"+suffix); err != nil {
		t.Fatal(err)
	}
	foreignBudgetPayload, _ := json.Marshal(map[string]string{"category": foreignBudgetCategory, "amount": "1000"})
	foreignBudgetRequest := httptest.NewRequest(http.MethodPost, "/api/budgets", bytes.NewReader(foreignBudgetPayload))
	foreignBudgetRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	foreignBudgetResponse := httptest.NewRecorder()
	budgetsHandler(foreignBudgetResponse, foreignBudgetRequest, database)
	if foreignBudgetResponse.Code != http.StatusCreated {
		t.Fatalf("create foreign-only budget: status %d, body %s", foreignBudgetResponse.Code, foreignBudgetResponse.Body.String())
	}
	var foreignBudget categoryBudget
	if err := json.Unmarshal(foreignBudgetResponse.Body.Bytes(), &foreignBudget); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, foreignBudget.Spent, "0")
	budgetListRequest := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
	budgetListRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	budgetListResponse := httptest.NewRecorder()
	budgetsHandler(budgetListResponse, budgetListRequest, database)
	if budgetListResponse.Code != http.StatusOK {
		t.Fatalf("list category budgets: status %d, body %s", budgetListResponse.Code, budgetListResponse.Body.String())
	}
	var listedBudgets []categoryBudget
	if err := json.Unmarshal(budgetListResponse.Body.Bytes(), &listedBudgets); err != nil {
		t.Fatal(err)
	}
	foundFeeBudget, foundForeignBudget := false, false
	for _, budget := range listedBudgets {
		switch budget.Category {
		case "Банковская комиссия":
			foundFeeBudget = true
			if budget.Spent == "0.00" || budget.Spent == "0" {
				t.Fatalf("GET budget omitted bank commissions: %#v", budget)
			}
		case foreignBudgetCategory:
			foundForeignBudget = true
			assertExchangeDecimal(t, budget.Spent, "0")
		}
	}
	if !foundFeeBudget || !foundForeignBudget {
		t.Fatalf("GET budget response missing expected categories: %#v", listedBudgets)
	}

	var foreignGoalTransactionID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO transactions(user_id,account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,'Foreign goal link test','expense',25,'Test',CURRENT_DATE,$3)
		RETURNING id
	`, userID, usdAccountID, "foreign-goal-link-"+suffix).Scan(&foreignGoalTransactionID); err != nil {
		t.Fatal(err)
	}
	foreignLinkedGoalEntry := goalEntryPayload{
		Type: "contribution", Amount: "25", TransactionID: foreignGoalTransactionID,
		IdempotencyKey: "goal-foreign-linked-" + suffix,
	}
	if response := goalEntryIntegrationRequest(t, database, token, goalID, foreignLinkedGoalEntry); response.Code != http.StatusBadRequest {
		t.Fatalf("foreign-currency transaction must not be linked to RUB goal: status %d, body %s", response.Code, response.Body.String())
	}
	foreignLinkedFamilyEntry := familyGoalEntryPayload{
		Amount: "25", EntryType: "contribution", TransactionID: foreignGoalTransactionID,
		IdempotencyKey: "family-goal-foreign-linked-" + suffix,
	}
	if response := familyGoalEntryIntegrationRequest(t, database, token, userID, familyGoalID, foreignLinkedFamilyEntry); response.Code != http.StatusBadRequest {
		t.Fatalf("foreign-currency transaction must not be linked to RUB family goal: status %d, body %s", response.Code, response.Body.String())
	}

}
