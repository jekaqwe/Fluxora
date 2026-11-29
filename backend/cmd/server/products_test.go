package main

import "testing"

func TestValidateProductAcceptsDecimalZeroValues(t *testing.T) {
	debit := productPayload{
		AccountID: 1, Name: "Debit", Type: "debit_card",
		InitialBalance: "0.00", CreditLimit: "0.00", CreditDebt: "0.00",
	}
	if message := validateProduct(&debit); message != "" {
		t.Fatalf("decimal zero values should be accepted for debit products: %s", message)
	}

	credit := productPayload{
		AccountID: 1, Name: "Credit", Type: "credit_card",
		InitialBalance: "0.00", CreditLimit: "100000.00", CreditDebt: "30000.00",
	}
	if message := validateProduct(&credit); message != "" {
		t.Fatalf("decimal zero opening balance should be accepted for credit products: %s", message)
	}
}

func TestValidateProductRejectsNonZeroCreditFieldsOnDebit(t *testing.T) {
	debit := productPayload{
		AccountID: 1, Name: "Debit", Type: "debit_card",
		InitialBalance: "0", CreditLimit: "0.01", CreditDebt: "0",
	}
	if message := validateProduct(&debit); message == "" {
		t.Fatal("debit product must reject a non-zero credit limit")
	}
}

func TestValidateProductRejectsCreditDebtAboveLimit(t *testing.T) {
	credit := productPayload{AccountID: 1, Name: "Credit", Type: "credit_card", InitialBalance: "0", CreditLimit: "100000", CreditDebt: "100000.01"}
	if message := validateProduct(&credit); message == "" { t.Fatal("credit debt above limit must be rejected") }
}

func TestCreditDebtWithinLimitIncludesTransactionHistory(t *testing.T) {
	tests := []struct {
		name, debt, limit, net string
		want bool
	}{
		{name: "history remains within limit", debt: "30000", limit: "100000", net: "50000", want: true},
		{name: "history pushes debt above limit", debt: "60000", limit: "100000", net: "50000", want: false},
		{name: "decimal boundary is accepted", debt: "99999.99", limit: "100000", net: "0.01", want: true},
		{name: "negative effective debt is rejected", debt: "100", limit: "1000", net: "-101", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := creditDebtWithinLimit(test.debt, test.limit, test.net); got != test.want {
				t.Fatalf("creditDebtWithinLimit(%q, %q, %q) = %v, want %v", test.debt, test.limit, test.net, got, test.want)
			}
		})
	}
}
