// Package exception holds the allocation exception records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationExceptionStatus where a allocation exception is in its life cycle.
type AllocationExceptionStatus string

const (
	AllocationExceptionStatusDraft     AllocationExceptionStatus = "draft"
	AllocationExceptionStatusPending   AllocationExceptionStatus = "pending"
	AllocationExceptionStatusActive    AllocationExceptionStatus = "active"
	AllocationExceptionStatusSuspended AllocationExceptionStatus = "suspended"
	AllocationExceptionStatusClosed    AllocationExceptionStatus = "closed"
)

// AllocationException is one allocation exception, with what the planners need to act on it.
type AllocationException struct {
	Code      string
	Name      string
	Category  string
	Label     string
	Phone     string
	Segment   string
	Active    bool
	ListPrice float64
	Summary   string
	Weight    float64
	Brand     string
	Status    AllocationExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationException) IsTerminal() bool {
	switch a.Status {
	case AllocationExceptionStatusClosed:
		return true
	}
	return false
}

func (a *AllocationException) CanMoveTo(next AllocationExceptionStatus) bool {
	switch a.Status {
	case AllocationExceptionStatusDraft:
		return next == AllocationExceptionStatusClosed
	case AllocationExceptionStatusPending:
		return next == AllocationExceptionStatusSuspended || next == AllocationExceptionStatusClosed
	case AllocationExceptionStatusActive:
		return next == AllocationExceptionStatusClosed
	case AllocationExceptionStatusSuspended:
		switch next {
		case AllocationExceptionStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationException) MoveTo(next AllocationExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AllocationException) NetLoad() float64 {
	return math.Round((a.Weight-a.ListPrice)*100) / 100
}

func (a *AllocationException) Copy() *AllocationException {
	return &AllocationException{
		Code:      a.Code,
		Name:      a.Name,
		Category:  a.Category,
		Label:     a.Label,
		Phone:     a.Phone,
		Segment:   a.Segment,
		Active:    a.Active,
		ListPrice: a.ListPrice,
		Summary:   a.Summary,
		Weight:    a.Weight,
		Brand:     a.Brand,
		Status:    a.Status,
	}
}

func (a *AllocationException) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAllocationException starts a allocation exception in status draft.
func NewAllocationException(code string, name string) *AllocationException {
	return &AllocationException{
		Code:      code,
		Name:      name,
		Category:  "",
		Label:     "",
		Phone:     "",
		Segment:   "",
		Active:    false,
		ListPrice: 0.0,
		Summary:   "",
		Weight:    0.0,
		Brand:     "",
		Status:    AllocationExceptionStatusDraft,
	}
}

// AllocationExceptionRule is a rule a allocation exception must pass. Check returns its problems, or none.
type AllocationExceptionRule interface {
	Check(item *AllocationException) []string
}

type AllocationExceptionActiveGuardRule struct {
	Limit float64
}

var _ AllocationExceptionRule = (*AllocationExceptionActiveGuardRule)(nil)

func (a *AllocationExceptionActiveGuardRule) Check(item *AllocationException) []string {
	if item.Active && item.ListPrice > a.Limit {
		return []string{fmt.Sprintf("list price %v exceeds %v while active", item.ListPrice, a.Limit)}
	}
	return []string{}
}

type AllocationExceptionAllowedPhoneRule struct {
	Allowed []string
}

var _ AllocationExceptionRule = (*AllocationExceptionAllowedPhoneRule)(nil)

func (a *AllocationExceptionAllowedPhoneRule) Check(item *AllocationException) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is duplicated", item.Phone)}
	}
	return []string{}
}

type AllocationExceptionListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationExceptionRule = (*AllocationExceptionListPriceRangeRule)(nil)

func (a *AllocationExceptionListPriceRangeRule) Check(item *AllocationException) []string {
	value := item.ListPrice
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, a.Max))
	}
	return problems
}

// AllocationExceptionValidator runs every rule of a allocation exception.
type AllocationExceptionValidator struct {
	Rules []AllocationExceptionRule
}

