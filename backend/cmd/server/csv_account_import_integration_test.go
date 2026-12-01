package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
)

func csvImportEndpointRequest(t *testing.T, database *pgxpool.Pool, token, csvText, endpoint string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "statement.csv")
	if err != nil { t.Fatal(err) }
	if _, err := file.Write([]byte(csvText)); err != nil { t.Fatal(err) }
	if err := writer.Close(); err != nil { t.Fatal(err) }
	request := httptest.NewRequest(http.MethodPost, endpoint, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	csvHandler(response, request, database)
	return response
}


func csvImportEditedRowsEndpointRequest(t *testing.T, database *pgxpool.Pool, token, csvText, endpoint, editedRows string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "statement.csv")
	if err != nil { t.Fatal(err) }
	if _, err := file.Write([]byte(csvText)); err != nil { t.Fatal(err) }
	if err := writer.WriteField("rows", editedRows); err != nil { t.Fatal(err) }
	if err := writer.Close(); err != nil { t.Fatal(err) }
	request := httptest.NewRequest(http.MethodPost, endpoint, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	response := httptest.NewRecorder()
	csvHandler(response, request, database)
	return response
}

func csvImportIntegrationRequest(t *testing.T, database *pgxpool.Pool, token, csvText string) *httptest.ResponseRecorder {
	return csvImportEndpointRequest(t, database, token, csvText, "/api/import/confirm")
}

type csvAccountLookupBarrier struct {
	ready   sync.WaitGroup
	release chan struct{}
}

type barrierCSVImportDB struct {
	csvImportDB
	barrier *csvAccountLookupBarrier
	once    sync.Once
}

func (d *barrierCSVImportDB) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	if strings.Contains(query, "external_account_key=$3") {
		d.once.Do(func() {
			d.barrier.ready.Done()
			<-d.barrier.release
		})
	}
	return d.csvImportDB.QueryRow(ctx, query, args...)
}

