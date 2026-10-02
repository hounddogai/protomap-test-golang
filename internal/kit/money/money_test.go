package money

import (
	"testing"
)

func TestSplitsWithoutLosingACent(t *testing.T) {
	total := Of(1001, "usd")
	shares := total.Split(3)
	if got, want := len(shares), 3; got != want {
		t.Errorf("shares: got %v, want %v", got, want)
	}
	if got, want := shares[0].Units, 334; got != want {
		t.Errorf("first share: got %v, want %v", got, want)
	}
	if got, want := total.Currency, "USD"; got != want {
		t.Errorf("currency: got %v, want %v", got, want)
	}
}

func TestRefusesToMixCurrencies(t *testing.T) {
	euros := Of(100, "EUR")
	if _, err := euros.Plus(Of(5, "USD")); err == nil {
		t.Errorf("expected adding dollars to euros to fail")
	}
}
