package main

import "testing"

func TestCalculateExchangeDestination(t *testing.T) {
	tests := []struct {
		name, sourceAmount, bankFee, rate, sourceCurrency, destinationCurrency, want string
		wantError bool
	}{
		{
			name: "RUB to USD fee is deducted before conversion",
			sourceAmount: "100000.00", bankFee: "500.00", rate: "80.0000000000",
			sourceCurrency: "RUB", destinationCurrency: "USD", want: "1243.75",
		},
		{
			name: "USD to RUB fee is deducted after conversion",
			sourceAmount: "100.00", bankFee: "500.00", rate: "80.0000000000",
			sourceCurrency: "USD", destinationCurrency: "RUB", want: "7500.00",
		},
		{
			name: "JPY to RUB requires integer source and deducts fee after conversion",
			sourceAmount: "100", bankFee: "500.00", rate: "0.5000000000",
			sourceCurrency: "JPY", destinationCurrency: "RUB", want: "0.00", wantError: true,
		},
		{
			name: "fee cannot consume whole RUB amount",
			sourceAmount: "100.00", bankFee: "100.00", rate: "80.0000000000",
			sourceCurrency: "RUB", destinationCurrency: "USD", wantError: true,
		},
		{
			name: "JPY is rounded to whole units",
			sourceAmount: "1000.00", bankFee: "0.00", rate: "0.5000000000",
			sourceCurrency: "RUB", destinationCurrency: "JPY", want: "2000",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := calculateExchangeDestination(test.sourceAmount, test.bankFee, test.rate, test.sourceCurrency, test.destinationCurrency)
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, wantError = %v", err, test.wantError)
			}
			if err == nil && got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestHasNonZeroFraction(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{value: "100", want: false},
		{value: "100.00", want: false},
		{value: "100.01", want: true},
		{value: "0,10", want: true},
		{value: "0,00", want: false},
	}
	for _, test := range tests {
		if got := hasNonZeroFraction(test.value); got != test.want {
			t.Errorf("hasNonZeroFraction(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}