func TestCSVAccountImportIntegration(t *testing.T) {
	if os.Getenv("FLUXORA_INTEGRATION_TESTS") != "1" {
		t.Skip("set FLUXORA_INTEGRATION_TESTS=1 after applying database migrations")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required for CSV account integration tests")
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
		VALUES('CSV','Integration',$1,$2,'test-hash') RETURNING id
	`, "csv_account_test_"+suffix, "csv_account_test_"+suffix+"@example.test").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", userID)
	}()
	token := "csv-import-integration-" + suffix
	tokenHash := sha256.Sum256([]byte(token))
	if _, err := database.Exec(context.Background(), "INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)", userID, hex.EncodeToString(tokenHash[:]), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	// Exercise the real multipart import endpoint with a Tinkoff statement.
	statement := "\uFEFFИмя счёта;Дата операции;Сумма операции;Валюта операции;Сумма в валюте счёта;Валюта счёта;Статус;Категория по-умолчанию;Описание;Сообщение;Учёт в аналитике\n" +
		"Black;24.11.2026 10:00:00;-100,00;RUB;-100,00;RUB;Ок;Покупки;Тестовая покупка;;Да\n"
	imported := csvImportIntegrationRequest(t, database, token, statement)
	if imported.Code != http.StatusOK {
		t.Fatalf("CSV confirm: status %d, body %s", imported.Code, imported.Body.String())
	}
	var importResult map[string]int
	if err := json.Unmarshal(imported.Body.Bytes(), &importResult); err != nil { t.Fatal(err) }
	if importResult["imported"] != 1 {
		t.Fatalf("CSV import result = %#v, want one imported row", importResult)
	}
	debitProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", userID, func() int64 {
		var id int64
		_ = database.QueryRow(context.Background(), "SELECT id FROM account_products WHERE user_id=$1 AND name='Основная карта' ORDER BY id LIMIT 1", userID).Scan(&id)
		return id
	}()))
	if err != nil { t.Fatalf("read imported debit product balance: %v", err) }
	assertExchangeDecimal(t, debitProduct.CurrentBalance, "-100")
	var importedAccountID, importedProductID int64
	if err := database.QueryRow(context.Background(), "SELECT id FROM accounts WHERE user_id=$1 AND bank_name='Т-Банк' AND external_account_key='Black|RUB'", userID).Scan(&importedAccountID); err != nil {
		t.Fatalf("Tinkoff account was not auto-created: %v", err)
	}
	if err := database.QueryRow(context.Background(), "SELECT id FROM account_products WHERE user_id=$1 AND account_id=$2 AND name='Основная карта' AND product_type='debit_card'", userID, importedAccountID).Scan(&importedProductID); err != nil {
		t.Fatalf("default debit product was not auto-created: %v", err)
	}
	repeatedImport := csvImportIntegrationRequest(t, database, token, statement)
	if repeatedImport.Code != http.StatusBadRequest {
		t.Fatalf("repeated CSV import should be blocked as duplicate: status %d, body %s", repeatedImport.Code, repeatedImport.Body.String())
	}
	var importedRows, accountsAfterRepeat, productsAfterRepeat int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM transactions WHERE user_id=$1", userID).Scan(&importedRows); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1", userID).Scan(&accountsAfterRepeat); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM account_products WHERE user_id=$1", userID).Scan(&productsAfterRepeat); err != nil { t.Fatal(err) }
	if importedRows != 1 || accountsAfterRepeat != 1 || productsAfterRepeat != 1 {
		t.Fatalf("repeat CSV import created duplicates: transactions=%d accounts=%d products=%d", importedRows, accountsAfterRepeat, productsAfterRepeat)
	}

	var savingsAccountID, usdAccountID, exchangeSourceAccountID, exchangeSourceProductID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'CSV savings','savings',100000,'RUB','savings') RETURNING id
	`, userID).Scan(&savingsAccountID); err != nil { t.Fatal(err) }

	savingsExpenseCSV := "date,title,type,amount,category,accountId\n" +
		fmt.Sprintf("2026-11-24,Savings expense,expense,10,Shopping,%d\n", savingsAccountID)
	savingsExpensePreview := csvImportEndpointRequest(t, database, token, savingsExpenseCSV, "/api/import/preview")
	if savingsExpensePreview.Code != http.StatusOK {
		t.Fatalf("savings expense CSV preview: status %d, body %s", savingsExpensePreview.Code, savingsExpensePreview.Body.String())
	}
	var savingsExpensePreviewData struct { Rows []importCSVRow `json:"rows"` }
	if err := json.Unmarshal(savingsExpensePreview.Body.Bytes(), &savingsExpensePreviewData); err != nil { t.Fatal(err) }
	if len(savingsExpensePreviewData.Rows) != 1 || len(savingsExpensePreviewData.Rows[0].Errors) == 0 {
		t.Fatalf("CSV preview accepted an expense on a savings account: %#v", savingsExpensePreviewData.Rows)
	}
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'CSV exchange source','bank',0,'RUB','ordinary') RETURNING id
	`, userID).Scan(&exchangeSourceAccountID); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance)
		VALUES($1,$2,'CSV exchange debit','debit_card',100000) RETURNING id
	`, userID, exchangeSourceAccountID).Scan(&exchangeSourceProductID); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'CSV USD','bank',0,'USD','foreign') RETURNING id
	`, userID).Scan(&usdAccountID); err != nil { t.Fatal(err) }

	exchangeCSV := "date,title,type,amount,bankFee,category,accountId,transferAccountId,productId,transferProductId,sourceAmount,destinationAmount,exchangeRate,sourceCurrency,destinationCurrency,exchangeRateDate\n" +
		fmt.Sprintf("2026-11-24,CSV exchange,exchange,100000,500,Exchange,%d,%d,%d,0,100000,1243.75,80.0000000000,RUB,USD,2026-11-23\n", exchangeSourceAccountID, usdAccountID, exchangeSourceProductID)
	exchangePreview := csvImportEndpointRequest(t, database, token, exchangeCSV, "/api/import/preview")
	if exchangePreview.Code != http.StatusOK {
		t.Fatalf("CSV exchange preview: status %d, body %s", exchangePreview.Code, exchangePreview.Body.String())
	}
	var exchangePreviewData struct { Rows []importCSVRow `json:"rows"` }
	if err := json.Unmarshal(exchangePreview.Body.Bytes(), &exchangePreviewData); err != nil { t.Fatal(err) }
	if len(exchangePreviewData.Rows) != 1 || len(exchangePreviewData.Rows[0].Errors) != 0 {
		t.Fatalf("CSV exchange preview validation failed: %#v", exchangePreviewData.Rows)
	}
	exchangeImport := csvImportIntegrationRequest(t, database, token, exchangeCSV)
	if exchangeImport.Code != http.StatusOK {
		t.Fatalf("CSV exchange import: status %d, body %s", exchangeImport.Code, exchangeImport.Body.String())
	}
	var exchangeSourceBalance, usdBalance string
	if err := database.QueryRow(context.Background(), `
		SELECT (p.initial_balance + COALESCE(SUM(CASE
			WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
			WHEN t.operation_type='expense' AND t.product_id=p.id THEN -t.amount
			WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
			WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
			WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
			WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
			ELSE 0 END),0))::text
		FROM account_products p LEFT JOIN transactions t ON t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)
		WHERE p.id=$1 GROUP BY p.id
	`, exchangeSourceProductID).Scan(&exchangeSourceBalance); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), `
		SELECT (a.initial_balance + COALESCE(SUM(CASE
			WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
			WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
			ELSE 0 END),0))::text
		FROM accounts a LEFT JOIN transactions t ON t.user_id=a.user_id AND t.transfer_account_id=a.id
		WHERE a.id=$1 GROUP BY a.id
	`, usdAccountID).Scan(&usdBalance); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t, exchangeSourceBalance, "0")
	assertExchangeDecimal(t, usdBalance, "1243.75")
	if _, err := database.Exec(context.Background(), "INSERT INTO cash_wallets(user_id,initial_balance) VALUES($1,500)", userID); err != nil { t.Fatal(err) }
	if _, err := database.Exec(context.Background(), `INSERT INTO cash_wallet_movements(user_id,account_id,product_id,movement_type,amount,operation_date,title,idempotency_key) VALUES($1,$2,$3,'deposit',50,'2026-11-25','CSV cash deposit','cash-csv-test')`, userID, exchangeSourceAccountID, exchangeSourceProductID); err != nil { t.Fatal(err) }
	var travelProductID int64
	if err := database.QueryRow(context.Background(), `INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance) VALUES($1,$2,'Travel card','debit_card',1200) RETURNING id`,userID,importedAccountID).Scan(&travelProductID); err != nil { t.Fatal(err) }
	// Keep the fixture within the Standard plan's two ordinary-account limit:
	// the cash-withdrawal card is a second product on the existing exchange source.
	var standaloneAccountID, standaloneProductID int64
	standaloneAccountID = exchangeSourceAccountID
	if err := database.QueryRow(context.Background(), `INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance) VALUES($1,$2,'Основная карта','debit_card',10000) RETURNING id`,userID,standaloneAccountID).Scan(&standaloneProductID); err != nil { t.Fatal(err) }
	if _,err:=database.Exec(context.Background(), `INSERT INTO cash_wallet_movements(user_id,account_id,product_id,movement_type,amount,operation_date,title,idempotency_key) VALUES($1,$2,$3,'withdrawal',100,'2026-11-28','CSV cash withdrawal','cash-csv-withdrawal')`,userID,standaloneAccountID,standaloneProductID); err!=nil { t.Fatal(err) }
	var creditProductID int64
	if err := database.QueryRow(context.Background(), `INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance,credit_limit,credit_debt) VALUES($1,$2,'Credit card','credit_card',0,100000,30000) RETURNING id`,userID,importedAccountID).Scan(&creditProductID); err != nil { t.Fatal(err) }
	// Deliberately provide the financial rows out of chronological order.
	// Import must replay them by date after restoring account metadata.
	financialCSV := "date,title,type,amount,category,accountId,productId,transferAccountId,transferProductId\n" +
		fmt.Sprintf("2026-11-27,CSV debt payment,debt_payment,5000,Debt payment,%d,%d,%d,%d\n",standaloneAccountID,standaloneProductID,importedAccountID,creditProductID) +
		fmt.Sprintf("2026-11-26,CSV own transfer,transfer,1000,Transfer,%d,%d,%d,0\n",standaloneAccountID,standaloneProductID,savingsAccountID) +
		fmt.Sprintf("2026-11-23,CSV credit purchase,expense,2000,Shopping,%d,%d,0,0\n",importedAccountID,creditProductID)
	financialImport := csvImportIntegrationRequest(t,database,token,financialCSV)
	if financialImport.Code != http.StatusOK { t.Fatalf("CSV transfer/debt round-trip setup: status %d, body %s",financialImport.Code,financialImport.Body.String()) }
	exportRequest := httptest.NewRequest(http.MethodGet, "/api/export.csv", nil)
	exportRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	exportResponse := httptest.NewRecorder()
	csvHandler(exportResponse, exportRequest, database)
	if exportResponse.Code != http.StatusOK {
		t.Fatalf("CSV export: status %d, body %s", exportResponse.Code, exportResponse.Body.String())
	}
	exportedRows, _, err := parseImportCSVWithMappingStats(exportResponse.Body.Bytes(), nil)
	if err != nil || len(exportedRows) != 15 {
		t.Fatalf("exported CSV could not be parsed back: rows=%d err=%v", len(exportedRows), err)
	}
	var exportedTinkoff, exportedExchange, exportedCashSnapshot, exportedCashMovement, exportedCashWithdrawal, exportedCreditPurchase, exportedTransfer, exportedDebtPayment bool
	for _, exported := range exportedRows {
		if exported.Type == "cash_snapshot" { exportedCashSnapshot = exported.CashInitialBalance == "500.00" }
		if exported.Type == "cash_deposit" { exportedCashMovement = exported.Amount == "50.00" && exported.AccountName == "CSV exchange source" && exported.AccountStructure == "ordinary" && exported.ProductName == "CSV exchange debit" }
		if exported.Type == "cash_withdrawal" { exportedCashWithdrawal = exported.Amount == "100.00" && exported.AccountName == "CSV exchange source" && exported.ProductName == "Основная карта" }
		if exported.Title == "Тестовая покупка" {
			exportedTinkoff = exported.BankName == "Т-Банк" && exported.ExternalAccountKey == "Black|RUB" &&
				exported.AccountName == "Black" && exported.AccountStructure == "ordinary" &&
				exported.Currency == "RUB" && exported.ProductName == "Основная карта" && exported.ProductType == "debit_card"
		}
		if exported.Title == "CSV credit purchase" { exportedCreditPurchase = exported.Type=="expense" && exported.ProductName=="Credit card" && exported.ProductType=="credit_card" && exported.CreditLimit=="100000.00" && exported.CreditDebt=="30000.00" }
		if exported.Title == "CSV own transfer" { exportedTransfer = exported.Type=="transfer" && exported.Amount=="1000.00" && exported.TransferAccountName=="CSV savings" && exported.TransferAccountStructure=="savings" }
		if exported.Title == "CSV debt payment" { exportedDebtPayment = exported.Type=="debt_payment" && exported.Amount=="5000.00" && exported.TransferProductName=="Credit card" && exported.TransferProductType=="credit_card" }
		if exported.Title == "CSV exchange" {
			exportedExchange = exported.BankFee == "500.00" && exported.SourceAmount == "100000.00" &&
				exported.DestinationAmount == "1243.75" && exported.ExchangeRate == "0.0125000000" &&
				exported.ExchangeSourceRateRUB == "1.0000000000" && exported.ExchangeDestinationRateRUB == "80.0000000000" &&
				exported.SourceCurrency == "RUB" && exported.DestinationCurrency == "USD" &&
				exported.ExchangeRateDate == "2026-11-23" && exported.AccountStructure == "ordinary"
		}
	}
	if !exportedTinkoff || !exportedExchange || !exportedCashSnapshot || !exportedCashMovement || !exportedCashWithdrawal || !exportedCreditPurchase || !exportedTransfer || !exportedDebtPayment {
		t.Fatalf("CSV round-trip lost bank/product or exchange history: %#v", exportedRows)
	}

	// Filtered exports must include only cash movements matching the same
	// date/account filters as bank transactions, without a full-wallet snapshot.
	filteredCashRequest := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/export.csv?from=2026-11-28&to=2026-11-28&accountId=%d", standaloneAccountID), nil)
	filteredCashRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	filteredCashResponse := httptest.NewRecorder()
	csvHandler(filteredCashResponse, filteredCashRequest, database)
	if filteredCashResponse.Code != http.StatusOK {
		t.Fatalf("filtered cash CSV export: status %d, body %s", filteredCashResponse.Code, filteredCashResponse.Body.String())
	}
	filteredCashRows, _, err := parseImportCSVWithMappingStats(filteredCashResponse.Body.Bytes(), nil)
	if err != nil {
		t.Fatalf("parse filtered cash CSV export: %v", err)
	}
	if len(filteredCashRows) != 1 || filteredCashRows[0].Type != "cash_withdrawal" ||
		filteredCashRows[0].Title != "CSV cash withdrawal" || filteredCashRows[0].CashInitialBalance != "0" {
		t.Fatalf("filtered cash export returned unexpected rows: %#v", filteredCashRows)
	}
	for _, exported := range exportedRows {
		if exported.Title == "CSV exchange" {
			if exported.TransferAccountName != "CSV USD" || exported.TransferAccountStructure != "foreign" ||
				exported.TransferCurrency != "USD" || exported.TransferInitialBalance != "0.00" {
				t.Fatalf("CSV export lost destination account metadata: %#v", exported)
			}
		}
	}

	// Import the export into a different profile to ensure transfer endpoints
	// are resolved from bank/account/product metadata, not source-profile IDs.
	var portableUserID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('CSV','Portable',$1,$2,'test-hash') RETURNING id
	`, "csv_portable_test_"+suffix, "csv_portable_test_"+suffix+"@example.test").Scan(&portableUserID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", portableUserID) }()
	portableToken := "csv-portable-integration-" + suffix
	portableHash := sha256.Sum256([]byte(portableToken))
	if _, err := database.Exec(context.Background(), "INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)", portableUserID, hex.EncodeToString(portableHash[:]), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	portableImport := csvImportIntegrationRequest(t, database, portableToken, exportResponse.Body.String())
	if portableImport.Code != http.StatusOK {
		t.Fatalf("portable CSV import: status %d, body %s", portableImport.Code, portableImport.Body.String())
	}
	var portableResult map[string]int
	if err := json.Unmarshal(portableImport.Body.Bytes(), &portableResult); err != nil { t.Fatal(err) }
	if portableResult["imported"] != 7 || portableResult["metadataImported"] != 8 {
		t.Fatalf("portable CSV import result = %#v, want seven financial rows and eight metadata records", portableResult)
	}
	var portableDestinationName, portableDestinationCurrency string
	if err := database.QueryRow(context.Background(), `
		SELECT destination.name,destination.currency
		FROM transactions t JOIN accounts destination ON destination.id=t.transfer_account_id
		WHERE t.user_id=$1 AND t.title='CSV exchange'
	`, portableUserID).Scan(&portableDestinationName, &portableDestinationCurrency); err != nil {
		t.Fatalf("portable exchange destination was not linked: %v", err)
	}
	if portableDestinationName != "CSV USD" || portableDestinationCurrency != "USD" {
		t.Fatalf("portable exchange linked wrong destination: %s %s", portableDestinationName, portableDestinationCurrency)
	}

	// Verify the foreign-currency destination balance and immutable FX snapshot
	// survived the transfer to a different profile.
	var portableUSDBalance, portableExchangeFee, portableExchangeRate, portableExchangeDate string
	if err := database.QueryRow(context.Background(), `
		SELECT a.initial_balance + COALESCE(SUM(CASE
			WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
			ELSE 0 END),0),
			(SELECT bank_fee::text FROM transactions WHERE user_id=a.user_id AND title='CSV exchange'),
			(SELECT exchange_rate::text FROM transactions WHERE user_id=a.user_id AND title='CSV exchange'),
			(SELECT exchange_rate_date::text FROM transactions WHERE user_id=a.user_id AND title='CSV exchange')
		FROM accounts a
		LEFT JOIN transactions t ON t.user_id=a.user_id AND t.transfer_account_id=a.id
		WHERE a.user_id=$1 AND a.name='CSV USD'
		GROUP BY a.id,a.initial_balance
	`, portableUserID).Scan(&portableUSDBalance, &portableExchangeFee, &portableExchangeRate, &portableExchangeDate); err != nil {
		t.Fatalf("read portable foreign balance and FX snapshot: %v", err)
	}
	assertExchangeDecimal(t, portableUSDBalance, "1243.75")
	assertExchangeDecimal(t, portableExchangeFee, "500")
	assertExchangeDecimal(t, portableExchangeRate, "0.0125")
	if portableExchangeDate != "2026-11-23" {
		t.Fatalf("portable exchange rate date = %q, want 2026-11-23", portableExchangeDate)
	}
	portableRepeat := csvImportIntegrationRequest(t, database, portableToken, exportResponse.Body.String())
	if portableRepeat.Code != http.StatusBadRequest {
		t.Fatalf("repeat portable import should be blocked as duplicate: status %d, body %s", portableRepeat.Code, portableRepeat.Body.String())
	}
	// Export the imported profile again, then import that newly generated backup.
	// This verifies deduplication survives changed CSV bytes and destination-local IDs.
	portableExportRequest := httptest.NewRequest(http.MethodGet, "/api/export.csv", nil)
	portableExportRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: portableToken})
	portableExportResponse := httptest.NewRecorder()
	csvHandler(portableExportResponse, portableExportRequest, database)
	if portableExportResponse.Code != http.StatusOK {
		t.Fatalf("portable re-export: status %d, body %s", portableExportResponse.Code, portableExportResponse.Body.String())
	}
	portableReimport := csvImportIntegrationRequest(t, database, portableToken, portableExportResponse.Body.String())
	if portableReimport.Code != http.StatusBadRequest {
		t.Fatalf("re-import of a fresh export should be blocked as duplicate: status %d, body %s", portableReimport.Code, portableReimport.Body.String())
	}
	var portableCashBalance string
	if err := database.QueryRow(context.Background(), `SELECT (w.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text FROM cash_wallets w LEFT JOIN cash_wallet_movements m ON m.user_id=w.user_id WHERE w.user_id=$1 GROUP BY w.initial_balance`, portableUserID).Scan(&portableCashBalance); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t, portableCashBalance, "550")
	var portableCashMovements int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM cash_wallet_movements WHERE user_id=$1", portableUserID).Scan(&portableCashMovements); err != nil { t.Fatal(err) }
	if portableCashMovements != 2 { t.Fatalf("portable cash movement count = %d, want 2", portableCashMovements) }
	var portableSavingsBalance, portableMainBalance, portableCreditDebt string
	if err := database.QueryRow(context.Background(), `
		SELECT (a.initial_balance
			+ COALESCE((SELECT SUM(CASE
				WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
				WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
				WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
				WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
				WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
				WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
				ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)
			+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0))::text
		FROM accounts a WHERE a.user_id=$1 AND a.name='CSV savings'
	`,portableUserID).Scan(&portableSavingsBalance); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t,portableSavingsBalance,"101000")
	if err := database.QueryRow(context.Background(), `
		SELECT (p.initial_balance + COALESCE((SELECT SUM(CASE
			WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
			WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
			WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
			WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
			WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
			WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
			ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
			+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0))::text
		FROM account_products p JOIN accounts a ON a.id=p.account_id WHERE p.user_id=$1 AND a.name='CSV exchange source' AND p.name='Основная карта'
	`,portableUserID).Scan(&portableMainBalance); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t,portableMainBalance,"3900")
	if err := database.QueryRow(context.Background(), `
		SELECT (p.credit_debt + COALESCE((SELECT SUM(CASE
			WHEN t.operation_type='expense' AND t.product_id=p.id THEN t.amount
			WHEN t.operation_type='income' AND t.product_id=p.id THEN -t.amount
			WHEN t.operation_type='debt_payment' AND t.transfer_product_id=p.id THEN -t.amount
			ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0))::text
		FROM account_products p WHERE p.user_id=$1 AND p.name='Credit card' AND p.product_type='credit_card'
	`,portableUserID).Scan(&portableCreditDebt); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t,portableCreditDebt,"27000")
	var portableTransactions, portableAccounts, portableProducts int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM transactions WHERE user_id=$1", portableUserID).Scan(&portableTransactions); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1", portableUserID).Scan(&portableAccounts); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM account_products WHERE user_id=$1", portableUserID).Scan(&portableProducts); err != nil { t.Fatal(err) }
	if portableTransactions != 5 || portableAccounts != 4 || portableProducts != 5 {
		t.Fatalf("repeat portable import created duplicates: transactions=%d accounts=%d products=%d", portableTransactions, portableAccounts, portableProducts)
	}
	var dormantBalance string
	if err := database.QueryRow(context.Background(), `SELECT p.initial_balance::text FROM account_products p JOIN accounts a ON a.id=p.account_id WHERE p.user_id=$1 AND a.name='Black' AND p.name='Travel card'`,portableUserID).Scan(&dormantBalance); err != nil { t.Fatalf("standalone product snapshot was not imported: %v",err) }
	assertExchangeDecimal(t,dormantBalance,"1200")
	var standaloneBalance string
	if err := database.QueryRow(context.Background(), `SELECT p.initial_balance::text FROM account_products p JOIN accounts a ON a.id=p.account_id WHERE p.user_id=$1 AND a.name='CSV exchange source' AND p.name='Основная карта'`,portableUserID).Scan(&standaloneBalance); err != nil { t.Fatalf("standalone account snapshot was not imported: %v",err) }
	assertExchangeDecimal(t,standaloneBalance,"10000")

	// Metadata-only re-import must not overwrite opening balances that already
	// belong to an existing profile, even if the backup contains stale values.
	csvReader := csv.NewReader(strings.NewReader(strings.TrimPrefix(portableExportResponse.Body.String(), "\uFEFF")))
	csvReader.FieldsPerRecord = -1
	csvRecords, err := csvReader.ReadAll()
	if err != nil { t.Fatalf("read portable export for metadata test: %v", err) }
	headerIndex := make(map[string]int, len(csvRecords[0]))
	for i, name := range csvRecords[0] { headerIndex[name] = i }
	metadataRecords := [][]string{csvRecords[0]}
	for _, record := range csvRecords[1:] {
		if record[headerIndex["type"]] != "account_snapshot" && record[headerIndex["type"]] != "cash_snapshot" { continue }
		if record[headerIndex["type"]] == "account_snapshot" {
			record[headerIndex["initialBalance"]] = "999999"
			if record[headerIndex["productType"]] != "credit_card" {
				record[headerIndex["productInitialBalance"]] = "999999"
			}
		} else {
			record[headerIndex["cashInitialBalance"]] = "999999"
		}
		metadataRecords = append(metadataRecords, record)
	}
	var metadataCSV bytes.Buffer
	csvWriter := csv.NewWriter(&metadataCSV)
	if err := csvWriter.WriteAll(metadataRecords); err != nil { t.Fatal(err) }
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil { t.Fatal(err) }
	metadataPreview := csvImportEndpointRequest(t, database, portableToken, metadataCSV.String(), "/api/import/preview")
	if metadataPreview.Code != http.StatusOK { t.Fatalf("metadata-only preview: status %d, body %s", metadataPreview.Code, metadataPreview.Body.String()) }
	var metadataPreviewResult struct { Rows []struct { Type string `json:"type"`; Errors []string `json:"errors"` } `json:"rows"` }
	if err := json.Unmarshal(metadataPreview.Body.Bytes(), &metadataPreviewResult); err != nil { t.Fatal(err) }
	for _, row := range metadataPreviewResult.Rows { if len(row.Errors) > 0 { t.Fatalf("metadata-only row %s rejected: %v", row.Type, row.Errors) } }
	metadataReimport := csvImportIntegrationRequest(t, database, portableToken, metadataCSV.String())
	if metadataReimport.Code != http.StatusOK {
		t.Fatalf("metadata-only re-import: status %d, body %s", metadataReimport.Code, metadataReimport.Body.String())
	}
	var preservedCashOpening, preservedTravelOpening, preservedMainOpening string
	if err := database.QueryRow(context.Background(), "SELECT initial_balance::text FROM cash_wallets WHERE user_id=$1", portableUserID).Scan(&preservedCashOpening); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT p.initial_balance::text FROM account_products p JOIN accounts a ON a.id=p.account_id WHERE p.user_id=$1 AND a.name='Black' AND p.name='Travel card'", portableUserID).Scan(&preservedTravelOpening); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT p.initial_balance::text FROM account_products p JOIN accounts a ON a.id=p.account_id WHERE p.user_id=$1 AND a.name='CSV exchange source' AND p.name='Основная карта'", portableUserID).Scan(&preservedMainOpening); err != nil { t.Fatal(err) }
	assertExchangeDecimal(t,preservedCashOpening,"500")
	assertExchangeDecimal(t,preservedTravelOpening,"1200")
	assertExchangeDecimal(t,preservedMainOpening,"10000")

	// Account structure and currency are immutable because changing either would reinterpret history.
	var ordinaryAccountID int64
	if err := database.QueryRow(context.Background(), "SELECT id FROM accounts WHERE user_id=$1 AND name='CSV exchange source' AND structure_type='ordinary'", portableUserID).Scan(&ordinaryAccountID); err != nil { t.Fatal(err) }
	accountPatch := accountPayload{Name: "CSV exchange source", Type: "bank", InitialBalance: "0", StructureType: "foreign", Currency: "USD"}
	accountPatchBody, err := json.Marshal(accountPatch)
	if err != nil { t.Fatal(err) }
	accountPatchRequest := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/accounts/%d", ordinaryAccountID), bytes.NewReader(accountPatchBody))
	accountPatchRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: portableToken})
	accountPatchResponse := httptest.NewRecorder()
	accountsHandler(accountPatchResponse, accountPatchRequest, database)
	if accountPatchResponse.Code != http.StatusConflict { t.Fatalf("changing account structure/currency: status %d, body %s", accountPatchResponse.Code, accountPatchResponse.Body.String()) }

	accountEditPayload := []byte(fmt.Sprintf(`{"name":"Black","bankName":"Т-Банк обновлён","type":"bank","initialBalance":"0","structureType":"ordinary","currency":"RUB"}`))
	accountEditRequest := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/accounts/%d", importedAccountID), bytes.NewReader(accountEditPayload))
	accountEditRequest.AddCookie(&http.Cookie{Name: "fluxora_session", Value: token})
	accountEditResponse := httptest.NewRecorder()
	accountsHandler(accountEditResponse, accountEditRequest, database)
	if accountEditResponse.Code != http.StatusOK {
		t.Fatalf("PATCH imported account metadata: status %d, body %s", accountEditResponse.Code, accountEditResponse.Body.String())
	}
	var editedAccount accountResponse
	if err := json.Unmarshal(accountEditResponse.Body.Bytes(), &editedAccount); err != nil { t.Fatal(err) }
	if editedAccount.BankName != "Т-Банк обновлён" {
		t.Fatalf("bank name was not editable: %#v", editedAccount)
	}

	var metadataUserID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('CSV','Metadata',$1,$2,'unused') RETURNING id
	`, "csvmetadata"+suffix, "csvmetadata"+suffix+"@example.test").Scan(&metadataUserID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", metadataUserID) }()

	row := importCSVRow{
		BankName: "Example Bank", ExternalAccountKey: "Main|RUB", AccountName: "Main account",
		AccountStructure: "ordinary", Currency: "RUB", InitialBalance: "1000.00",
		ProductName: "Основная карта", ProductType: "debit_card",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, metadataUserID, &row, true); err != nil {
		t.Fatalf("create ordinary account and debit product: %v", err)
	}
	firstAccountID, firstProductID := row.AccountID, row.ProductID
	if firstAccountID <= 0 || firstProductID <= 0 {
		t.Fatalf("account/product were not created: %#v", row)
	}

	var accountOpening, productOpening string
	var bankName, externalKey, structure, currency string
	if err := database.QueryRow(context.Background(), `
		SELECT a.initial_balance::text,p.initial_balance::text,a.bank_name,a.external_account_key,a.structure_type,a.currency
		FROM accounts a JOIN account_products p ON p.account_id=a.id
		WHERE a.id=$1 AND p.id=$2
	`, firstAccountID, firstProductID).Scan(&accountOpening, &productOpening, &bankName, &externalKey, &structure, &currency); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, accountOpening, "0")
	assertExchangeDecimal(t, productOpening, "1000")
	if bankName != "Example Bank" || externalKey != "Main|RUB" || structure != "ordinary" || currency != "RUB" {
		t.Fatalf("unexpected saved account identity: bank=%q key=%q structure=%q currency=%q", bankName, externalKey, structure, currency)
	}

	repeated := importCSVRow{
		BankName: "Example Bank", ExternalAccountKey: "Main|RUB", AccountName: "Main account",
		AccountStructure: "ordinary", Currency: "RUB", InitialBalance: "1000.00",
		ProductName: "Основная карта", ProductType: "debit_card",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, metadataUserID, &repeated, true); err != nil {
		t.Fatalf("repeat import should resolve existing account and product: %v", err)
	}
	if repeated.AccountID != firstAccountID || repeated.ProductID != firstProductID {
		t.Fatalf("repeat import created duplicates: first=(%d,%d), repeated=(%d,%d)", firstAccountID, firstProductID, repeated.AccountID, repeated.ProductID)
	}
	var accountCount, productCount int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1", metadataUserID).Scan(&accountCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM account_products WHERE user_id=$1", metadataUserID).Scan(&productCount); err != nil {
		t.Fatal(err)
	}
	if accountCount != 1 || productCount != 1 {
		t.Fatalf("repeat import created duplicates: accounts=%d products=%d", accountCount, productCount)
	}

	creditCard := importCSVRow{
		AccountID: row.AccountID, ProductName: "Credit card", ProductType: "credit_card",
		ProductInitialBalance: "0", CreditLimit: "100000", CreditDebt: "30000",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, metadataUserID, &creditCard, true); err != nil {
		t.Fatalf("create credit card product from CSV metadata: %v", err)
	}
	var creditLimit, creditDebt string
	if err := database.QueryRow(context.Background(), "SELECT credit_limit::text,credit_debt::text FROM account_products WHERE id=$1", creditCard.ProductID).Scan(&creditLimit, &creditDebt); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, creditLimit, "100000")
	assertExchangeDecimal(t, creditDebt, "30000")
	creditProduct, err := scanProduct(database.QueryRow(context.Background(), productSelect+" WHERE p.user_id=$1 AND p.id=$2", metadataUserID, creditCard.ProductID))
	if err != nil { t.Fatalf("read imported credit product: %v", err) }
	assertExchangeDecimal(t, creditProduct.CreditDebt, "30000")
	assertExchangeDecimal(t, creditProduct.AvailableCredit, "70000")

	foreign := importCSVRow{
		BankName: "Т-Банк", ExternalAccountKey: "USD account|USD", AccountName: "USD account",
		AccountStructure: "foreign", Currency: "USD", InitialBalance: "250.00",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, metadataUserID, &foreign, true); err != nil {
		t.Fatalf("create foreign account: %v", err)
	}
	var foreignOpening string
	if err := database.QueryRow(context.Background(), "SELECT initial_balance::text FROM accounts WHERE id=$1", foreign.AccountID).Scan(&foreignOpening); err != nil {
		t.Fatal(err)
	}
	assertExchangeDecimal(t, foreignOpening, "250")
	if foreign.ProductID != 0 {
		t.Fatalf("foreign account must not have a product: %#v", foreign)
	}

	creditCashRow := importCSVRow{AccountID: importedAccountID, AccountStructure: "ordinary", Currency: "RUB", ProductID: creditProductID, ProductType: "credit_card"}
	if err := validateCSVCashMovementAccount(context.Background(), database, metadataUserID, &creditCashRow); err == nil {
		t.Fatal("CSV cash movement accepted a credit card")
	}
	foreignCashRow := importCSVRow{AccountID: foreign.AccountID, AccountStructure: "foreign", Currency: "USD"}
	if err := validateCSVCashMovementAccount(context.Background(), database, metadataUserID, &foreignCashRow); err == nil {
		t.Fatal("CSV cash movement accepted a foreign-currency account")
	}
	debitCashRow := importCSVRow{AccountID: standaloneAccountID, AccountStructure: "ordinary", Currency: "RUB", ProductID: standaloneProductID, ProductType: "debit_card"}
	if err := validateCSVCashMovementAccount(context.Background(), database, userID, &debitCashRow); err != nil {
		t.Fatalf("CSV cash movement rejected a RUB debit card: %v", err)
	}
	savingsCashRow := importCSVRow{AccountID: savingsAccountID, AccountStructure: "savings", Currency: "RUB"}
	if err := validateCSVCashMovementAccount(context.Background(), database, userID, &savingsCashRow); err == nil {
		t.Fatal("CSV cash movement accepted a savings account")
	}
	newAccountCashRow := importCSVRow{AccountName: "New RUB account", AccountStructure: "ordinary", Currency: "RUB", ProductName: "New debit", ProductType: "debit_card"}
	if err := validateCSVCashMovementAccount(context.Background(), database, userID, &newAccountCashRow); err != nil {
		t.Fatalf("CSV preview rejected a new RUB debit account: %v", err)
	}

	var archivedCSVAccountID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,status)
		VALUES($1,'Archived CSV account','savings',100,'RUB','savings','archived') RETURNING id
	`, userID).Scan(&archivedCSVAccountID); err != nil {
		t.Fatal(err)
	}
	archivedCSVRow := importCSVRow{AccountID: archivedCSVAccountID, AccountStructure: "savings", Currency: "RUB"}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &archivedCSVRow, false); err == nil {
		t.Fatal("CSV import accepted an archived account")
	}
	fractionalJPYRow := importCSVRow{
		BankName: "Example Bank", ExternalAccountKey: "JPY fractional", AccountName: "JPY fractional",
		AccountStructure: "foreign", Currency: "JPY", InitialBalance: "10.5",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &fractionalJPYRow, true); err == nil {
		t.Fatal("CSV import accepted a fractional JPY opening balance")
	}
	var jpyCSVAccountID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type)
		VALUES($1,'JPY CSV account','bank',100,'JPY','foreign') RETURNING id
	`, userID).Scan(&jpyCSVAccountID); err != nil {
		t.Fatal(err)
	}
	fractionalJPYTransaction := importCSVRow{AccountID: jpyCSVAccountID, Type: "expense", Amount: "1.5"}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &fractionalJPYTransaction, true); err == nil {
		t.Fatal("CSV import accepted a fractional JPY transaction amount")
	}

	var concurrentUserID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('CSV','Concurrent',$1,$2,'unused') RETURNING id
	`, "csvconcurrent"+suffix, "csvconcurrent"+suffix+"@example.com").Scan(&concurrentUserID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", concurrentUserID) }()
	barrier := &csvAccountLookupBarrier{release: make(chan struct{})}
	barrier.ready.Add(2)
	type concurrentResult struct { accountID, productID int64; err error }
	results := make(chan concurrentResult, 2)
	for i := 0; i < 2; i++ {
		go func() {
			tx, err := database.Begin(context.Background())
			if err != nil { results <- concurrentResult{err: err}; return }
			defer tx.Rollback(context.Background())
			row := importCSVRow{
				BankName: "Concurrent Bank", ExternalAccountKey: "csv-concurrent-" + suffix,
				AccountName: "Concurrent account", AccountStructure: "ordinary", Currency: "RUB",
				ProductName: "Concurrent debit", ProductType: "debit_card",
				InitialBalance: "0", ProductInitialBalance: "100", CreditLimit: "0", CreditDebt: "0",
			}
			db := &barrierCSVImportDB{csvImportDB: tx, barrier: barrier}
			err = resolveCSVAccountAndProduct(context.Background(), db, concurrentUserID, &row, true)
			if err == nil { err = tx.Commit(context.Background()) }
			results <- concurrentResult{accountID: row.AccountID, productID: row.ProductID, err: err}
		}()
	}
	barrier.ready.Wait()
	close(barrier.release)
	var first concurrentResult
	for i := 0; i < 2; i++ {
		result := <-results
		if result.err != nil { t.Fatalf("concurrent CSV import: %v", result.err) }
		if i == 0 { first = result } else if result.accountID != first.accountID || result.productID != first.productID {
			t.Fatalf("concurrent imports resolved different account/product pairs: %#v and %#v", first, result)
		}
	}
	var concurrentAccounts, concurrentProducts int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1 AND external_account_key=$2", concurrentUserID, "csv-concurrent-"+suffix).Scan(&concurrentAccounts); err != nil { t.Fatal(err) }
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM account_products WHERE user_id=$1 AND account_id=$2", concurrentUserID, first.accountID).Scan(&concurrentProducts); err != nil { t.Fatal(err) }
	if concurrentAccounts != 1 || concurrentProducts != 1 {
		t.Fatalf("concurrent CSV imports created accounts=%d products=%d, want one each", concurrentAccounts, concurrentProducts)
	}

	// Preview edits must be revalidated and then used by the confirm endpoint.
	editedCSV := fmt.Sprintf("date,title,type,amount,category,accountId,productId\n2026-11-29,Before edit,expense,10,Shopping,%d,%d\n", importedAccountID, importedProductID)
	editedPreview := csvImportEndpointRequest(t, database, token, editedCSV, "/api/import/preview")
	if editedPreview.Code != http.StatusOK { t.Fatalf("edited CSV preview: status %d, body %s", editedPreview.Code, editedPreview.Body.String()) }
	var editedPreviewData struct { Rows []importCSVRow `json:"rows"` }
	if err := json.Unmarshal(editedPreview.Body.Bytes(), &editedPreviewData); err != nil { t.Fatal(err) }
	if len(editedPreviewData.Rows) != 1 || len(editedPreviewData.Rows[0].Errors) != 0 { t.Fatalf("unexpected edited CSV preview: %#v", editedPreviewData.Rows) }
	editedPreviewData.Rows[0].Title = "After manual edit"
	editedPreviewData.Rows[0].Amount = "25.00"
	editedJSON, err := json.Marshal(editedPreviewData.Rows)
	if err != nil { t.Fatal(err) }
	editedImport := csvImportEditedRowsEndpointRequest(t, database, token, editedCSV, "/api/import/confirm", string(editedJSON))
	if editedImport.Code != http.StatusOK { t.Fatalf("confirm edited CSV rows: status %d, body %s", editedImport.Code, editedImport.Body.String()) }
	var editedTitle string
	var editedAmount string
	if err := database.QueryRow(context.Background(), "SELECT title,amount::text FROM transactions WHERE user_id=$1 AND title='After manual edit'", userID).Scan(&editedTitle, &editedAmount); err != nil { t.Fatalf("manual CSV edit was not imported: %v", err) }
	if editedTitle != "After manual edit" { t.Fatalf("imported title = %q", editedTitle) }
	assertExchangeDecimal(t, editedAmount, "25")

	var standardCSVUserID, premiumCSVUserID int64
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash)
		VALUES('CSV','Standard tier',$1,$2,'unused') RETURNING id
	`, "csvstandard"+suffix, "csvstandard"+suffix+"@example.test").Scan(&standardCSVUserID); err != nil { t.Fatal(err) }
	defer func() { _, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", standardCSVUserID) }()
	if err := database.QueryRow(context.Background(), `
		INSERT INTO users(first_name,last_name,username,email,password_hash,subscription_tier)
		VALUES('CSV','Premium tier',$1,$2,'unused','premium') RETURNING id
	`, "csvpremium"+suffix, "csvpremium"+suffix+"@example.test").Scan(&premiumCSVUserID); err != nil { t.Fatal(err) }
	defer func() { _, _ = database.Exec(context.Background(), "DELETE FROM users WHERE id=$1", premiumCSVUserID) }()

	for _, currency := range []string{"USD", "EUR"} {
		row := importCSVRow{AccountName: "Standard " + currency, AccountStructure: "foreign", Currency: currency, InitialBalance: "0"}
		if err := resolveCSVAccountAndProduct(context.Background(), database, standardCSVUserID, &row, true); err != nil {
			t.Fatalf("Standard CSV import rejected %s account: %v", currency, err)
		}
	}
	thirdStandardForeign := importCSVRow{AccountName: "Standard JPY", AccountStructure: "foreign", Currency: "JPY", InitialBalance: "0"}
	if err := resolveCSVAccountAndProduct(context.Background(), database, standardCSVUserID, &thirdStandardForeign, true); err == nil {
		t.Fatal("Standard CSV import accepted a third foreign account")
	}
	for _, currency := range []string{"USD", "EUR", "JPY", "CNY"} {
		row := importCSVRow{AccountName: "Premium " + currency, AccountStructure: "foreign", Currency: currency, InitialBalance: "0"}
		if err := resolveCSVAccountAndProduct(context.Background(), database, premiumCSVUserID, &row, true); err != nil {
			t.Fatalf("Premium CSV import rejected %s account: %v", currency, err)
		}
	}
	var premiumCSVAccounts, premiumCSVForeign int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*),COUNT(*) FILTER (WHERE structure_type='foreign') FROM accounts WHERE user_id=$1 AND status='active'", premiumCSVUserID).Scan(&premiumCSVAccounts, &premiumCSVForeign); err != nil { t.Fatal(err) }
	if premiumCSVAccounts != 4 || premiumCSVForeign != 4 {
		t.Fatalf("Premium CSV account import created total=%d foreign=%d, want four each", premiumCSVAccounts, premiumCSVForeign)
	}
}
