package cycle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistRollupStatus where a stylist rollup is in its life cycle.
type StylistRollupStatus string

const (
	StylistRollupStatusIdle     StylistRollupStatus = "idle"
	StylistRollupStatusWarming  StylistRollupStatus = "warming"
	StylistRollupStatusReady    StylistRollupStatus = "ready"
	StylistRollupStatusDraining StylistRollupStatus = "draining"
	StylistRollupStatusStopped  StylistRollupStatus = "stopped"
)

// StylistRollup is a stylist rollup as the stylist team keeps it.
type StylistRollup struct {
	Code         string
	Title        string
	Reviewer     string
	Minimum      float64
	SKU          string
	Visible      bool
	ShelfCode    string
	Margin       float64
	Weight       float64
	ReorderPoint int
	Status       StylistRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistRollup) IsTerminal() bool {
	switch s.Status {
	case StylistRollupStatusStopped:
		return true
	}
	return false
}

func (s *StylistRollup) CanMoveTo(next StylistRollupStatus) bool {
	switch s.Status {
	case StylistRollupStatusIdle:
		return next == StylistRollupStatusWarming || next == StylistRollupStatusReady
	case StylistRollupStatusWarming:
		switch next {
		case StylistRollupStatusReady:
			return true
		}
		return false
	case StylistRollupStatusReady:
		return next == StylistRollupStatusDraining
	case StylistRollupStatusDraining:
		return next == StylistRollupStatusStopped
	}
	return false
}

func (s *StylistRollup) MoveTo(next StylistRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistRollup) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StylistRollup) WeightedLoad() float64 {
	return math.Round(s.Margin*s.Minimum*100) / 100
}

func (s *StylistRollup) Copy() *StylistRollup {
	return &StylistRollup{
		Code:         s.Code,
		Title:        s.Title,
		Reviewer:     s.Reviewer,
		Minimum:      s.Minimum,
		SKU:          s.SKU,
		Visible:      s.Visible,
		ShelfCode:    s.ShelfCode,
		Margin:       s.Margin,
		Weight:       s.Weight,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *StylistRollup) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistRollup starts a stylist rollup in status idle.
func NewStylistRollup(code string, title string) *StylistRollup {
	return &StylistRollup{
		Code:         code,
		Title:        title,
		Reviewer:     "",
		Minimum:      0.0,
		SKU:          "",
		Visible:      false,
		ShelfCode:    "",
		Margin:       0.0,
		Weight:       0.0,
		ReorderPoint: 0,
		Status:       StylistRollupStatusIdle,
	}
}

// StylistRollupRule is a rule a stylist rollup must pass. Check returns its problems, or none.
type StylistRollupRule interface {
	Check(item *StylistRollup) []string
}

type StylistRollupAllowedReviewerRule struct {
	Allowed []string
}

var _ StylistRollupRule = (*StylistRollupAllowedReviewerRule)(nil)

func (s *StylistRollupAllowedReviewerRule) Check(item *StylistRollup) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is missing", item.Reviewer)}
	}
	return []string{}
}

type StylistRollupRequiredTitleRule struct {
	Message string
}

var _ StylistRollupRule = (*StylistRollupRequiredTitleRule)(nil)

func (s *StylistRollupRequiredTitleRule) Check(item *StylistRollup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistRollupMarginRangeRule struct {
	Min float64
	Max float64
}

var _ StylistRollupRule = (*StylistRollupMarginRangeRule)(nil)

func (s *StylistRollupMarginRangeRule) Check(item *StylistRollup) []string {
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

// StylistRollupValidator runs every rule of a stylist rollup.
type StylistRollupValidator struct {
	Rules []StylistRollupRule
}

func (s *StylistRollupValidator) Validate(item *StylistRollup) []string {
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

func (s *StylistRollupValidator) RequireValid(item *StylistRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistRollupValidator) ValidateAll(items []*StylistRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistRollupValidator() *StylistRollupValidator {
	return &StylistRollupValidator{
		Rules: []StylistRollupRule{
			&StylistRollupAllowedReviewerRule{Allowed: []string{"batched"}},
			&StylistRollupRequiredTitleRule{Message: "stylist rollup needs an entry"},
			&StylistRollupMarginRangeRule{Min: 5.9, Max: 614.8},
		},
	}
}

// StylistRollupFactor is one step of the stylist rollup calculation.
type StylistRollupFactor interface {
	Describe() string
	Adjust(item *StylistRollup, value float64) float64
}

type PercentStylistRollupAdjuster struct {
	Percent float64
}

var _ StylistRollupFactor = (*PercentStylistRollupAdjuster)(nil)

func (p *PercentStylistRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistRollupAdjuster) Adjust(item *StylistRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type StylistRollupMinimumOffsetAdjuster struct {
	Weight float64
}

var _ StylistRollupFactor = (*StylistRollupMinimumOffsetAdjuster)(nil)

func (s *StylistRollupMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", s.Weight)
}

func (s *StylistRollupMinimumOffsetAdjuster) Adjust(item *StylistRollup, value float64) float64 {
	return value + item.Minimum*s.Weight
}

type TitleStylistRollupAdjuster struct {
	Factors map[string]float64
}

var _ StylistRollupFactor = (*TitleStylistRollupAdjuster)(nil)

func (tsra *TitleStylistRollupAdjuster) Describe() string {
	return "by title"
}

func (tsra *TitleStylistRollupAdjuster) Adjust(item *StylistRollup, value float64) float64 {
	factor, ok := tsra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStylistRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistRollupFactor = (*FlaggedStylistRollupAdjuster)(nil)

func (f *FlaggedStylistRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistRollupAdjuster) Adjust(item *StylistRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistRollupEngine runs the stylist rollup steps in order and keeps a trace of each.
type StylistRollupEngine struct {
	Steps   []StylistRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistRollupEngine) Compute(item *StylistRollup) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistRollupEngine) EvaluateAll(items []*StylistRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistRollupEngine(flagsValue *flags.Registry) *StylistRollupEngine {
	return &StylistRollupEngine{
		Steps: []StylistRollupFactor{
			&PercentStylistRollupAdjuster{Percent: -16.2},
			&StylistRollupMinimumOffsetAdjuster{Weight: 0.06},
			&TitleStylistRollupAdjuster{Factors: map[string]float64{"north": 1.0}},
			&FlaggedStylistRollupAdjuster{Flags: flagsValue, Flag: "stylist-rollup-rolling", Percent: -4.2},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 90573.6,
	}
}

func StylistRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStylistRollupCode puts a stylist rollup code in its canonical SR- form.
func NormalizeStylistRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}
