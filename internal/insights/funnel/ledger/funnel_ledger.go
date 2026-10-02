// Package ledger holds the funnel ledger records of insights's funnel work, and the rules, stores, and
// calculations around them.
package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelLedgerStatus where a funnel ledger is in its life cycle.
type FunnelLedgerStatus string

const (
	FunnelLedgerStatusOpen     FunnelLedgerStatus = "open"
	FunnelLedgerStatusInReview FunnelLedgerStatus = "in_review"
	FunnelLedgerStatusResolved FunnelLedgerStatus = "resolved"
	FunnelLedgerStatusReopened FunnelLedgerStatus = "reopened"
	FunnelLedgerStatusArchived FunnelLedgerStatus = "archived"
)

// FunnelLedger is a funnel ledger as the funnel team keeps it.
type FunnelLedger struct {
	Code      string
	Title     string
	Reviewer  string
	Amount    float64
	GraceDays int
	Summary   string
	TaxCode   string
	Limit     int
	SKU       string
	Status    FunnelLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelLedger) IsTerminal() bool {
	switch f.Status {
	case FunnelLedgerStatusArchived:
		return true
	}
	return false
}

func (f *FunnelLedger) CanMoveTo(next FunnelLedgerStatus) bool {
	switch f.Status {
	case FunnelLedgerStatusOpen:
		switch next {
		case FunnelLedgerStatusInReview:
			return true
		}
		return false
	case FunnelLedgerStatusInReview:
		return next == FunnelLedgerStatusResolved || next == FunnelLedgerStatusReopened
	case FunnelLedgerStatusResolved:
		return next == FunnelLedgerStatusArchived
	case FunnelLedgerStatusReopened:
		switch next {
		case FunnelLedgerStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelLedger) MoveTo(next FunnelLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelLedger) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FunnelLedger) ProjectedLoad() float64 {
	return math.Round((f.Amount+float64(f.GraceDays))*100) / 100
}

func (f *FunnelLedger) Copy() *FunnelLedger {
	return &FunnelLedger{
		Code:      f.Code,
		Title:     f.Title,
		Reviewer:  f.Reviewer,
		Amount:    f.Amount,
		GraceDays: f.GraceDays,
		Summary:   f.Summary,
		TaxCode:   f.TaxCode,
		Limit:     f.Limit,
		SKU:       f.SKU,
		Status:    f.Status,
	}
}

func (f *FunnelLedger) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelLedger starts a funnel ledger in status open.
func NewFunnelLedger(code string, title string) *FunnelLedger {
	return &FunnelLedger{
		Code:      code,
		Title:     title,
		Reviewer:  "",
		Amount:    0.0,
		GraceDays: 0,
		Summary:   "",
		TaxCode:   "",
		Limit:     0,
		SKU:       "",
		Status:    FunnelLedgerStatusOpen,
	}
}

// FunnelLedgerRule is a rule a funnel ledger must pass. Check returns its problems, or none.
type FunnelLedgerRule interface {
	Check(item *FunnelLedger) []string
}

type FunnelLedgerGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ FunnelLedgerRule = (*FunnelLedgerGraceDaysRangeRule)(nil)

func (f *FunnelLedgerGraceDaysRangeRule) Check(item *FunnelLedger) []string {
	value := item.GraceDays
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelLedgerTitleLengthRule struct {
	MaxLength int
}

var _ FunnelLedgerRule = (*FunnelLedgerTitleLengthRule)(nil)

func (f *FunnelLedgerTitleLengthRule) Check(item *FunnelLedger) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelLedgerRequiredCodeRule struct {
	Message string
}

var _ FunnelLedgerRule = (*FunnelLedgerRequiredCodeRule)(nil)

func (f *FunnelLedgerRequiredCodeRule) Check(item *FunnelLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelLedgerLimitRangeRule struct {
	Min int
	Max int
}

var _ FunnelLedgerRule = (*FunnelLedgerLimitRangeRule)(nil)

func (f *FunnelLedgerLimitRangeRule) Check(item *FunnelLedger) []string {
	value := item.Limit
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelLedgerRequiredReviewerRule struct {
	Message string
}

var _ FunnelLedgerRule = (*FunnelLedgerRequiredReviewerRule)(nil)

func (f *FunnelLedgerRequiredReviewerRule) Check(item *FunnelLedger) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelLedgerRequiredTitleRule struct {
	Message string
}

var _ FunnelLedgerRule = (*FunnelLedgerRequiredTitleRule)(nil)

func (f *FunnelLedgerRequiredTitleRule) Check(item *FunnelLedger) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FunnelLedgerValidator runs every rule of a funnel ledger.
type FunnelLedgerValidator struct {
	Rules []FunnelLedgerRule
}

func (f *FunnelLedgerValidator) Validate(item *FunnelLedger) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelLedgerValidator) RequireValid(item *FunnelLedger) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelLedgerValidator) ValidateAll(items []*FunnelLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelLedgerValidator() *FunnelLedgerValidator {
	return &FunnelLedgerValidator{
		Rules: []FunnelLedgerRule{
			&FunnelLedgerGraceDaysRangeRule{Min: 32, Max: 32},
			&FunnelLedgerTitleLengthRule{MaxLength: 120},
			&FunnelLedgerRequiredCodeRule{Message: "funnel ledger needs a value"},
			&FunnelLedgerLimitRangeRule{Min: 16, Max: 32},
			&FunnelLedgerRequiredReviewerRule{Message: "funnel ledger needs an entry"},
			&FunnelLedgerRequiredTitleRule{Message: "funnel ledger needs this field"},
		},
	}
}

// FunnelLedgerModifier is one step of the funnel ledger calculation.
type FunnelLedgerModifier interface {
	Describe() string
	Adjust(item *FunnelLedger, value float64) float64
}

type TitleFunnelLedgerAdjuster struct {
	Factors map[string]float64
}

var _ FunnelLedgerModifier = (*TitleFunnelLedgerAdjuster)(nil)

func (tfla *TitleFunnelLedgerAdjuster) Describe() string {
	return "by title"
}

func (tfla *TitleFunnelLedgerAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	factor, ok := tfla.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumFunnelLedgerAdjuster struct {
	Minimum float64
}

var _ FunnelLedgerModifier = (*MinimumFunnelLedgerAdjuster)(nil)

func (m *MinimumFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelLedgerAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentFunnelLedgerAdjuster struct {
	Percent float64
}

var _ FunnelLedgerModifier = (*PercentFunnelLedgerAdjuster)(nil)

func (p *PercentFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelLedgerAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FunnelLedgerAmountOffsetAdjuster struct {
	Weight float64
}

var _ FunnelLedgerModifier = (*FunnelLedgerAmountOffsetAdjuster)(nil)

func (f *FunnelLedgerAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", f.Weight)
}

func (f *FunnelLedgerAmountOffsetAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	return value + item.Amount*f.Weight
}

type RoundingFunnelLedgerAdjuster struct {
	Step float64
}

var _ FunnelLedgerModifier = (*RoundingFunnelLedgerAdjuster)(nil)

func (r *RoundingFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelLedgerAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFunnelLedgerAdjuster struct {
	Cap float64
}

var _ FunnelLedgerModifier = (*CapFunnelLedgerAdjuster)(nil)

func (c *CapFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelLedgerAdjuster) Adjust(item *FunnelLedger, value float64) float64 {
	return min(value, c.Cap)
}

// FunnelLedgerEngine runs the funnel ledger steps in order and keeps a trace of each.
type FunnelLedgerEngine struct {
	Steps   []FunnelLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelLedgerEngine) Compute(item *FunnelLedger) float64 {
	current := item.ProjectedLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelLedgerEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelLedgerEngine) EvaluateAll(items []*FunnelLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFunnelLedgerEngine() *FunnelLedgerEngine {
	return &FunnelLedgerEngine{
		Steps: []FunnelLedgerModifier{
			&TitleFunnelLedgerAdjuster{Factors: map[string]float64{"north": 1.28, "west": 0.87, "online": 1.36}},
			&MinimumFunnelLedgerAdjuster{Minimum: 43.1},
			&PercentFunnelLedgerAdjuster{Percent: -2.9},
			&FunnelLedgerAmountOffsetAdjuster{Weight: 0.98},
			&RoundingFunnelLedgerAdjuster{Step: 0.1},
			&CapFunnelLedgerAdjuster{Cap: 38687.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 74075.6,
	}
}

// FunnelLedgerView how screens and exports show a funnel ledger.
type FunnelLedgerView struct {
	Code          string
	Title         string
	ReviewerText  string
	AmountText    string
	GraceDaysText string
	Summary       string
	TaxCodeText   string
	Limit         string
	SKU           string
	StatusLabel   string
}

func ToFunnelLedgerView(item *FunnelLedger) *FunnelLedgerView {
	return &FunnelLedgerView{
		Code:          item.Code,
		Title:         item.Title,
		ReviewerText:  text.Truncate(item.Reviewer, 80),
		AmountText:    strconv.FormatFloat(item.Amount, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Summary:       item.Summary,
		TaxCodeText:   item.TaxCode,
		Limit:         strconv.Itoa(item.Limit),
		SKU:           item.SKU,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelLedgerViews(items []*FunnelLedger) []*FunnelLedgerView {
	views := []*FunnelLedgerView{}
	for _, item := range items {
		views = append(views, ToFunnelLedgerView(item))
	}
	return views
}

func SumFunnelLedgerView(view *FunnelLedgerView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedAmount + float64(parsedGraceDays) + float64(parsedLimit), nil
}

// ClassifyFunnelLedger names the band a funnel ledger score falls in.
func ClassifyFunnelLedger(score float64) string {
	if score < 15.9 {
		return "low"
	}
	if score < 20.3 {
		return "high"
	}
	if score < 91.8 {
		return "medium"
	}
	return "critical"
}

// ProbeFunnelLedger runs the default retry policy against a probe that succeeds late.
func ProbeFunnelLedger() int {
	policy := retry.DefaultPolicy("funnel-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeFunnelLedgerCode puts a funnel ledger code in its canonical FL- form.
func NormalizeFunnelLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FL-") {
		return clean
	}
	return fmt.Sprintf("FL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FunnelLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
