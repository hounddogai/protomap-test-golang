package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramSegmentStatus where a planogram segment is in its life cycle.
type PlanogramSegmentStatus string

const (
	PlanogramSegmentStatusPlanned    PlanogramSegmentStatus = "planned"
	PlanogramSegmentStatusScheduled  PlanogramSegmentStatus = "scheduled"
	PlanogramSegmentStatusInProgress PlanogramSegmentStatus = "in_progress"
	PlanogramSegmentStatusCompleted  PlanogramSegmentStatus = "completed"
	PlanogramSegmentStatusCancelled  PlanogramSegmentStatus = "cancelled"
)

// PlanogramSegment is a planogram segment. Its code is unique within a tenant.
type PlanogramSegment struct {
	Code      string
	Name      string
	Aisle     string
	ListPrice float64
	Reviewer  string
	Approved  bool
	Ratio     float64
	Source    string
	Status    PlanogramSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramSegment) IsTerminal() bool {
	switch p.Status {
	case PlanogramSegmentStatusCancelled:
		return true
	}
	return false
}

func (p *PlanogramSegment) CanMoveTo(next PlanogramSegmentStatus) bool {
	switch p.Status {
	case PlanogramSegmentStatusPlanned:
		switch next {
		case PlanogramSegmentStatusCompleted:
			return true
		}
		return false
	case PlanogramSegmentStatusScheduled:
		switch next {
		case PlanogramSegmentStatusCompleted:
			return true
		}
		return false
	case PlanogramSegmentStatusInProgress:
		switch next {
		case PlanogramSegmentStatusCompleted:
			return true
		}
		return false
	case PlanogramSegmentStatusCompleted:
		switch next {
		case PlanogramSegmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramSegment) MoveTo(next PlanogramSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramSegment) Label() string {
	return fmt.Sprintf("%v %v", "planogram segment", p.Code)
}

func (p *PlanogramSegment) AdjustedValue() float64 {
	return math.Round((p.ListPrice-p.Ratio)*100) / 100
}

func (p *PlanogramSegment) Copy() *PlanogramSegment {
	return &PlanogramSegment{
		Code:      p.Code,
		Name:      p.Name,
		Aisle:     p.Aisle,
		ListPrice: p.ListPrice,
		Reviewer:  p.Reviewer,
		Approved:  p.Approved,
		Ratio:     p.Ratio,
		Source:    p.Source,
		Status:    p.Status,
	}
}

func (p *PlanogramSegment) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPlanogramSegment starts a planogram segment in status planned.
func NewPlanogramSegment(code string, name string) *PlanogramSegment {
	return &PlanogramSegment{
		Code:      code,
		Name:      name,
		Aisle:     "",
		ListPrice: 0.0,
		Reviewer:  "",
		Approved:  false,
		Ratio:     0.0,
		Source:    "",
		Status:    PlanogramSegmentStatusPlanned,
	}
}

// PlanogramSegmentRule is a rule a planogram segment must pass. Check returns its problems, or none.
type PlanogramSegmentRule interface {
	Check(item *PlanogramSegment) []string
}

type PlanogramSegmentRequiredNameRule struct {
	Message string
}

var _ PlanogramSegmentRule = (*PlanogramSegmentRequiredNameRule)(nil)

func (p *PlanogramSegmentRequiredNameRule) Check(item *PlanogramSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramSegmentListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramSegmentRule = (*PlanogramSegmentListPriceRangeRule)(nil)

func (p *PlanogramSegmentListPriceRangeRule) Check(item *PlanogramSegment) []string {
	value := item.ListPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramSegmentCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramSegmentRule = (*PlanogramSegmentCodeLengthRule)(nil)

func (p *PlanogramSegmentCodeLengthRule) Check(item *PlanogramSegment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramSegmentAllowedSourceRule struct {
	Allowed []string
}

var _ PlanogramSegmentRule = (*PlanogramSegmentAllowedSourceRule)(nil)

func (p *PlanogramSegmentAllowedSourceRule) Check(item *PlanogramSegment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is out of range", item.Source)}
	}
	return []string{}
}

type PlanogramSegmentNameLengthRule struct {
	MaxLength int
}

var _ PlanogramSegmentRule = (*PlanogramSegmentNameLengthRule)(nil)

func (p *PlanogramSegmentNameLengthRule) Check(item *PlanogramSegment) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramSegmentValidator runs every rule of a planogram segment.
type PlanogramSegmentValidator struct {
	Rules []PlanogramSegmentRule
}

func (p *PlanogramSegmentValidator) Validate(item *PlanogramSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramSegmentValidator) RequireValid(item *PlanogramSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramSegmentValidator) ValidateAll(items []*PlanogramSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramSegmentValidator() *PlanogramSegmentValidator {
	return &PlanogramSegmentValidator{
		Rules: []PlanogramSegmentRule{
			&PlanogramSegmentRequiredNameRule{Message: "planogram segment needs an entry"},
			&PlanogramSegmentListPriceRangeRule{Min: 5.5, Max: 4780.5},
			&PlanogramSegmentCodeLengthRule{MaxLength: 3600},
			&PlanogramSegmentAllowedSourceRule{Allowed: []string{"strict", "rolling"}},
			&PlanogramSegmentNameLengthRule{MaxLength: 80},
		},
	}
}

// PlanogramSegmentFactor is one step of the planogram segment calculation.
type PlanogramSegmentFactor interface {
	Describe() string
	Adjust(item *PlanogramSegment, value float64) float64
}

type RoundingPlanogramSegmentAdjuster struct {
	Step float64
}

var _ PlanogramSegmentFactor = (*RoundingPlanogramSegmentAdjuster)(nil)

func (r *RoundingPlanogramSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramSegmentAdjuster) Adjust(item *PlanogramSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SourcePlanogramSegmentAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramSegmentFactor = (*SourcePlanogramSegmentAdjuster)(nil)

func (s *SourcePlanogramSegmentAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePlanogramSegmentAdjuster) Adjust(item *PlanogramSegment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPlanogramSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramSegmentFactor = (*TieredPlanogramSegmentAdjuster)(nil)

func (tpsa *TieredPlanogramSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsa.Bounds))
}

func (tpsa *TieredPlanogramSegmentAdjuster) Adjust(item *PlanogramSegment, value float64) float64 {
	for index := range len(tpsa.Bounds) {
		if value <= tpsa.Bounds[index] && index < len(tpsa.Rates) {
			return value * tpsa.Rates[index]
		}
	}
	return value
}

// PlanogramSegmentEngine runs the planogram segment steps in order and keeps a trace of each.
type PlanogramSegmentEngine struct {
	Steps   []PlanogramSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramSegmentEngine) Evaluate(item *PlanogramSegment) float64 {
	current := item.AdjustedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramSegmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramSegmentEngine) EvaluateAll(items []*PlanogramSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPlanogramSegmentEngine() *PlanogramSegmentEngine {
	return &PlanogramSegmentEngine{
		Steps: []PlanogramSegmentFactor{
			&RoundingPlanogramSegmentAdjuster{Step: 0.5},
			&SourcePlanogramSegmentAdjuster{
				Factors: map[string]float64{"retail": 0.82, "south": 0.85, "central": 1.02},
			},
			&TieredPlanogramSegmentAdjuster{
				Bounds: []float64{5584.0, 6692.0, 7472.0},
				Rates:  []float64{0.82, 1.15, 1.07},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 51045.8,
	}
}

// PlanogramSegmentBudgetFit counts how many amounts fit in a budget of 65923.0, in order.
func PlanogramSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65923.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePlanogramSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
