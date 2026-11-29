package main

import "testing"

func TestAccountBalanceNonNegative(t *testing.T) {
	tests := []struct {
		name, initial, delta string
		want bool
	}{
		{name: "positive balance", initial: "1000.00", delta: "-250.00", want: true},
		{name: "zero boundary", initial: "250.00", delta: "-250.00", want: true},
		{name: "negative after edit", initial: "249.99", delta: "-250.00", want: false},
		{name: "incoming history", initial: "0", delta: "125.50", want: true},
		{name: "invalid initial amount", initial: "invalid", delta: "0", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := accountBalanceNonNegative(test.initial, test.delta); got != test.want {
				t.Fatalf("accountBalanceNonNegative(%q, %q) = %v, want %v", test.initial, test.delta, got, test.want)
			}
		})
	}
}
