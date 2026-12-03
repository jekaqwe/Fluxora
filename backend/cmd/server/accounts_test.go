package main

import ("testing"; "time")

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

func TestAccountLimitsForTier(t *testing.T) {
	tests := []struct {
		name string
		tier string
		want accountLimits
	}{
		{
			name: "standard",
			tier: "standard",
			want: accountLimits{Total: 5, Ordinary: 2, Savings: 1, Foreign: 2},
		},
		{
			name: "premium",
			tier: "premium",
			want: accountLimits{Total: 7, Ordinary: 2, Savings: 1, Foreign: 4},
		},
		{
			name: "unknown tier safely falls back to standard",
			tier: "unexpected",
			want: accountLimits{Total: 5, Ordinary: 2, Savings: 1, Foreign: 2},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := accountLimitsForTier(test.tier); got != test.want {
				t.Fatalf("accountLimitsForTier(%q) = %+v, want %+v", test.tier, got, test.want)
			}
		})
	}
}

func TestPremiumPromoActiveAt(t *testing.T) {
	msk := time.FixedZone("MSK", 3*60*60)
	tests := []struct { name string; at time.Time; want bool }{
		{"before launch", time.Date(2026, 12, 6, 23, 59, 59, 0, msk), false},
		{"launch instant", time.Date(2026, 12, 7, 0, 0, 0, 0, msk), true},
		{"last day", time.Date(2026, 12, 14, 23, 59, 59, 0, msk), true},
		{"after campaign", time.Date(2026, 12, 15, 0, 0, 0, 0, msk), false},
	}
	for _, tt := range tests { t.Run(tt.name, func(t *testing.T) {
		if got := premiumPromoActiveAt(tt.at); got != tt.want { t.Fatalf("premiumPromoActiveAt()=%v want %v", got, tt.want) }
	}) }
}
