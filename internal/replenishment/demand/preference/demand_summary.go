package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandSummaryStatus where a demand summary is in its life cycle.
type DemandSummaryStatus string

const (
	DemandSummaryStatusOpen     DemandSummaryStatus = "open"
	DemandSummaryStatusInReview DemandSummaryStatus = "in_review"
	DemandSummaryStatusResolved DemandSummaryStatus = "resolved"
	DemandSummaryStatusReopened DemandSummaryStatus = "reopened"
	DemandSummaryStatusArchived DemandSummaryStatus = "archived"
)

// DemandSummary is a demand summary. Its code is unique within a tenant.
type DemandSummary struct {
	Code         string
	Title        string
	Quantity     int
	Attempts     int
	Priority     int
	LeadTimeDays int
	Category     string
	Ratio        float64
	Status       DemandSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandSummary) IsTerminal() bool {
	switch d.Status {
	case DemandSummaryStatusArchived:
		return true
	}
	return false
}

func (d *DemandSummary) CanMoveTo(next DemandSummaryStatus) bool {
	switch d.Status {
	case DemandSummaryStatusOpen:
		switch next {
		case DemandSummaryStatusResolved:
			return true
		}
		return false
	case DemandSummaryStatusInReview:
		switch next {
		case DemandSummaryStatusResolved:
			return true
		}
		return false
	case DemandSummaryStatusResolved:
		switch next {
		case DemandSummaryStatusArchived:
			return true
		}
		return false
	case DemandSummaryStatusReopened:
		return next == DemandSummaryStatusArchived
	}
	return false
}

func (d *DemandSummary) MoveTo(next DemandSummaryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand summary %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandSummary) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DemandSummary) EffectiveVolume() float64 {
	return math.Round((float64(d.LeadTimeDays)+float64(d.Quantity))*100) / 100
}

func (d *DemandSummary) Copy() *DemandSummary {
	return &DemandSummary{
		Code:         d.Code,
		Title:        d.Title,
		Quantity:     d.Quantity,
		Attempts:     d.Attempts,
		Priority:     d.Priority,
		LeadTimeDays: d.LeadTimeDays,
		Category:     d.Category,
		Ratio:        d.Ratio,
		Status:       d.Status,
	}
}

func (d *DemandSummary) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandSummary starts a demand summary in status open.
func NewDemandSummary(code string, title string) *DemandSummary {
	return &DemandSummary{
		Code:         code,
		Title:        title,
		Quantity:     0,
		Attempts:     0,
		Priority:     0,
		LeadTimeDays: 0,
		Category:     "",
		Ratio:        0.0,
		Status:       DemandSummaryStatusOpen,
	}
}

// DemandSummaryRule is a rule a demand summary must pass. Check returns its problems, or none.
type DemandSummaryRule interface {
	Check(item *DemandSummary) []string
}

type DemandSummaryRequiredCodeRule struct {
	Message string
}

var _ DemandSummaryRule = (*DemandSummaryRequiredCodeRule)(nil)

func (d *DemandSummaryRequiredCodeRule) Check(item *DemandSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandSummaryRequiredCategoryRule struct {
	Message string
}

var _ DemandSummaryRule = (*DemandSummaryRequiredCategoryRule)(nil)

func (d *DemandSummaryRequiredCategoryRule) Check(item *DemandSummary) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandSummaryAttemptsRangeRule struct {
	Min int
	Max int
}

var _ DemandSummaryRule = (*DemandSummaryAttemptsRangeRule)(nil)

func (d *DemandSummaryAttemptsRangeRule) Check(item *DemandSummary) []string {
	value := item.Attempts
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, d.Max))
	}
	return problems
}

type DemandSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ DemandSummaryRule = (*DemandSummaryQuantityRangeRule)(nil)

func (d *DemandSummaryQuantityRangeRule) Check(item *DemandSummary) []string {
	value := item.Quantity
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandSummaryTitleLengthRule struct {
	MaxLength int
}

var _ DemandSummaryRule = (*DemandSummaryTitleLengthRule)(nil)

func (d *DemandSummaryTitleLengthRule) Check(item *DemandSummary) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandSummaryCategoryLengthRule struct {
	MaxLength int
}

var _ DemandSummaryRule = (*DemandSummaryCategoryLengthRule)(nil)

func (d *DemandSummaryCategoryLengthRule) Check(item *DemandSummary) []string {
	size := len(item.Category)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DemandSummaryValidator runs every rule of a demand summary.
type DemandSummaryValidator struct {
	Rules []DemandSummaryRule
}

func (d *DemandSummaryValidator) Validate(item *DemandSummary) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandSummaryValidator) RequireValid(item *DemandSummary) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandSummaryValidator) ValidateAll(items []*DemandSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandSummaryValidator() *DemandSummaryValidator {
	return &DemandSummaryValidator{
		Rules: []DemandSummaryRule{
			&DemandSummaryRequiredCodeRule{Message: "demand summary needs an entry"},
			&DemandSummaryRequiredCategoryRule{Message: "demand summary needs this field"},
			&DemandSummaryAttemptsRangeRule{Min: 1000, Max: 3600},
			&DemandSummaryQuantityRangeRule{Min: 120, Max: 1000},
			&DemandSummaryTitleLengthRule{MaxLength: 64},
			&DemandSummaryCategoryLengthRule{MaxLength: 32},
		},
	}
}

// DemandSummaryStep is one step of the demand summary calculation.
type DemandSummaryStep interface {
	Describe() string
	Adjust(item *DemandSummary, value float64) float64
}

type DemandSummaryPriorityOffsetAdjuster struct {
	Weight float64
}

var _ DemandSummaryStep = (*DemandSummaryPriorityOffsetAdjuster)(nil)

func (d *DemandSummaryPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", d.Weight)
}

func (d *DemandSummaryPriorityOffsetAdjuster) Adjust(item *DemandSummary, value float64) float64 {
	return value + float64(item.Priority)*d.Weight
}

type RoundingDemandSummaryAdjuster struct {
	Step float64
}

var _ DemandSummaryStep = (*RoundingDemandSummaryAdjuster)(nil)

func (r *RoundingDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandSummaryAdjuster) Adjust(item *DemandSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDemandSummaryAdjuster struct {
	Minimum float64
}

var _ DemandSummaryStep = (*MinimumDemandSummaryAdjuster)(nil)

func (m *MinimumDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandSummaryAdjuster) Adjust(item *DemandSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandSummaryEngine runs the demand summary steps in order and keeps a trace of each.
type DemandSummaryEngine struct {
	Steps   []DemandSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandSummaryEngine) Evaluate(item *DemandSummary) float64 {
	current := item.EffectiveVolume()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandSummaryEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandSummaryEngine) EvaluateAll(items []*DemandSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandSummaryEngine() *DemandSummaryEngine {
	return &DemandSummaryEngine{
		Steps: []DemandSummaryStep{
			&DemandSummaryPriorityOffsetAdjuster{Weight: 0.76},
			&RoundingDemandSummaryAdjuster{Step: 5.0},
			&MinimumDemandSummaryAdjuster{Minimum: 37.2},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 9174.5,
	}
}

// ProbeDemandSummary runs the default retry policy against a probe that succeeds late.
func ProbeDemandSummary() int {
	policy := retry.DefaultPolicy("demand-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDemandSummaryCode puts a demand summary code in its canonical DS- form.
func NormalizeDemandSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DS-") {
		return clean
	}
	return fmt.Sprintf("DS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDemandSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
