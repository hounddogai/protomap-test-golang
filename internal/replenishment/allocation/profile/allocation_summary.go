package profile

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationSummaryStatus where a allocation summary is in its life cycle.
type AllocationSummaryStatus string

const (
	AllocationSummaryStatusCreated   AllocationSummaryStatus = "created"
	AllocationSummaryStatusValidated AllocationSummaryStatus = "validated"
	AllocationSummaryStatusPublished AllocationSummaryStatus = "published"
	AllocationSummaryStatusRetired   AllocationSummaryStatus = "retired"
)

// AllocationSummary is the record of a allocation summary and its current status.
type AllocationSummary struct {
	Code         string
	Name         string
	GraceDays    int
	LeadTimeDays int
	Source       string
	Status       AllocationSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationSummary) IsTerminal() bool {
	switch a.Status {
	case AllocationSummaryStatusRetired:
		return true
	}
	return false
}

func (a *AllocationSummary) CanMoveTo(next AllocationSummaryStatus) bool {
	switch a.Status {
	case AllocationSummaryStatusCreated:
		switch next {
		case AllocationSummaryStatusRetired:
			return true
		}
		return false
	case AllocationSummaryStatusValidated:
		switch next {
		case AllocationSummaryStatusPublished, AllocationSummaryStatusRetired:
			return true
		}
		return false
	case AllocationSummaryStatusPublished:
		switch next {
		case AllocationSummaryStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationSummary) MoveTo(next AllocationSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationSummary) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AllocationSummary) AdjustedValue() float64 {
	return math.Round((float64(a.LeadTimeDays)+float64(a.GraceDays))*100) / 100
}

func (a *AllocationSummary) Copy() *AllocationSummary {
	return &AllocationSummary{
		Code:         a.Code,
		Name:         a.Name,
		GraceDays:    a.GraceDays,
		LeadTimeDays: a.LeadTimeDays,
		Source:       a.Source,
		Status:       a.Status,
	}
}

func (a *AllocationSummary) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAllocationSummary starts a allocation summary in status created.
func NewAllocationSummary(code string, name string) *AllocationSummary {
	return &AllocationSummary{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		LeadTimeDays: 0,
		Source:       "",
		Status:       AllocationSummaryStatusCreated,
	}
}

// AllocationSummaryRule is a rule a allocation summary must pass. Check returns its problems, or none.
type AllocationSummaryRule interface {
	Check(item *AllocationSummary) []string
}

type AllocationSummaryCodeLengthRule struct {
	MaxLength int
}

var _ AllocationSummaryRule = (*AllocationSummaryCodeLengthRule)(nil)

func (a *AllocationSummaryCodeLengthRule) Check(item *AllocationSummary) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationSummaryRequiredNameRule struct {
	Message string
}

var _ AllocationSummaryRule = (*AllocationSummaryRequiredNameRule)(nil)

func (a *AllocationSummaryRequiredNameRule) Check(item *AllocationSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationSummaryRequiredSourceRule struct {
	Message string
}

var _ AllocationSummaryRule = (*AllocationSummaryRequiredSourceRule)(nil)

func (a *AllocationSummaryRequiredSourceRule) Check(item *AllocationSummary) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationSummaryValidator runs every rule of a allocation summary.
type AllocationSummaryValidator struct {
	Rules []AllocationSummaryRule
}

func (a *AllocationSummaryValidator) Validate(item *AllocationSummary) []string {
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

func (a *AllocationSummaryValidator) RequireValid(item *AllocationSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationSummaryValidator) ValidateAll(items []*AllocationSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationSummaryValidator() *AllocationSummaryValidator {
	return &AllocationSummaryValidator{
		Rules: []AllocationSummaryRule{
			&AllocationSummaryCodeLengthRule{MaxLength: 1000},
			&AllocationSummaryRequiredNameRule{Message: "allocation summary needs an entry"},
			&AllocationSummaryRequiredSourceRule{Message: "allocation summary needs a value"},
		},
	}
}

// AllocationSummaryAdjuster is one step of the allocation summary calculation.
type AllocationSummaryAdjuster interface {
	Describe() string
	Adjust(item *AllocationSummary, value float64) float64
}

type PercentAllocationSummaryAdjuster struct {
	Percent float64
}

var _ AllocationSummaryAdjuster = (*PercentAllocationSummaryAdjuster)(nil)

func (p *PercentAllocationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationSummaryAdjuster) Adjust(item *AllocationSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceAllocationSummaryAdjuster struct {
	Factors map[string]float64
}

var _ AllocationSummaryAdjuster = (*SourceAllocationSummaryAdjuster)(nil)

func (s *SourceAllocationSummaryAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAllocationSummaryAdjuster) Adjust(item *AllocationSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAllocationSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationSummaryAdjuster = (*TieredAllocationSummaryAdjuster)(nil)

func (tasa *TieredAllocationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAllocationSummaryAdjuster) Adjust(item *AllocationSummary, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

// AllocationSummaryEngine runs the allocation summary steps in order and keeps a trace of each.
type AllocationSummaryEngine struct {
	Steps   []AllocationSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationSummaryEngine) Price(item *AllocationSummary) float64 {
	current := item.AdjustedValue()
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

func (a *AllocationSummaryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationSummaryEngine) EvaluateAll(items []*AllocationSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationSummaryEngine() *AllocationSummaryEngine {
	return &AllocationSummaryEngine{
		Steps: []AllocationSummaryAdjuster{
			&PercentAllocationSummaryAdjuster{Percent: 12.0},
			&SourceAllocationSummaryAdjuster{Factors: map[string]float64{"west": 1.17}},
			&TieredAllocationSummaryAdjuster{Bounds: []float64{4349.0, 5300.0}, Rates: []float64{1.07, 0.88}},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 73985.7,
	}
}

func AllocationSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyAllocationSummary names the band a allocation summary score falls in.
func ClassifyAllocationSummary(score float64) string {
	if score < 59.6 {
		return "high"
	}
	if score < 88.0 {
		return "watch"
	}
	return "low"
}
