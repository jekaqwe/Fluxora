package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)


func savingsAccountCreateRequest(t *testing.T, database *pgxpool.Pool, token string, input accountPayload) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewReader(encoded))
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	accountsHandler(response, request, database)
	return response
}

func TestSavingsAccountRulesIntegration(t *testing.T) {
	if os.Getenv("FLUXORA_INTEGRATION_TESTS") != "1" {
		t.Skip("set FLUXORA_INTEGRATION_TESTS=1 after applying database migrations")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required for savings integration tests")
	}
	database, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var userID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('Savings','Integration',$1,$2,'test-hash') RETURNING id
	`, "savings_test_"+suffix, "savings_test_"+suffix+"@example.test").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", userID)
	}()

	token := "savings-integration-" + suffix
	tokenHash := sha256.Sum256([]byte(token))
	if _, err := database.Exec(context.Background(), `
		INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)
	`, userID, hex.EncodeToString(tokenHash[:]), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	operationDate := time.Now().Format("2006-01-02")
	var savingsAccountID, ordinaryAccountID, debitProductID, creditProductID, usdAccountID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'Savings','savings',1000,'RUB','savings') RETURNING id
	`, userID).Scan(&savingsAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'Main','bank',0,'RUB','ordinary') RETURNING id
	`, userID).Scan(&ordinaryAccountID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'Debit','debit_card',10000) RETURNING id
	`, userID, ordinaryAccountID).Scan(&debitProductID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,credit_limit,credit_debt)
		VALUES($1,$2,'Credit','credit_card',5000,500) RETURNING id
	`, userID, ordinaryAccountID).Scan(&creditProductID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,bank_name)
		VALUES($1,'USD','bank',0,'USD','foreign','Т-Банк') RETURNING id
	`, userID).Scan(&usdAccountID); err != nil {
		t.Fatal(err)
	}

	// The same currency is allowed at another bank, but not twice at one bank.
	var secondBankUSD int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,bank_name)
		VALUES($1,'Second USD','bank',0,'USD','foreign','Сбербанк') RETURNING id
	`, userID).Scan(&secondBankUSD); err != nil {
		t.Fatalf("database rejected USD at a second bank: %v", err)
	}
	if _, err := database.Exec(context.Background(), "UPDATE accounts SET deleted_at=NOW() WHERE id=$1", usdAccountID); err != nil {
		t.Fatal(err)
	}
	var recreatedUSD int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,bank_name)
		VALUES($1,'USD','bank',0,'USD','foreign','Т-Банк') RETURNING id
	`, userID).Scan(&recreatedUSD); err != nil {
		t.Fatalf("soft-deleted foreign account must be recreatable: %v", err)
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,bank_name)
		VALUES($1,'Duplicate USD','bank',0,'USD','foreign','Т-Банк')
	`, userID); err == nil {
		t.Fatal("database accepted a duplicate foreign account for the same bank and currency")
	}

	if _, err := database.Exec(context.Background(), "UPDATE users SET subscription_tier='premium' WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	for _, currency := range []string{"EUR", "CNY"} {
		response := savingsAccountCreateRequest(t, database, token, accountPayload{
			Name: currency, BankName: map[string]string{"EUR":"Сбербанк","CNY":"ВТБ"}[currency], Type: "bank", StructureType: "foreign", Currency: currency, InitialBalance: "0",
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("Premium user could not create %s account: status %d, body %s", currency, response.Code, response.Body.String())
		}
	}
	rejectedJPY := savingsAccountCreateRequest(t, database, token, accountPayload{
		Name: "JPY", BankName: "Т-Банк", Type: "bank", StructureType: "foreign", Currency: "JPY", InitialBalance: "0",
	})
	if rejectedJPY.Code != http.StatusBadRequest {
		t.Fatalf("JPY account should no longer be supported: status %d, body %s", rejectedJPY.Code, rejectedJPY.Body.String())
	}

	premiumOrdinary := savingsAccountCreateRequest(t, database, token, accountPayload{
		Name: "Second ordinary", Type: "bank", StructureType: "ordinary", Currency: "RUB", InitialBalance: "0",
	})
	if premiumOrdinary.Code != http.StatusCreated {
		t.Fatalf("Premium user could not reach the 7-account combination: status %d, body %s", premiumOrdinary.Code, premiumOrdinary.Body.String())
	}

	// The one-active-savings-account limit is enforced in PostgreSQL as well.
	if _, err := database.Exec(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'Second savings','savings',0,'RUB','savings')
	`, userID); err == nil {
		t.Fatal("database accepted a second active savings account")
	}

	// Savings accounts cannot be used for income, expenses, exchanges or debt payments.
	for _, forbidden := range []transactionPayload{
		{Title: "Savings income", Type: "income", Amount: "10", Category: "Income", Date: operationDate, AccountID: savingsAccountID, IdempotencyKey: "savings-income-" + suffix},
		{Title: "Savings expense", Type: "expense", Amount: "10", Category: "Expense", Date: operationDate, AccountID: savingsAccountID, IdempotencyKey: "savings-expense-" + suffix},
		{Title: "Savings exchange", Type: "exchange", Amount: "10", Category: "Exchange", Date: operationDate, AccountID: savingsAccountID, TransferAccountID: usdAccountID, IdempotencyKey: "savings-exchange-" + suffix},
		{Title: "Savings debt payment", Type: "debt_payment", Amount: "10", Category: "Debt payment", Date: operationDate, AccountID: savingsAccountID, TransferAccountID: ordinaryAccountID, TransferProductID: creditProductID, IdempotencyKey: "savings-debt-" + suffix},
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
		t.Fatalf("savings account accepted cash movement: status %d, body %s", cashRejected.Code, cashRejected.Body.String())
	}

	recurringRejected := recurringIntegrationRequest(t, database, token, recurringPayload{
		Title: "Savings recurring expense", Type: "expense", Amount: "10", Category: "Bills",
		AccountID: savingsAccountID, Frequency: "monthly", NextDate: operationDate,
	})
	if recurringRejected.Code != http.StatusBadRequest {
		t.Fatalf("savings account accepted recurring operation: status %d, body %s", recurringRejected.Code, recurringRejected.Body.String())
	}

	// Direct database writes must obey the same restrictions as HTTP requests.
	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,'Direct savings income','income',10,'Income',$3,$4)
	`, userID, savingsAccountID, operationDate, "savings-db-income-"+suffix); err == nil {
		t.Fatal("database accepted direct income on a savings account")
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key)
		VALUES($1,$2,'withdrawal',10,$3,'Direct savings cash',$4)
	`, userID, savingsAccountID, operationDate, "savings-db-cash-"+suffix); err == nil {
		t.Fatal("database accepted direct cash movement on a savings account")
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'Forbidden savings product','debit_card',0)
	`, userID, savingsAccountID); err == nil {
		t.Fatal("database accepted a product on a savings account")
	}

	// A transfer must stay inside the user's own accounts and retain currency and product integrity.
	var otherUserID, otherAccountID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('Other','Savings',$1,$2,'test-hash') RETURNING id
	`, "savings_other_"+suffix, "savings_other_"+suffix+"@example.test").Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", otherUserID)
	}()
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'Other owner account','bank',0,'RUB','ordinary') RETURNING id
	`, otherUserID).Scan(&otherAccountID); err != nil {
		t.Fatal(err)
	}

	for _, invalid := range []struct {
		name string
		target int64
		key string
	}{
		{name: "cross-user", target: otherAccountID, key: "savings-cross-user-" + suffix},
		{name: "currency-mismatch", target: usdAccountID, key: "savings-currency-" + suffix},
	} {
		_, err := database.Exec(context.Background(), `
			INSERT INTO transactions(user_id,account_id,transfer_account_id,title,operation_type,amount,category,operation_date,idempotency_key)
			VALUES($1,$2,$3,$4,'transfer',1,'Transfer',$5,$6)
		`, userID, savingsAccountID, invalid.target, "Invalid "+invalid.name, operationDate, invalid.key)
		if err == nil {
			t.Fatalf("database accepted %s transfer from savings", invalid.name)
		}
	}

	// A cash movement cannot bypass the savings restriction by using another owner's user ID.
	if _, err := database.Exec(context.Background(), `
		INSERT INTO cash_wallet_movements(user_id,account_id,movement_type,amount,operation_date,title,idempotency_key)
		VALUES($1,$2,'withdrawal',1,$3,'Cross-owner savings cash',$4)
	`, otherUserID, savingsAccountID, operationDate, "savings-cross-user-cash-"+suffix); err == nil {
		t.Fatal("database accepted a cash movement pointing to another user's savings account")
	}

	// An ordinary endpoint must use its own debit product, never a credit card or a product from another account.
	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,transfer_account_id,product_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,$3,$4,'Credit source to savings','transfer',1,'Transfer',$5,$6)
	`, userID, ordinaryAccountID, savingsAccountID, creditProductID, operationDate, "savings-credit-product-"+suffix); err == nil {
		t.Fatal("database accepted a credit card as a transfer source for savings")
	}
	if _, err := database.Exec(context.Background(), `
		INSERT INTO transactions(user_id,account_id,transfer_account_id,title,operation_type,amount,category,operation_date,idempotency_key)
		VALUES($1,$2,$3,'Missing destination product','transfer',1,'Transfer',$4,$5)
	`, userID, savingsAccountID, ordinaryAccountID, operationDate, "savings-missing-product-"+suffix); err == nil {
		t.Fatal("database accepted a savings transfer to an ordinary account without a debit product")
	}

	// CSV preview and confirmation must accept a valid transfer into savings.
	csvTransfer := fmt.Sprintf(
		"date,title,type,amount,bankFee,category,accountId,productId,transferAccountId,transferProductId\n%s,CSV savings topup,transfer,50,0,Transfer,%d,%d,%d,0\n",
		operationDate, ordinaryAccountID, debitProductID, savingsAccountID,
	)
	csvPreview := csvImportEndpointRequest(t, database, token, csvTransfer, "/api/import/preview")
	if csvPreview.Code != http.StatusOK {
		t.Fatalf("CSV savings transfer preview failed: status %d, body %s", csvPreview.Code, csvPreview.Body.String())
	}
	csvImport := csvImportIntegrationRequest(t, database, token, csvTransfer)
	if csvImport.Code != http.StatusOK {
		t.Fatalf("CSV savings transfer import failed: status %d, body %s", csvImport.Code, csvImport.Body.String())
	}

	// Both directions through the public API remain available.
	incoming := transactionPayload{
		Title: "Top up savings", Type: "transfer", Amount: "1000", Category: "Transfer",
		Date: operationDate, AccountID: ordinaryAccountID, ProductID: debitProductID,
		TransferAccountID: savingsAccountID, IdempotencyKey: "savings-incoming-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &incoming); response.Code != http.StatusCreated {
		t.Fatalf("ordinary-to-savings transfer failed: status %d, body %s", response.Code, response.Body.String())
	}

	outgoing := transactionPayload{
		Title: "Withdraw from savings", Type: "transfer", Amount: "100", Category: "Transfer",
		Date: operationDate, AccountID: savingsAccountID, TransferAccountID: ordinaryAccountID,
		TransferProductID: debitProductID, IdempotencyKey: "savings-outgoing-" + suffix,
	}
	if response := exchangeIntegrationRequest(t, database, token, http.MethodPost, "/api/transactions", &outgoing); response.Code != http.StatusCreated {
		t.Fatalf("savings-to-ordinary transfer failed: status %d, body %s", response.Code, response.Body.String())
	}

	var savingsBalance string
	if err := database.QueryRow(context.Background(), `
		SELECT (a.initial_balance + COALESCE(SUM(CASE
			WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
			WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
			WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
			WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
			WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
			WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
			ELSE 0 END),0))::text
		FROM accounts a
		LEFT JOIN transactions t ON t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)
		WHERE a.id=$1
		GROUP BY a.id
	`, savingsAccountID).Scan(&savingsBalance); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, savingsBalance, "1950")

	// Soft-deleting the only active savings account must release its slot.
	if _, err := database.Exec(context.Background(), "UPDATE accounts SET deleted_at=NOW() WHERE id=$1", savingsAccountID); err != nil {
		t.Fatal(err)
	}
	recreatedSavings := savingsAccountCreateRequest(t, database, token, accountPayload{
		Name: "Recreated savings", Type: "savings", StructureType: "savings", Currency: "RUB", InitialBalance: "0",
	})
	if recreatedSavings.Code != http.StatusCreated {
		t.Fatalf("user could not recreate a savings account after soft-deleting the previous one: status %d, body %s", recreatedSavings.Code, recreatedSavings.Body.String())
	}
}
