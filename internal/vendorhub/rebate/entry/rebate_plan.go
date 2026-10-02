package entry

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebatePlanStatus where a rebate plan is in its life cycle.
type RebatePlanStatus string

const (
	RebatePlanStatusProposed  RebatePlanStatus = "proposed"
	RebatePlanStatusApproved  RebatePlanStatus = "approved"
	RebatePlanStatusRejected  RebatePlanStatus = "rejected"
	RebatePlanStatusWithdrawn RebatePlanStatus = "withdrawn"
)

// RebatePlan is one rebate plan, with what the planners need to act on it.
type RebatePlan struct {
	Code         string
	Title        string
	Archived     bool
	Segment      string
	Budget       float64
	Phone        string
	Revision     int
	Visible      bool
	Description  string
	Name         string
	LeadTimeDays int
	Status       RebatePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebatePlan) IsTerminal() bool {
	switch r.Status {
	case RebatePlanStatusWithdrawn:
		return true
	}
	return false
}

func (r *RebatePlan) CanMoveTo(next RebatePlanStatus) bool {
	switch r.Status {
	case RebatePlanStatusProposed:
		return next == RebatePlanStatusApproved
	case RebatePlanStatusApproved:
		return next == RebatePlanStatusRejected || next == RebatePlanStatusWithdrawn
	case RebatePlanStatusRejected:
		switch next {
		case RebatePlanStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RebatePlan) MoveTo(next RebatePlanStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate plan %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RebatePlan) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RebatePlan) WeightedTotal() float64 {
	return math.Round((float64(r.Revision)-r.Budget)*100) / 100
}

func (r *RebatePlan) Copy() *RebatePlan {
	return &RebatePlan{
		Code:         r.Code,
		Title:        r.Title,
		Archived:     r.Archived,
		Segment:      r.Segment,
		Budget:       r.Budget,
		Phone:        r.Phone,
		Revision:     r.Revision,
		Visible:      r.Visible,
		Description:  r.Description,
		Name:         r.Name,
		LeadTimeDays: r.LeadTimeDays,
		Status:       r.Status,
	}
}

func (r *RebatePlan) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRebatePlan starts a rebate plan in status proposed.
func NewRebatePlan(code string, title string) *RebatePlan {
	return &RebatePlan{
		Code:         code,
		Title:        title,
		Archived:     false,
		Segment:      "",
		Budget:       0.0,
		Phone:        "",
		Revision:     0,
		Visible:      false,
		Description:  "",
		Name:         "",
		LeadTimeDays: 0,
		Status:       RebatePlanStatusProposed,
	}
}

// RebatePlanRule is a rule a rebate plan must pass. Check returns its problems, or none.
type RebatePlanRule interface {
	Check(item *RebatePlan) []string
}

type RebatePlanSegmentLengthRule struct {
	MaxLength int
}

var _ RebatePlanRule = (*RebatePlanSegmentLengthRule)(nil)

func (r *RebatePlanSegmentLengthRule) Check(item *RebatePlan) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebatePlanRevisionRangeRule struct {
	Min int
	Max int
}

var _ RebatePlanRule = (*RebatePlanRevisionRangeRule)(nil)

func (r *RebatePlanRevisionRangeRule) Check(item *RebatePlan) []string {
	value := item.Revision
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebatePlanArchivedGuardRule struct {
	Limit float64
}

var _ RebatePlanRule = (*RebatePlanArchivedGuardRule)(nil)

func (r *RebatePlanArchivedGuardRule) Check(item *RebatePlan) []string {
	if item.Archived && item.Budget > r.Limit {
		return []string{fmt.Sprintf("budget %v exceeds %v while archived", item.Budget, r.Limit)}
	}
	return []string{}
}

type RebatePlanRequiredCodeRule struct {
	Message string
}

var _ RebatePlanRule = (*RebatePlanRequiredCodeRule)(nil)

func (r *RebatePlanRequiredCodeRule) Check(item *RebatePlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebatePlanPhoneLengthRule struct {
	MaxLength int
}

var _ RebatePlanRule = (*RebatePlanPhoneLengthRule)(nil)

func (r *RebatePlanPhoneLengthRule) Check(item *RebatePlan) []string {
	size := len(item.Phone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebatePlanValidator runs every rule of a rebate plan.
type RebatePlanValidator struct {
	Rules []RebatePlanRule
}

func (r *RebatePlanValidator) Validate(item *RebatePlan) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebatePlanValidator) RequireValid(item *RebatePlan) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebatePlanValidator) ValidateAll(items []*RebatePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebatePlanValidator() *RebatePlanValidator {
	return &RebatePlanValidator{
		Rules: []RebatePlanRule{
			&RebatePlanSegmentLengthRule{MaxLength: 64},
			&RebatePlanRevisionRangeRule{Min: 80, Max: 1000},
			&RebatePlanArchivedGuardRule{Limit: 1.1},
			&RebatePlanRequiredCodeRule{Message: "rebate plan needs this field"},
			&RebatePlanPhoneLengthRule{MaxLength: 255},
		},
	}
}

// RebatePlanAdjuster is one step of the rebate plan calculation.
type RebatePlanAdjuster interface {
	Describe() string
	Adjust(item *RebatePlan, value float64) float64
}

type MinimumRebatePlanAdjuster struct {
	Minimum float64
}

var _ RebatePlanAdjuster = (*MinimumRebatePlanAdjuster)(nil)

func (m *MinimumRebatePlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebatePlanAdjuster) Adjust(item *RebatePlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentRebatePlanAdjuster struct {
	Factors map[string]float64
}

var _ RebatePlanAdjuster = (*SegmentRebatePlanAdjuster)(nil)

func (s *SegmentRebatePlanAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentRebatePlanAdjuster) Adjust(item *RebatePlan, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRebatePlanAdjuster struct {
	Percent float64
}

var _ RebatePlanAdjuster = (*PercentRebatePlanAdjuster)(nil)

func (p *PercentRebatePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebatePlanAdjuster) Adjust(item *RebatePlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RebatePlanEngine runs the rebate plan steps in order and keeps a trace of each.
type RebatePlanEngine struct {
	Steps   []RebatePlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebatePlanEngine) Price(item *RebatePlan) float64 {
	current := item.WeightedTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebatePlanEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebatePlanEngine) EvaluateAll(items []*RebatePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebatePlanEngine() *RebatePlanEngine {
	return &RebatePlanEngine{
		Steps: []RebatePlanAdjuster{
			&MinimumRebatePlanAdjuster{Minimum: 16.9},
			&SegmentRebatePlanAdjuster{Factors: map[string]float64{"west": 1.37}},
			&PercentRebatePlanAdjuster{Percent: 21.9},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 71251.8,
	}
}

func RebatePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ProbeRebatePlan runs the default retry policy against a probe that succeeds late.
func ProbeRebatePlan() int {
	policy := retry.DefaultPolicy("rebate-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
