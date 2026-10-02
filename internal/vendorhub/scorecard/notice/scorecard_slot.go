package notice

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardSlotStatus where a scorecard slot is in its life cycle.
type ScorecardSlotStatus string

const (
	ScorecardSlotStatusProposed  ScorecardSlotStatus = "proposed"
	ScorecardSlotStatusApproved  ScorecardSlotStatus = "approved"
	ScorecardSlotStatusRejected  ScorecardSlotStatus = "rejected"
	ScorecardSlotStatusWithdrawn ScorecardSlotStatus = "withdrawn"
)

// ScorecardSlot is a scorecard slot as the scorecard team keeps it.
type ScorecardSlot struct {
	Code        string
	Label       string
	StartsAt    int
	Budget      float64
	Active      bool
	Phone       string
	CreatedAt   int
	ExternalRef string
	Status      ScorecardSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardSlot) IsTerminal() bool {
	switch s.Status {
	case ScorecardSlotStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScorecardSlot) CanMoveTo(next ScorecardSlotStatus) bool {
	switch s.Status {
	case ScorecardSlotStatusProposed:
		return next == ScorecardSlotStatusApproved || next == ScorecardSlotStatusRejected
	case ScorecardSlotStatusApproved:
		switch next {
		case ScorecardSlotStatusWithdrawn:
			return true
		}
		return false
	case ScorecardSlotStatusRejected:
		return next == ScorecardSlotStatusWithdrawn
	}
	return false
}

func (s *ScorecardSlot) MoveTo(next ScorecardSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardSlot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScorecardSlot) ProjectedValue() float64 {
	return math.Round((float64(s.CreatedAt)-float64(s.StartsAt))*100) / 100
}

func (s *ScorecardSlot) Copy() *ScorecardSlot {
	return &ScorecardSlot{
		Code:        s.Code,
		Label:       s.Label,
		StartsAt:    s.StartsAt,
		Budget:      s.Budget,
		Active:      s.Active,
		Phone:       s.Phone,
		CreatedAt:   s.CreatedAt,
		ExternalRef: s.ExternalRef,
		Status:      s.Status,
	}
}

func (s *ScorecardSlot) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardSlot starts a scorecard slot in status proposed.
func NewScorecardSlot(code string, label string) *ScorecardSlot {
	return &ScorecardSlot{
		Code:        code,
		Label:       label,
		StartsAt:    0,
		Budget:      0.0,
		Active:      false,
		Phone:       "",
		CreatedAt:   0,
		ExternalRef: "",
		Status:      ScorecardSlotStatusProposed,
	}
}

// ScorecardSlotRule is a rule a scorecard slot must pass. Check returns its problems, or none.
type ScorecardSlotRule interface {
	Check(item *ScorecardSlot) []string
}

type ScorecardSlotCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ScorecardSlotRule = (*ScorecardSlotCreatedAtRangeRule)(nil)

func (s *ScorecardSlotCreatedAtRangeRule) Check(item *ScorecardSlot) []string {
	value := item.CreatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardSlotRequiredPhoneRule struct {
	Message string
}

var _ ScorecardSlotRule = (*ScorecardSlotRequiredPhoneRule)(nil)

func (s *ScorecardSlotRequiredPhoneRule) Check(item *ScorecardSlot) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardSlotActiveGuardRule struct {
	Limit int
}

var _ ScorecardSlotRule = (*ScorecardSlotActiveGuardRule)(nil)

func (s *ScorecardSlotActiveGuardRule) Check(item *ScorecardSlot) []string {
	if item.Active && item.StartsAt > s.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while active", item.StartsAt, s.Limit)}
	}
	return []string{}
}

type ScorecardSlotAllowedCodeRule struct {
	Allowed []string
}

var _ ScorecardSlotRule = (*ScorecardSlotAllowedCodeRule)(nil)

func (s *ScorecardSlotAllowedCodeRule) Check(item *ScorecardSlot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type ScorecardSlotBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardSlotRule = (*ScorecardSlotBudgetRangeRule)(nil)

func (s *ScorecardSlotBudgetRangeRule) Check(item *ScorecardSlot) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ScorecardSlotValidator runs every rule of a scorecard slot.
type ScorecardSlotValidator struct {
	Rules []ScorecardSlotRule
}

func (s *ScorecardSlotValidator) Validate(item *ScorecardSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardSlotValidator) RequireValid(item *ScorecardSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardSlotValidator) ValidateAll(items []*ScorecardSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardSlotValidator() *ScorecardSlotValidator {
	return &ScorecardSlotValidator{
		Rules: []ScorecardSlotRule{
			&ScorecardSlotCreatedAtRangeRule{Min: 64, Max: 80},
			&ScorecardSlotRequiredPhoneRule{Message: "scorecard slot needs a value"},
			&ScorecardSlotActiveGuardRule{Limit: 120},
			&ScorecardSlotAllowedCodeRule{Allowed: []string{}},
			&ScorecardSlotBudgetRangeRule{Min: 6.5, Max: 2016.2},
		},
	}
}

// ScorecardSlotAdjuster is one step of the scorecard slot calculation.
type ScorecardSlotAdjuster interface {
	Describe() string
	Adjust(item *ScorecardSlot, value float64) float64
}

type TieredScorecardSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardSlotAdjuster = (*TieredScorecardSlotAdjuster)(nil)

func (tssa *TieredScorecardSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredScorecardSlotAdjuster) Adjust(item *ScorecardSlot, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type RoundingScorecardSlotAdjuster struct {
	Step float64
}

var _ ScorecardSlotAdjuster = (*RoundingScorecardSlotAdjuster)(nil)

func (r *RoundingScorecardSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardSlotAdjuster) Adjust(item *ScorecardSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentScorecardSlotAdjuster struct {
	Percent float64
}

var _ ScorecardSlotAdjuster = (*PercentScorecardSlotAdjuster)(nil)

func (p *PercentScorecardSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardSlotAdjuster) Adjust(item *ScorecardSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedScorecardSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardSlotAdjuster = (*FlaggedScorecardSlotAdjuster)(nil)

func (f *FlaggedScorecardSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardSlotAdjuster) Adjust(item *ScorecardSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScorecardSlotEngine runs the scorecard slot steps in order and keeps a trace of each.
type ScorecardSlotEngine struct {
	Steps   []ScorecardSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardSlotEngine) Run(item *ScorecardSlot) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardSlotEngine) EvaluateAll(items []*ScorecardSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardSlotEngine(flagsValue *flags.Registry) *ScorecardSlotEngine {
	return &ScorecardSlotEngine{
		Steps: []ScorecardSlotAdjuster{
			&TieredScorecardSlotAdjuster{
				Bounds: []float64{1268.0, 1579.0, 2514.0, 6345.0},
				Rates:  []float64{1.1, 1.12, 1.14, 0.88},
			},
			&RoundingScorecardSlotAdjuster{Step: 0.05},
			&PercentScorecardSlotAdjuster{Percent: -11.3},
			&FlaggedScorecardSlotAdjuster{Flags: flagsValue, Flag: "scorecard-slot-legacy", Percent: -1.4},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 41367.7,
	}
}

// ScorecardSlotView how screens and exports show a scorecard slot.
type ScorecardSlotView struct {
	Code         string
	Label        string
	StartsAtText string
	Budget       string
	Active       string
	PhoneText    string
	CreatedAt    string
	ExternalRef  string
	StatusLabel  string
}

func ToScorecardSlotView(item *ScorecardSlot) *ScorecardSlotView {
	return &ScorecardSlotView{
		Code:         text.Truncate(item.Code, 80),
		Label:        item.Label,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		PhoneText:    item.Phone,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		ExternalRef:  item.ExternalRef,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardSlotViews(items []*ScorecardSlot) []*ScorecardSlotView {
	views := []*ScorecardSlotView{}
	for _, item := range items {
		views = append(views, ToScorecardSlotView(item))
	}
	return views
}

func SumScorecardSlotView(view *ScorecardSlotView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedStartsAt) + parsedBudget + float64(parsedCreatedAt), nil
}

func ScorecardSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeScorecardSlot runs the default retry policy against a probe that succeeds late.
func ProbeScorecardSlot() int {
	policy := retry.DefaultPolicy("scorecard-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeScorecardSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScorecardSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
