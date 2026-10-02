// Package money holds amounts of money in minor units, with their currency.
package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Amount is an amount of money. Arithmetic refuses to mix currencies.
type Amount struct {
	// Minor units, such as cents.
	Units int
	// ISO 4217 code.
	Currency string
}

func (a *Amount) Plus(other *Amount) (*Amount, error) {
	if a.Currency != other.Currency {
		return nil, fmt.Errorf("cannot add %v to %v", other.Currency, a.Currency)
	}
	return &Amount{Units: a.Units + other.Units, Currency: a.Currency}, nil
}

func (a *Amount) Minus(other *Amount) (*Amount, error) {
	if a.Currency != other.Currency {
		return nil, fmt.Errorf("cannot subtract %v from %v", other.Currency, a.Currency)
	}
	return &Amount{Units: a.Units - other.Units, Currency: a.Currency}, nil
}

func (a *Amount) Scaled(factor float64) *Amount {
	units := int(math.Floor(float64(a.Units)*factor + 0.5))
	return &Amount{Units: units, Currency: a.Currency}
}

func (a *Amount) IsZero() bool {
	return a.Units == 0
}

func (a *Amount) Format() string {
	major := a.Units / 100
	minor := max(a.Units%100, -(a.Units % 100))
	return fmt.Sprintf("%v %v.%v", a.Currency, major, strings.Repeat("0", max(0, 2-len(strconv.Itoa(minor))))+strconv.Itoa(minor))
}

func (a *Amount) Split(count int) []*Amount {
	shares := []*Amount{}
	if count <= 0 {
		return shares
	}
	base := a.Units / count
	rest := a.Units % count
	for i := range count {
		units := base
		if i < rest {
			units += 1
		}
		shares = append(shares, &Amount{Units: units, Currency: a.Currency})
	}
	return shares
}

func Of(units int, currency string) *Amount {
	return &Amount{Units: units, Currency: strings.ToUpper(strings.TrimSpace(currency))}
}

func Total(amounts []*Amount, currency string) (*Amount, error) {
	sum := Of(0, currency)
	for _, item := range amounts {
		next, err := sum.Plus(item)
		if err != nil {
			return nil, fmt.Errorf("total: %w", err)
		}
		sum = next
	}
	return sum, nil
}
