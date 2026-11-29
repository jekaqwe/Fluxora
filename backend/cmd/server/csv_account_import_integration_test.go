package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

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

	row := importCSVRow{
		BankName: "Т-Банк", ExternalAccountKey: "Black|RUB", AccountName: "Black",
		AccountStructure: "ordinary", Currency: "RUB", InitialBalance: "1000.00",
		ProductName: "Основная карта", ProductType: "debit_card",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &row, true); err != nil {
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
	if bankName != "Т-Банк" || externalKey != "Black|RUB" || structure != "ordinary" || currency != "RUB" {
		t.Fatalf("unexpected saved account identity: bank=%q key=%q structure=%q currency=%q", bankName, externalKey, structure, currency)
	}

	repeated := importCSVRow{
		BankName: "Т-Банк", ExternalAccountKey: "Black|RUB", AccountName: "Black",
		AccountStructure: "ordinary", Currency: "RUB", InitialBalance: "1000.00",
		ProductName: "Основная карта", ProductType: "debit_card",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &repeated, true); err != nil {
		t.Fatalf("repeat import should resolve existing account and product: %v", err)
	}
	if repeated.AccountID != firstAccountID || repeated.ProductID != firstProductID {
		t.Fatalf("repeat import created duplicates: first=(%d,%d), repeated=(%d,%d)", firstAccountID, firstProductID, repeated.AccountID, repeated.ProductID)
	}
	var accountCount, productCount int
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM accounts WHERE user_id=$1", userID).Scan(&accountCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(context.Background(), "SELECT COUNT(*) FROM account_products WHERE user_id=$1", userID).Scan(&productCount); err != nil {
		t.Fatal(err)
	}
	if accountCount != 1 || productCount != 1 {
		t.Fatalf("repeat import created duplicates: accounts=%d products=%d", accountCount, productCount)
	}

	foreign := importCSVRow{
		BankName: "Т-Банк", ExternalAccountKey: "USD account|USD", AccountName: "USD account",
		AccountStructure: "foreign", Currency: "USD", InitialBalance: "250.00",
	}
	if err := resolveCSVAccountAndProduct(context.Background(), database, userID, &foreign, true); err != nil {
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
}
