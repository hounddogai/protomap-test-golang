package cycle

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictStylistTierStatus where a strict stylist tier is in its life cycle.
type StrictStylistTierStatus string

const (
	StrictStylistTierStatusProposed  StrictStylistTierStatus = "proposed"
	StrictStylistTierStatusApproved  StrictStylistTierStatus = "approved"
	StrictStylistTierStatusRejected  StrictStylistTierStatus = "rejected"
	StrictStylistTierStatusWithdrawn StrictStylistTierStatus = "withdrawn"
)

// StrictStylistTier is one strict stylist tier, with what the planners need to act on it.
type StrictStylistTier struct {
	Code            string
	Label           string
	StartsAt        int
	Reviewer        string
	Margin          float64
	Quantity        int
	DurationMinutes int
	Revision        int
	Retries         int
	Score           float64
	Ratio           float64
	Status          StrictStylistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictStylistTier) IsTerminal() bool {
	switch s.Status {
	case StrictStylistTierStatusWithdrawn:
		return true
	}
	return false
}

func (s *StrictStylistTier) CanMoveTo(next StrictStylistTierStatus) bool {
	switch s.Status {
	case StrictStylistTierStatusProposed:
		return next == StrictStylistTierStatusApproved || next == StrictStylistTierStatusRejected
	case StrictStylistTierStatusApproved:
		return next == StrictStylistTierStatusRejected || next == StrictStylistTierStatusWithdrawn
	case StrictStylistTierStatusRejected:
		switch next {
		case StrictStylistTierStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *StrictStylistTier) MoveTo(next StrictStylistTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict stylist tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *StrictStylistTier) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *StrictStylistTier) ProjectedExposure() float64 {
	return math.Round(float64(s.Retries)*float64(s.DurationMinutes)*100) / 100
}

func (s *StrictStylistTier) Copy() *StrictStylistTier {
	return &StrictStylistTier{
		Code:            s.Code,
		Label:           s.Label,
		StartsAt:        s.StartsAt,
		Reviewer:        s.Reviewer,
		Margin:          s.Margin,
		Quantity:        s.Quantity,
		DurationMinutes: s.DurationMinutes,
		Revision:        s.Revision,
		Retries:         s.Retries,
		Score:           s.Score,
		Ratio:           s.Ratio,
		Status:          s.Status,
	}
}

func (s *StrictStylistTier) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictStylistTier starts a strict stylist tier in status proposed.
func NewStrictStylistTier(code string, label string) *StrictStylistTier {
	return &StrictStylistTier{
		Code:            code,
		Label:           label,
		StartsAt:        0,
		Reviewer:        "",
		Margin:          0.0,
		Quantity:        0,
		DurationMinutes: 0,
		Revision:        0,
		Retries:         0,
		Score:           0.0,
		Ratio:           0.0,
		Status:          StrictStylistTierStatusProposed,
	}
}

// StrictStylistTierRule is a rule a strict stylist tier must pass. Check returns its problems, or none.
type StrictStylistTierRule interface {
	Check(item *StrictStylistTier) []string
}

type StrictStylistTierRequiredCodeRule struct {
	Message string
}

var _ StrictStylistTierRule = (*StrictStylistTierRequiredCodeRule)(nil)

func (s *StrictStylistTierRequiredCodeRule) Check(item *StrictStylistTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictStylistTierLabelLengthRule struct {
	MaxLength int
}

var _ StrictStylistTierRule = (*StrictStylistTierLabelLengthRule)(nil)

func (s *StrictStylistTierLabelLengthRule) Check(item *StrictStylistTier) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictStylistTierCodePrefixRule struct {
	Prefix string
}

var _ StrictStylistTierRule = (*StrictStylistTierCodePrefixRule)(nil)

func (s *StrictStylistTierCodePrefixRule) Check(item *StrictStylistTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictStylistTierCodeLengthRule struct {
	MaxLength int
}

var _ StrictStylistTierRule = (*StrictStylistTierCodeLengthRule)(nil)

func (s *StrictStylistTierCodeLengthRule) Check(item *StrictStylistTier) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictStylistTierMarginRangeRule struct {
	Min float64
	Max float64
}

var _ StrictStylistTierRule = (*StrictStylistTierMarginRangeRule)(nil)

func (s *StrictStylistTierMarginRangeRule) Check(item *StrictStylistTier) []string {
	value := item.Margin
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, s.Max))
	}
	return problems
}

// StrictStylistTierValidator runs every rule of a strict stylist tier.
type StrictStylistTierValidator struct {
	Rules []StrictStylistTierRule
}

func (s *StrictStylistTierValidator) Validate(item *StrictStylistTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictStylistTierValidator) RequireValid(item *StrictStylistTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictStylistTierValidator) ValidateAll(items []*StrictStylistTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictStylistTierValidator() *StrictStylistTierValidator {
	return &StrictStylistTierValidator{
		Rules: []StrictStylistTierRule{
			&StrictStylistTierRequiredCodeRule{Message: "strict stylist tier needs this field"},
			&StrictStylistTierLabelLengthRule{MaxLength: 16},
			&StrictStylistTierCodePrefixRule{Prefix: "X"},
			&StrictStylistTierCodeLengthRule{MaxLength: 1000},
			&StrictStylistTierMarginRangeRule{Min: 0.4, Max: 4712.2},
		},
	}
}

// StrictStylistTierStep is one step of the strict stylist tier calculation.
type StrictStylistTierStep interface {
	Describe() string
	Adjust(item *StrictStylistTier, value float64) float64
}

type CapStrictStylistTierAdjuster struct {
	Cap float64
}

var _ StrictStylistTierStep = (*CapStrictStylistTierAdjuster)(nil)

func (c *CapStrictStylistTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictStylistTierAdjuster) Adjust(item *StrictStylistTier, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingStrictStylistTierAdjuster struct {
	Step float64
}

var _ StrictStylistTierStep = (*RoundingStrictStylistTierAdjuster)(nil)

func (r *RoundingStrictStylistTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictStylistTierAdjuster) Adjust(item *StrictStylistTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentStrictStylistTierAdjuster struct {
	Percent float64
}

var _ StrictStylistTierStep = (*PercentStrictStylistTierAdjuster)(nil)

func (p *PercentStrictStylistTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictStylistTierAdjuster) Adjust(item *StrictStylistTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StrictStylistTierEngine runs the strict stylist tier steps in order and keeps a trace of each.
type StrictStylistTierEngine struct {
	Steps   []StrictStylistTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictStylistTierEngine) Compute(item *StrictStylistTier) float64 {
	current := item.ProjectedExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StrictStylistTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictStylistTierEngine) EvaluateAll(items []*StrictStylistTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictStylistTierEngine() *StrictStylistTierEngine {
	return &StrictStylistTierEngine{
		Steps: []StrictStylistTierStep{
			&CapStrictStylistTierAdjuster{Cap: 8588.0},
			&RoundingStrictStylistTierAdjuster{Step: 0.5},
			&PercentStrictStylistTierAdjuster{Percent: 17.8},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 36647.2,
	}
}

func StrictStylistTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func StrictStylistTierBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyStrictStylistTier names the band a strict stylist tier score falls in.
func ClassifyStrictStylistTier(score float64) string {
	if score < 5.2 {
		return "critical"
	}
	if score < 61.1 {
		return "minimal"
	}
	if score < 93.1 {
		return "high"
	}
	return "elevated"
}