func (a *AllocationExceptionValidator) Validate(item *AllocationException) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationExceptionValidator) RequireValid(item *AllocationException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationExceptionValidator) ValidateAll(items []*AllocationException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationExceptionValidator() *AllocationExceptionValidator {
	return &AllocationExceptionValidator{
		Rules: []AllocationExceptionRule{
			&AllocationExceptionActiveGuardRule{Limit: 0.3},
			&AllocationExceptionAllowedPhoneRule{Allowed: []string{"capped", "batched", "strict"}},
			&AllocationExceptionListPriceRangeRule{Min: 6.5, Max: 3797.7},
		},
	}
}

// AllocationExceptionAdjuster is one step of the allocation exception calculation.
type AllocationExceptionAdjuster interface {
	Describe() string
	Adjust(item *AllocationException, value float64) float64
}

type RoundingAllocationExceptionAdjuster struct {
	Step float64
}

var _ AllocationExceptionAdjuster = (*RoundingAllocationExceptionAdjuster)(nil)

func (r *RoundingAllocationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationExceptionAdjuster) Adjust(item *AllocationException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAllocationExceptionAdjuster struct {
	Minimum float64
}

var _ AllocationExceptionAdjuster = (*MinimumAllocationExceptionAdjuster)(nil)

func (m *MinimumAllocationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationExceptionAdjuster) Adjust(item *AllocationException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAllocationExceptionAdjuster struct {
	Percent float64
}

var _ AllocationExceptionAdjuster = (*PercentAllocationExceptionAdjuster)(nil)

func (p *PercentAllocationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationExceptionAdjuster) Adjust(item *AllocationException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAllocationExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationExceptionAdjuster = (*FlaggedAllocationExceptionAdjuster)(nil)

func (f *FlaggedAllocationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationExceptionAdjuster) Adjust(item *AllocationException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AllocationExceptionEngine runs the allocation exception steps in order and keeps a trace of each.
type AllocationExceptionEngine struct {
	Steps   []AllocationExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationExceptionEngine) Compute(item *AllocationException) float64 {
	current := item.NetLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationExceptionEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationExceptionEngine) EvaluateAll(items []*AllocationException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAllocationExceptionEngine(flagsValue *flags.Registry) *AllocationExceptionEngine {
	return &AllocationExceptionEngine{
		Steps: []AllocationExceptionAdjuster{
			&RoundingAllocationExceptionAdjuster{Step: 5.0},
			&MinimumAllocationExceptionAdjuster{Minimum: 8.6},
			&PercentAllocationExceptionAdjuster{Percent: 21.9},
			&FlaggedAllocationExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-exception-regional",
				Percent: -0.2,
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 60370.4,
	}
}

// AllocationExceptionView how screens and exports show a allocation exception.
type AllocationExceptionView struct {
	Code          string
	Name          string
	Category      string
	LabelText     string
	PhoneText     string
	Segment       string
	Active        string
	ListPriceText string
	Summary       string
	WeightText    string
	Brand         string
	StatusLabel   string
}

func ToAllocationExceptionView(item *AllocationException) *AllocationExceptionView {
	return &AllocationExceptionView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 80),
		Category:      item.Category,
		LabelText:     item.Label,
		PhoneText:     item.Phone,
		Segment:       item.Segment,
		Active:        fmt.Sprintf("%v", item.Active),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Summary:       item.Summary,
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Brand:         item.Brand,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationExceptionViews(items []*AllocationException) []*AllocationExceptionView {
	views := []*AllocationExceptionView{}
	for _, item := range items {
		views = append(views, ToAllocationExceptionView(item))
	}
	return views
}

func SumAllocationExceptionView(view *AllocationExceptionView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedListPrice + parsedWeight, nil
}

// ClassifyAllocationException names the band a allocation exception score falls in.
func ClassifyAllocationException(score float64) string {
	if score < 7.5 {
		return "ok"
	}
	if score < 28.2 {
		return "watch"
	}
	if score < 60.7 {
		return "high"
	}
	if score < 90.9 {
		return "elevated"
	}
	return "low"
}

// NormalizeAllocationExceptionCode puts a allocation exception code in its canonical AE- form.
func NormalizeAllocationExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AE-") {
		return clean
	}
	return fmt.Sprintf("AE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AllocationExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
