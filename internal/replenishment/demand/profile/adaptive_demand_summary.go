package profile

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveDemandSummaryStatus where a adaptive demand summary is in its life cycle.
type AdaptiveDemandSummaryStatus string

const (
	AdaptiveDemandSummaryStatusPlanned    AdaptiveDemandSummaryStatus = "planned"
	AdaptiveDemandSummaryStatusScheduled  AdaptiveDemandSummaryStatus = "scheduled"
	AdaptiveDemandSummaryStatusInProgress AdaptiveDemandSummaryStatus = "in_progress"
	AdaptiveDemandSummaryStatusCompleted  AdaptiveDemandSummaryStatus = "completed"
	AdaptiveDemandSummaryStatusCancelled  AdaptiveDemandSummaryStatus = "cancelled"
)

// AdaptiveDemandSummary is a adaptive demand summary. Its code is unique within a tenant.
type AdaptiveDemandSummary struct {
	Code      string
	Name      string
	Threshold float64
	Weight    float64
	Priority  int
	EndsAt    int
	Source    string
	PromoCode string
	Summary   string
	BatchSize int
	Status    AdaptiveDemandSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveDemandSummary) IsTerminal() bool {
	switch a.Status {
	case AdaptiveDemandSummaryStatusCancelled:
		return true
	}
	return false
}

