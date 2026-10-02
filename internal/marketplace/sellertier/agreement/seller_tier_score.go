package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierScoreStatus where a seller tier score is in its life cycle.
type SellerTierScoreStatus string

const (
	SellerTierScoreStatusPlanned    SellerTierScoreStatus = "planned"
	SellerTierScoreStatusScheduled  SellerTierScoreStatus = "scheduled"
	SellerTierScoreStatusInProgress SellerTierScoreStatus = "in_progress"
	SellerTierScoreStatusCompleted  SellerTierScoreStatus = "completed"
	SellerTierScoreStatusCancelled  SellerTierScoreStatus = "cancelled"
)

// SellerTierScore is the record of a seller tier score and its current status.
type SellerTierScore struct {
	Code            string
	Title           string
	Limit           int
	Segment         string
	DurationMinutes int
	Status          SellerTierScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierScore) IsTerminal() bool {
	switch s.Status {
	case SellerTierScoreStatusCancelled:
		return true
	}
	return false
}

func (s *SellerTierScore) CanMoveTo(next SellerTierScoreStatus) bool {
	switch s.Status {
	case SellerTierScoreStatusPlanned:
		return next == SellerTierScoreStatusScheduled || next == SellerTierScoreStatusInProgress
	case SellerTierScoreStatusScheduled:
		switch next {
		case SellerTierScoreStatusInProgress, SellerTierScoreStatusCompleted:
			return true
		}
		return false
	case SellerTierScoreStatusInProgress:
		switch next {
		case SellerTierScoreStatusCompleted, SellerTierScoreStatusCancelled:
			return true
		}
		return false
	case SellerTierScoreStatusCompleted:
		switch next {
		case SellerTierScoreStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierScore) MoveTo(next SellerTierScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierScore) Label() string {
	return fmt.Sprintf("%v %v", "seller tier score", s.Code)
}

func (s *SellerTierScore) EffectiveValue() float64 {
	return math.Round((float64(s.Limit)-float64(s.DurationMinutes))*100) / 100
}

func (s *SellerTierScore) Copy() *SellerTierScore {
	return &SellerTierScore{
		Code:            s.Code,
		Title:           s.Title,
		Limit:           s.Limit,
		Segment:         s.Segment,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *SellerTierScore) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSellerTierScore starts a seller tier score in status planned.
func NewSellerTierScore(code string, title string) *SellerTierScore {
	return &SellerTierScore{
		Code:            code,
		Title:           title,
		Limit:           0,
		Segment:         "",
		DurationMinutes: 0,
		Status:          SellerTierScoreStatusPlanned,
	}
}

// SellerTierScoreRule is a rule a seller tier score must pass. Check returns its problems, or none.
type SellerTierScoreRule interface {
	Check(item *SellerTierScore) []string
}

type SellerTierScoreAllowedTitleRule struct {
	Allowed []string
}

var _ SellerTierScoreRule = (*SellerTierScoreAllowedTitleRule)(nil)

func (s *SellerTierScoreAllowedTitleRule) Check(item *SellerTierScore) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type SellerTierScoreDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ SellerTierScoreRule = (*SellerTierScoreDurationMinutesRangeRule)(nil)

func (s *SellerTierScoreDurationMinutesRangeRule) Check(item *SellerTierScore) []string {
	value := item.DurationMinutes
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierScoreRequiredSegmentRule struct {
	Message string
}

var _ SellerTierScoreRule = (*SellerTierScoreRequiredSegmentRule)(nil)

func (s *SellerTierScoreRequiredSegmentRule) Check(item *SellerTierScore) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierScoreSegmentLengthRule struct {
	MaxLength int
}

var _ SellerTierScoreRule = (*SellerTierScoreSegmentLengthRule)(nil)

func (s *SellerTierScoreSegmentLengthRule) Check(item *SellerTierScore) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierScoreRequiredTitleRule struct {
	Message string
}

var _ SellerTierScoreRule = (*SellerTierScoreRequiredTitleRule)(nil)

func (s *SellerTierScoreRequiredTitleRule) Check(item *SellerTierScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierScoreTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierScoreRule = (*SellerTierScoreTitleLengthRule)(nil)

func (s *SellerTierScoreTitleLengthRule) Check(item *SellerTierScore) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierScoreValidator runs every rule of a seller tier score.
type SellerTierScoreValidator struct {
	Rules []SellerTierScoreRule
}

func (s *SellerTierScoreValidator) Validate(item *SellerTierScore) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierScoreValidator) RequireValid(item *SellerTierScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierScoreValidator) ValidateAll(items []*SellerTierScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierScoreValidator() *SellerTierScoreValidator {
	return &SellerTierScoreValidator{
		Rules: []SellerTierScoreRule{
			&SellerTierScoreAllowedTitleRule{Allowed: []string{"lenient", "regional"}},
			&SellerTierScoreDurationMinutesRangeRule{Min: 16, Max: 3600},
			&SellerTierScoreRequiredSegmentRule{Message: "seller tier score needs this field"},
			&SellerTierScoreSegmentLengthRule{MaxLength: 3600},
			&SellerTierScoreRequiredTitleRule{Message: "seller tier score needs a value"},
			&SellerTierScoreTitleLengthRule{MaxLength: 32},
		},
	}
}

// SellerTierScoreModifier is one step of the seller tier score calculation.
type SellerTierScoreModifier interface {
	Describe() string
	Adjust(item *SellerTierScore, value float64) float64
}

type RoundingSellerTierScoreAdjuster struct {
	Step float64
}

var _ SellerTierScoreModifier = (*RoundingSellerTierScoreAdjuster)(nil)

func (r *RoundingSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierScoreAdjuster) Adjust(item *SellerTierScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedSellerTierScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierScoreModifier = (*FlaggedSellerTierScoreAdjuster)(nil)

func (f *FlaggedSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierScoreAdjuster) Adjust(item *SellerTierScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSellerTierScoreAdjuster struct {
	Cap float64
}

var _ SellerTierScoreModifier = (*CapSellerTierScoreAdjuster)(nil)

func (c *CapSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierScoreAdjuster) Adjust(item *SellerTierScore, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSellerTierScoreAdjuster struct {
	Percent float64
}

var _ SellerTierScoreModifier = (*PercentSellerTierScoreAdjuster)(nil)

func (p *PercentSellerTierScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierScoreAdjuster) Adjust(item *SellerTierScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SellerTierScoreEngine runs the seller tier score steps in order and keeps a trace of each.
type SellerTierScoreEngine struct {
	Steps   []SellerTierScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierScoreEngine) Price(item *SellerTierScore) float64 {
	current := item.EffectiveValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierScoreEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierScoreEngine) EvaluateAll(items []*SellerTierScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierScoreEngine(flagsValue *flags.Registry) *SellerTierScoreEngine {
	return &SellerTierScoreEngine{
		Steps: []SellerTierScoreModifier{
			&RoundingSellerTierScoreAdjuster{Step: 1.0},
			&FlaggedSellerTierScoreAdjuster{Flags: flagsValue, Flag: "seller-tier-score-global", Percent: -1.8},
			&CapSellerTierScoreAdjuster{Cap: 20633.0},
			&PercentSellerTierScoreAdjuster{Percent: -7.8},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 9941.8,
	}
}

// NormalizeSellerTierScoreCode puts a seller tier score code in its canonical STS- form.
func NormalizeSellerTierScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STS-") {
		return clean
	}
	return fmt.Sprintf("STS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeSellerTierScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
