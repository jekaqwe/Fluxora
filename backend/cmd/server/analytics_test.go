package main

import "testing"

func TestSupportedAnalyticsCurrency(t *testing.T) {
	tests := []struct {
		currency string
		want     bool
	}{
		{currency: "RUB", want: true},
		{currency: "USD", want: true},
		{currency: "EUR", want: true},
		{currency: "JPY", want: false},
		{currency: "CNY", want: true},
		{currency: "", want: false},
		{currency: "usd", want: false},
		{currency: "GBP", want: false},
	}
	for _, test := range tests {
		if got := supportedAnalyticsCurrency(test.currency); got != test.want {
			t.Errorf("supportedAnalyticsCurrency(%q) = %v, want %v", test.currency, got, test.want)
		}
	}
}
