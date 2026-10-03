package variance

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementProposalStatus where a settlement proposal is in its life cycle.
type SettlementProposalStatus string

const (
	SettlementProposalStatusOpen     SettlementProposalStatus = "open"
	SettlementProposalStatusInReview SettlementProposalStatus = "in_review"
	SettlementProposalStatusResolved SettlementProposalStatus = "resolved"
	SettlementProposalStatusReopened SettlementProposalStatus = "reopened"
	SettlementProposalStatusArchived SettlementProposalStatus = "archived"
)

// SettlementProposal is one settlement proposal, with what the planners need to act on it.
type SettlementProposal struct {
	Code       string
	Label      string
	ShelfCode  string
	Cost       float64
	MarginRate float64
	Rate       float64
	Status     SettlementProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementProposal) IsTerminal() bool {
	switch s.Status {
	case SettlementProposalStatusArchived:
		return true
	}
	return false
}

func (s *SettlementProposal) CanMoveTo(next SettlementProposalStatus) bool {
	switch s.Status {
	case SettlementProposalStatusOpen:
		switch next {
		case SettlementProposalStatusInReview:
			return true
		}
		return false
	case SettlementProposalStatusInReview:
		return next == SettlementProposalStatusResolved
	case SettlementProposalStatusResolved:
		return next == SettlementProposalStatusArchived
	case SettlementProposalStatusReopened:
		switch next {
		case SettlementProposalStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementProposal) MoveTo(next SettlementProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement proposal", s.Code)
}

func (s *SettlementProposal) WeightedLoad() float64 {
	return math.Round((s.MarginRate+s.Cost)*100) / 100
}

func (s *SettlementProposal) Copy() *SettlementProposal {
	return &SettlementProposal{
		Code:       s.Code,
		Label:      s.Label,
		ShelfCode:  s.ShelfCode,
		Cost:       s.Cost,
		MarginRate: s.MarginRate,
		Rate:       s.Rate,
		Status:     s.Status,
	}
}

func (s *SettlementProposal) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementProposal starts a settlement proposal in status open.
func NewSettlementProposal(code string, label string) *SettlementProposal {
	return &SettlementProposal{
		Code:       code,
		Label:      label,
		ShelfCode:  "",
		Cost:       0.0,
		MarginRate: 0.0,
		Rate:       0.0,
		Status:     SettlementProposalStatusOpen,
	}
}

// SettlementProposalRule is a rule a settlement proposal must pass. Check returns its problems, or none.
type SettlementProposalRule interface {
	Check(item *SettlementProposal) []string
}

type SettlementProposalAllowedLabelRule struct {
	Allowed []string
}

var _ SettlementProposalRule = (*SettlementProposalAllowedLabelRule)(nil)

func (s *SettlementProposalAllowedLabelRule) Check(item *SettlementProposal) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

type SettlementProposalRequiredCodeRule struct {
	Message string
}

var _ SettlementProposalRule = (*SettlementProposalRequiredCodeRule)(nil)

func (s *SettlementProposalRequiredCodeRule) Check(item *SettlementProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementProposalMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementProposalRule = (*SettlementProposalMarginRateRangeRule)(nil)

func (s *SettlementProposalMarginRateRangeRule) Check(item *SettlementProposal) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementProposalRateRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementProposalRule = (*SettlementProposalRateRangeRule)(nil)

func (s *SettlementProposalRateRangeRule) Check(item *SettlementProposal) []string {
	value := item.Rate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementProposalValidator runs every rule of a settlement proposal.
type SettlementProposalValidator struct {
	Rules []SettlementProposalRule
}

func (s *SettlementProposalValidator) Validate(item *SettlementProposal) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementProposalValidator) RequireValid(item *SettlementProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementProposalValidator) ValidateAll(items []*SettlementProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementProposalValidator() *SettlementProposalValidator {
	return &SettlementProposalValidator{
		Rules: []SettlementProposalRule{
			&SettlementProposalAllowedLabelRule{Allowed: []string{}},
			&SettlementProposalRequiredCodeRule{Message: "settlement proposal needs this field"},
			&SettlementProposalMarginRateRangeRule{Min: 2.8, Max: 2827.2},
			&SettlementProposalRateRangeRule{Min: 2.5, Max: 772.1},
		},
	}
}

// SettlementProposalModifier is one step of the settlement proposal calculation.
type SettlementProposalModifier interface {
	Describe() string
	Adjust(item *SettlementProposal, value float64) float64
}

type PercentSettlementProposalAdjuster struct {
	Percent float64
}

var _ SettlementProposalModifier = (*PercentSettlementProposalAdjuster)(nil)

func (p *PercentSettlementProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementProposalAdjuster) Adjust(item *SettlementProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSettlementProposalAdjuster struct {
	Cap float64
}

var _ SettlementProposalModifier = (*CapSettlementProposalAdjuster)(nil)

func (c *CapSettlementProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementProposalAdjuster) Adjust(item *SettlementProposal, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSettlementProposalAdjuster struct {
	Minimum float64
}

var _ SettlementProposalModifier = (*MinimumSettlementProposalAdjuster)(nil)

func (m *MinimumSettlementProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementProposalAdjuster) Adjust(item *SettlementProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelSettlementProposalAdjuster struct {
	Factors map[string]float64
}

var _ SettlementProposalModifier = (*LabelSettlementProposalAdjuster)(nil)

func (l *LabelSettlementProposalAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSettlementProposalAdjuster) Adjust(item *SettlementProposal, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SettlementProposalEngine runs the settlement proposal steps in order and keeps a trace of each.
type SettlementProposalEngine struct {
	Steps   []SettlementProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementProposalEngine) Price(item *SettlementProposal) float64 {
	current := item.WeightedLoad()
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

func (s *SettlementProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementProposalEngine) EvaluateAll(items []*SettlementProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementProposalEngine() *SettlementProposalEngine {
	return &SettlementProposalEngine{
		Steps: []SettlementProposalModifier{
			&PercentSettlementProposalAdjuster{Percent: 2.4},
			&CapSettlementProposalAdjuster{Cap: 17714.0},
			&MinimumSettlementProposalAdjuster{Minimum: 36.0},
			&LabelSettlementProposalAdjuster{
				Factors: map[string]float64{"west": 0.85, "east": 1.01, "online": 0.89},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 19690.8,
	}
}

// SettlementProposalView how screens and exports show a settlement proposal.
type SettlementProposalView struct {
	Code        string
	LabelText   string
	ShelfCode   string
	Cost        string
	MarginRate  string
	RateText    string
	StatusLabel string
}

func ToSettlementProposalView(item *SettlementProposal) *SettlementProposalView {
	return &SettlementProposalView{
		Code:        item.Code,
		LabelText:   item.Label,
		ShelfCode:   item.ShelfCode,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementProposalViews(items []*SettlementProposal) []*SettlementProposalView {
	views := []*SettlementProposalView{}
	for _, item := range items {
		views = append(views, ToSettlementProposalView(item))
	}
	return views
}

func SumSettlementProposalView(view *SettlementProposalView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedCost + parsedMarginRate + parsedRate, nil
}

// ProbeSettlementProposal runs the default retry policy against a probe that succeeds late.
func ProbeSettlementProposal() int {
	policy := retry.DefaultPolicy("settlement-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SettlementProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
