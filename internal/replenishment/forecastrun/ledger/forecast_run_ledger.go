// Package ledger holds the forecast run ledger records of replenishment's forecast run work, and the rules,
// stores, and calculations around them.
package ledger

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunLedgerStatus where a forecast run ledger is in its life cycle.
type ForecastRunLedgerStatus string

const (
	ForecastRunLedgerStatusCreated   ForecastRunLedgerStatus = "created"
	ForecastRunLedgerStatusValidated ForecastRunLedgerStatus = "validated"
	ForecastRunLedgerStatusPublished ForecastRunLedgerStatus = "published"
	ForecastRunLedgerStatusRetired   ForecastRunLedgerStatus = "retired"
)

// ForecastRunLedger is a forecast run ledger as the forecast run team keeps it.
type ForecastRunLedger struct {
	Code     string
	Title    string
	Score    float64
	Ceiling  float64
	Source   string
	OwnerID  string
	Name     string
	Discount float64
	Status   ForecastRunLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunLedger) IsTerminal() bool {
	switch f.Status {
	case ForecastRunLedgerStatusRetired:
		return true
	}
	return false
}

func (f *ForecastRunLedger) CanMoveTo(next ForecastRunLedgerStatus) bool {
	switch f.Status {
	case ForecastRunLedgerStatusCreated:
		return next == ForecastRunLedgerStatusPublished
	case ForecastRunLedgerStatusValidated:
		return next == ForecastRunLedgerStatusPublished || next == ForecastRunLedgerStatusRetired
	case ForecastRunLedgerStatusPublished:
		return next == ForecastRunLedgerStatusRetired
	}
	return false
}

func (f *ForecastRunLedger) MoveTo(next ForecastRunLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunLedger) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *ForecastRunLedger) WeightedVolume() float64 {
	return math.Round((f.Score+f.Ceiling)*100) / 100
}

func (f *ForecastRunLedger) Copy() *ForecastRunLedger {
	return &ForecastRunLedger{
		Code:     f.Code,
		Title:    f.Title,
		Score:    f.Score,
		Ceiling:  f.Ceiling,
		Source:   f.Source,
		OwnerID:  f.OwnerID,
		Name:     f.Name,
		Discount: f.Discount,
		Status:   f.Status,
	}
}

func (f *ForecastRunLedger) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewForecastRunLedger starts a forecast run ledger in status created.
func NewForecastRunLedger(code string, title string) *ForecastRunLedger {
	return &ForecastRunLedger{
		Code:     code,
		Title:    title,
		Score:    0.0,
		Ceiling:  0.0,
		Source:   "",
		OwnerID:  "",
		Name:     "",
		Discount: 0.0,
		Status:   ForecastRunLedgerStatusCreated,
	}
}

// ForecastRunLedgerRule is a rule a forecast run ledger must pass. Check returns its problems, or none.
type ForecastRunLedgerRule interface {
	Check(item *ForecastRunLedger) []string
}

type ForecastRunLedgerCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunLedgerRule = (*ForecastRunLedgerCodeLengthRule)(nil)

func (f *ForecastRunLedgerCodeLengthRule) Check(item *ForecastRunLedger) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunLedgerOwnerIDLengthRule struct {
	MaxLength int
}

var _ ForecastRunLedgerRule = (*ForecastRunLedgerOwnerIDLengthRule)(nil)

func (f *ForecastRunLedgerOwnerIDLengthRule) Check(item *ForecastRunLedger) []string {
	size := len(item.OwnerID)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunLedgerCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunLedgerRule = (*ForecastRunLedgerCodePrefixRule)(nil)

func (f *ForecastRunLedgerCodePrefixRule) Check(item *ForecastRunLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunLedgerSourceLengthRule struct {
	MaxLength int
}

var _ ForecastRunLedgerRule = (*ForecastRunLedgerSourceLengthRule)(nil)

func (f *ForecastRunLedgerSourceLengthRule) Check(item *ForecastRunLedger) []string {
	size := len(item.Source)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// ForecastRunLedgerValidator runs every rule of a forecast run ledger.
type ForecastRunLedgerValidator struct {
	Rules []ForecastRunLedgerRule
}

func (f *ForecastRunLedgerValidator) Validate(item *ForecastRunLedger) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (f *ForecastRunLedgerValidator) RequireValid(item *ForecastRunLedger) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunLedgerValidator) ValidateAll(items []*ForecastRunLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunLedgerValidator() *ForecastRunLedgerValidator {
	return &ForecastRunLedgerValidator{
		Rules: []ForecastRunLedgerRule{
			&ForecastRunLedgerCodeLengthRule{MaxLength: 64},
			&ForecastRunLedgerOwnerIDLengthRule{MaxLength: 64},
			&ForecastRunLedgerCodePrefixRule{Prefix: "OPS"},
			&ForecastRunLedgerSourceLengthRule{MaxLength: 32},
		},
	}
}

// ForecastRunLedgerBudgetFit counts how many amounts fit in a budget of 90826.0, in order.
func ForecastRunLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90826.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ForecastRunLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeForecastRunLedgerCode puts a forecast run ledger code in its canonical FRL- form.
func NormalizeForecastRunLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRL-") {
		return clean
	}
	return fmt.Sprintf("FRL-%v", strings.ReplaceAll(clean, " ", "-"))
}
