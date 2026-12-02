package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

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
			name: "JPY to RUB deducts RUB fee after conversion",
			sourceAmount: "2000", bankFee: "500.00", rate: "0.5000000000",
			sourceCurrency: "JPY", destinationCurrency: "RUB", want: "500.00",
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

func TestCalculateCrossCurrencyExchangeDestination(t *testing.T) {
	tests := []struct {
		name, amount, fee, sourceRate, destinationRate, sourceCurrency, destinationCurrency, want string
		wantError bool
	}{
		{
			name: "USD to EUR deducts RUB fee before destination conversion",
			amount: "100", fee: "90", sourceRate: "90", destinationRate: "100",
			sourceCurrency: "USD", destinationCurrency: "EUR", want: "89.10",
		},
		{
			name: "RUB to JPY rounds to whole yen",
			amount: "1000", fee: "100", sourceRate: "1", destinationRate: "0.5",
			sourceCurrency: "RUB", destinationCurrency: "JPY", want: "1800",
		},
		{
			name: "JPY to USD uses RUB value of both currencies",
			amount: "2000", fee: "50", sourceRate: "0.5", destinationRate: "100",
			sourceCurrency: "JPY", destinationCurrency: "USD", want: "9.50",
		},
		{
			name: "RUB commission cannot consume converted amount",
			amount: "10", fee: "1000", sourceRate: "90", destinationRate: "100",
			sourceCurrency: "USD", destinationCurrency: "EUR", wantError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := calculateExchangeDestinationWithRates(
				test.amount, test.fee, test.sourceRate, test.destinationRate,
				test.sourceCurrency, test.destinationCurrency,
			)
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, wantError = %v", err, test.wantError)
			}
			if err == nil && got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestGetCBRExchangeSnapshotFetchesOneConsistentRateSet(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"Date":"2026-12-01T00:00:00+03:00","Valute":{"USD":{"Nominal":1,"Value":90.00},"EUR":{"Nominal":1,"Value":100.00}}}`)
	}))
	defer server.Close()
	previousURL := cbrDailyRatesURL
	cbrRatesCacheMu.Lock()
	previousCache := cbrRatesCache
	cbrRatesCache = struct { url string; fetchedAt time.Time; rates map[string]string; date string }{}
	cbrRatesCacheMu.Unlock()
	cbrDailyRatesURL = server.URL
	defer func() { cbrDailyRatesURL = previousURL; cbrRatesCacheMu.Lock(); cbrRatesCache = previousCache; cbrRatesCacheMu.Unlock() }()

	snapshot, err := getCBRExchangeSnapshot(context.Background(), "USD", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("CBR requests = %d, want one shared daily snapshot", requests)
	}
	if snapshot.RateDate != "2026-12-01" {
		t.Fatalf("rate date = %q", snapshot.RateDate)
	}
	if snapshot.SourceRateRUB != "90.0000000000" || snapshot.DestinationRateRUB != "100.0000000000" {
		t.Fatalf("unexpected CBR reference rates: %#v", snapshot)
	}
	if snapshot.Rate != "0.9000000000" {
		t.Fatalf("cross rate = %q, want 0.9000000000", snapshot.Rate)
	}
}
