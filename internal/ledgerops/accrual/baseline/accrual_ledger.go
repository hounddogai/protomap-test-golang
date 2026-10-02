package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualLedgerStatus where a accrual ledger is in its life cycle.
type AccrualLedgerStatus string

const (
	AccrualLedgerStatusPlanned    AccrualLedgerStatus = "planned"
	AccrualLedgerStatusScheduled  AccrualLedgerStatus = "scheduled"
	AccrualLedgerStatusInProgress AccrualLedgerStatus = "in_progress"
	AccrualLedgerStatusCompleted  AccrualLedgerStatus = "completed"
	AccrualLedgerStatusCancelled  AccrualLedgerStatus = "cancelled"
)

// AccrualLedger is a accrual ledger as the accrual team keeps it.
type AccrualLedger struct {
	Code      string
	Label     string
	GraceDays int
	Minimum   float64
	UnitPrice float64
	Status    AccrualLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualLedger) IsTerminal() bool {
	switch a.Status {
	case AccrualLedgerStatusCancelled:
		return true
	}
	return false
}

func (a *AccrualLedger) CanMoveTo(next AccrualLedgerStatus) bool {
	switch a.Status {
	case AccrualLedgerStatusPlanned:
		return next == AccrualLedgerStatusCancelled
	case AccrualLedgerStatusScheduled:
		return next == AccrualLedgerStatusCompleted || next == AccrualLedgerStatusCancelled
	case AccrualLedgerStatusInProgress:
		return next == AccrualLedgerStatusCancelled
	case AccrualLedgerStatusCompleted:
		switch next {
		case AccrualLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualLedger) MoveTo(next AccrualLedgerStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual ledger %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual ledger", a.Code)
}

func (a *AccrualLedger) NetLoad() float64 {
	return math.Round((a.Minimum+float64(a.GraceDays))*100) / 100
}

func (a *AccrualLedger) Copy() *AccrualLedger {
	return &AccrualLedger{
		Code:      a.Code,
		Label:     a.Label,
		GraceDays: a.GraceDays,
		Minimum:   a.Minimum,
		UnitPrice: a.UnitPrice,
		Status:    a.Status,
	}
}

func (a *AccrualLedger) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualLedger starts a accrual ledger in status planned.
func NewAccrualLedger(code string, label string) *AccrualLedger {
	return &AccrualLedger{
		Code:      code,
		Label:     label,
		GraceDays: 0,
		Minimum:   0.0,
		UnitPrice: 0.0,
		Status:    AccrualLedgerStatusPlanned,
	}
}

// AccrualLedgerRule is a rule a accrual ledger must pass. Check returns its problems, or none.
type AccrualLedgerRule interface {
	Check(item *AccrualLedger) []string
}

type AccrualLedgerUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualLedgerRule = (*AccrualLedgerUnitPriceRangeRule)(nil)

func (a *AccrualLedgerUnitPriceRangeRule) Check(item *AccrualLedger) []string {
	value := item.UnitPrice
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualLedgerLabelLengthRule struct {
	MaxLength int
}

var _ AccrualLedgerRule = (*AccrualLedgerLabelLengthRule)(nil)

func (a *AccrualLedgerLabelLengthRule) Check(item *AccrualLedger) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualLedgerCodePrefixRule struct {
	Prefix string
}

var _ AccrualLedgerRule = (*AccrualLedgerCodePrefixRule)(nil)

func (a *AccrualLedgerCodePrefixRule) Check(item *AccrualLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualLedgerGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ AccrualLedgerRule = (*AccrualLedgerGraceDaysRangeRule)(nil)

func (a *AccrualLedgerGraceDaysRangeRule) Check(item *AccrualLedger) []string {
	value := item.GraceDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualLedgerMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualLedgerRule = (*AccrualLedgerMinimumRangeRule)(nil)

func (a *AccrualLedgerMinimumRangeRule) Check(item *AccrualLedger) []string {
	value := item.Minimum
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualLedgerAllowedLabelRule struct {
	Allowed []string
}

var _ AccrualLedgerRule = (*AccrualLedgerAllowedLabelRule)(nil)

func (a *AccrualLedgerAllowedLabelRule) Check(item *AccrualLedger) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

// AccrualLedgerValidator runs every rule of a accrual ledger.
type AccrualLedgerValidator struct {
	Rules []AccrualLedgerRule
}

func (a *AccrualLedgerValidator) Validate(item *AccrualLedger) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualLedgerValidator) RequireValid(item *AccrualLedger) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualLedgerValidator) ValidateAll(items []*AccrualLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualLedgerValidator() *AccrualLedgerValidator {
	return &AccrualLedgerValidator{
		Rules: []AccrualLedgerRule{
			&AccrualLedgerUnitPriceRangeRule{Min: 5.0, Max: 2737.9},
			&AccrualLedgerLabelLengthRule{MaxLength: 64},
			&AccrualLedgerCodePrefixRule{Prefix: "X"},
			&AccrualLedgerGraceDaysRangeRule{Min: 80, Max: 1000},
			&AccrualLedgerMinimumRangeRule{Min: 7.7, Max: 4677.6},
			&AccrualLedgerAllowedLabelRule{Allowed: []string{}},
		},
	}
}

// AccrualLedgerView how screens and exports show a accrual ledger.
type AccrualLedgerView struct {
	Code        string
	Label       string
	GraceDays   string
	Minimum     string
	UnitPrice   string
	StatusLabel string
}

func ToAccrualLedgerView(item *AccrualLedger) *AccrualLedgerView {
	return &AccrualLedgerView{
		Code:        item.Code,
		Label:       item.Label,
		GraceDays:   strconv.Itoa(item.GraceDays),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualLedgerViews(items []*AccrualLedger) []*AccrualLedgerView {
	views := []*AccrualLedgerView{}
	for _, item := range items {
		views = append(views, ToAccrualLedgerView(item))
	}
	return views
}

func SumAccrualLedgerView(view *AccrualLedgerView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedGraceDays) + parsedMinimum + parsedUnitPrice, nil
}

func MergeAccrualLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AccrualLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.85
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