func (a *AdaptiveDemandSummary) CanMoveTo(next AdaptiveDemandSummaryStatus) bool {
	switch a.Status {
	case AdaptiveDemandSummaryStatusPlanned:
		return next == AdaptiveDemandSummaryStatusScheduled || next == AdaptiveDemandSummaryStatusCompleted
	case AdaptiveDemandSummaryStatusScheduled:
		switch next {
		case AdaptiveDemandSummaryStatusInProgress, AdaptiveDemandSummaryStatusCompleted:
			return true
		}
		return false
	case AdaptiveDemandSummaryStatusInProgress:
		return next == AdaptiveDemandSummaryStatusCompleted || next == AdaptiveDemandSummaryStatusCancelled
	case AdaptiveDemandSummaryStatusCompleted:
		switch next {
		case AdaptiveDemandSummaryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveDemandSummary) MoveTo(next AdaptiveDemandSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive demand summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveDemandSummary) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AdaptiveDemandSummary) AdjustedTotal() float64 {
	return math.Round((float64(a.Priority)-float64(a.BatchSize))*100) / 100
}

func (a *AdaptiveDemandSummary) Copy() *AdaptiveDemandSummary {
	return &AdaptiveDemandSummary{
		Code:      a.Code,
		Name:      a.Name,
		Threshold: a.Threshold,
		Weight:    a.Weight,
		Priority:  a.Priority,
		EndsAt:    a.EndsAt,
		Source:    a.Source,
		PromoCode: a.PromoCode,
		Summary:   a.Summary,
		BatchSize: a.BatchSize,
		Status:    a.Status,
	}
}

func (a *AdaptiveDemandSummary) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAdaptiveDemandSummary starts a adaptive demand summary in status planned.
func NewAdaptiveDemandSummary(code string, name string) *AdaptiveDemandSummary {
	return &AdaptiveDemandSummary{
		Code:      code,
		Name:      name,
		Threshold: 0.0,
		Weight:    0.0,
		Priority:  0,
		EndsAt:    0,
		Source:    "",
		PromoCode: "",
		Summary:   "",
		BatchSize: 0,
		Status:    AdaptiveDemandSummaryStatusPlanned,
	}
}

// AdaptiveDemandSummaryRule is a rule a adaptive demand summary must pass. Check returns its problems, or
// none.
type AdaptiveDemandSummaryRule interface {
	Check(item *AdaptiveDemandSummary) []string
}

type AdaptiveDemandSummaryRequiredSourceRule struct {
	Message string
}

var _ AdaptiveDemandSummaryRule = (*AdaptiveDemandSummaryRequiredSourceRule)(nil)

func (a *AdaptiveDemandSummaryRequiredSourceRule) Check(item *AdaptiveDemandSummary) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveDemandSummaryEndsAtRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveDemandSummaryRule = (*AdaptiveDemandSummaryEndsAtRangeRule)(nil)

func (a *AdaptiveDemandSummaryEndsAtRangeRule) Check(item *AdaptiveDemandSummary) []string {
	value := item.EndsAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveDemandSummaryNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveDemandSummaryRule = (*AdaptiveDemandSummaryNameLengthRule)(nil)

func (a *AdaptiveDemandSummaryNameLengthRule) Check(item *AdaptiveDemandSummary) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveDemandSummaryCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveDemandSummaryRule = (*AdaptiveDemandSummaryCodeLengthRule)(nil)

func (a *AdaptiveDemandSummaryCodeLengthRule) Check(item *AdaptiveDemandSummary) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveDemandSummaryValidator runs every rule of a adaptive demand summary.
type AdaptiveDemandSummaryValidator struct {
	Rules []AdaptiveDemandSummaryRule
}

func (a *AdaptiveDemandSummaryValidator) Validate(item *AdaptiveDemandSummary) []string {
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

func (a *AdaptiveDemandSummaryValidator) RequireValid(item *AdaptiveDemandSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveDemandSummaryValidator) ValidateAll(items []*AdaptiveDemandSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveDemandSummaryValidator() *AdaptiveDemandSummaryValidator {
	return &AdaptiveDemandSummaryValidator{
		Rules: []AdaptiveDemandSummaryRule{
			&AdaptiveDemandSummaryRequiredSourceRule{Message: "adaptive demand summary needs an entry"},
			&AdaptiveDemandSummaryEndsAtRangeRule{Min: 16, Max: 64},
			&AdaptiveDemandSummaryNameLengthRule{MaxLength: 120},
			&AdaptiveDemandSummaryCodeLengthRule{MaxLength: 1000},
		},
	}
}

// AdaptiveDemandSummaryAdjuster is one step of the adaptive demand summary calculation.
type AdaptiveDemandSummaryAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveDemandSummary, value float64) float64
}

type SourceAdaptiveDemandSummaryAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveDemandSummaryAdjuster = (*SourceAdaptiveDemandSummaryAdjuster)(nil)

func (s *SourceAdaptiveDemandSummaryAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAdaptiveDemandSummaryAdjuster) Adjust(item *AdaptiveDemandSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AdaptiveDemandSummaryPriorityOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveDemandSummaryAdjuster = (*AdaptiveDemandSummaryPriorityOffsetAdjuster)(nil)

func (a *AdaptiveDemandSummaryPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", a.Weight)
}

func (a *AdaptiveDemandSummaryPriorityOffsetAdjuster) Adjust(item *AdaptiveDemandSummary, value float64) float64 {
	return value + float64(item.Priority)*a.Weight
}

type PercentAdaptiveDemandSummaryAdjuster struct {
	Percent float64
}

var _ AdaptiveDemandSummaryAdjuster = (*PercentAdaptiveDemandSummaryAdjuster)(nil)

func (p *PercentAdaptiveDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveDemandSummaryAdjuster) Adjust(item *AdaptiveDemandSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAdaptiveDemandSummaryAdjuster struct {
	Step float64
}

var _ AdaptiveDemandSummaryAdjuster = (*RoundingAdaptiveDemandSummaryAdjuster)(nil)

func (r *RoundingAdaptiveDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveDemandSummaryAdjuster) Adjust(item *AdaptiveDemandSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAdaptiveDemandSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveDemandSummaryAdjuster = (*FlaggedAdaptiveDemandSummaryAdjuster)(nil)

func (f *FlaggedAdaptiveDemandSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveDemandSummaryAdjuster) Adjust(item *AdaptiveDemandSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptiveDemandSummaryEngine runs the adaptive demand summary steps in order and keeps a trace of each.
type AdaptiveDemandSummaryEngine struct {
	Steps   []AdaptiveDemandSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveDemandSummaryEngine) Compute(item *AdaptiveDemandSummary) float64 {
	current := item.AdjustedTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveDemandSummaryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveDemandSummaryEngine) EvaluateAll(items []*AdaptiveDemandSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptiveDemandSummaryEngine(flagsValue *flags.Registry) *AdaptiveDemandSummaryEngine {
	return &AdaptiveDemandSummaryEngine{
		Steps: []AdaptiveDemandSummaryAdjuster{
			&SourceAdaptiveDemandSummaryAdjuster{Factors: map[string]float64{"online": 1.12, "central": 0.89}},
			&AdaptiveDemandSummaryPriorityOffsetAdjuster{Weight: 0.8},
			&PercentAdaptiveDemandSummaryAdjuster{Percent: -5.0},
			&RoundingAdaptiveDemandSummaryAdjuster{Step: 0.1},
			&FlaggedAdaptiveDemandSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-demand-summary-pending",
				Percent: 7.8,
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 14066.6,
	}
}

// ClassifyAdaptiveDemandSummary names the band a adaptive demand summary score falls in.
func ClassifyAdaptiveDemandSummary(score float64) string {
	if score < 60.7 {
		return "minimal"
	}
	if score < 94.4 {
		return "low"
	}
	if score < 96.3 {
		return "high"
	}
	return "elevated"
}

// AdaptiveDemandSummaryBudgetFit counts how many amounts fit in a budget of 54359.0, in order.
func AdaptiveDemandSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54359.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
