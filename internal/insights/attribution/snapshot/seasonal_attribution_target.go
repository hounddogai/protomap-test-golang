package snapshot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalAttributionTargetStatus where a seasonal attribution target is in its life cycle.
type SeasonalAttributionTargetStatus string

const (
	SeasonalAttributionTargetStatusPlanned    SeasonalAttributionTargetStatus = "planned"
	SeasonalAttributionTargetStatusScheduled  SeasonalAttributionTargetStatus = "scheduled"
	SeasonalAttributionTargetStatusInProgress SeasonalAttributionTargetStatus = "in_progress"
	SeasonalAttributionTargetStatusCompleted  SeasonalAttributionTargetStatus = "completed"
	SeasonalAttributionTargetStatusCancelled  SeasonalAttributionTargetStatus = "cancelled"
)

// SeasonalAttributionTarget is a seasonal attribution target. Its code is unique within a tenant.
type SeasonalAttributionTarget struct {
	Code       string
	Name       string
	MarginRate float64
	BasketSize int
	Attempts   int
	Status     SeasonalAttributionTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAttributionTarget) IsTerminal() bool {
	switch s.Status {
	case SeasonalAttributionTargetStatusCancelled:
		return true
	}
	return false
}

func (s *SeasonalAttributionTarget) CanMoveTo(next SeasonalAttributionTargetStatus) bool {
	switch s.Status {
	case SeasonalAttributionTargetStatusPlanned:
		switch next {
		case SeasonalAttributionTargetStatusInProgress:
			return true
		}
		return false
	case SeasonalAttributionTargetStatusScheduled:
		switch next {
		case SeasonalAttributionTargetStatusInProgress, SeasonalAttributionTargetStatusCancelled:
			return true
		}
		return false
	case SeasonalAttributionTargetStatusInProgress:
		switch next {
		case SeasonalAttributionTargetStatusCompleted, SeasonalAttributionTargetStatusCancelled:
			return true
		}
		return false
	case SeasonalAttributionTargetStatusCompleted:
		return next == SeasonalAttributionTargetStatusCancelled
	}
	return false
}

func (s *SeasonalAttributionTarget) MoveTo(next SeasonalAttributionTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal attribution target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalAttributionTarget) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SeasonalAttributionTarget) WeightedTotal() float64 {
	return math.Round((float64(s.Attempts)-float64(s.BasketSize))*100) / 100
}

func (s *SeasonalAttributionTarget) Copy() *SeasonalAttributionTarget {
	return &SeasonalAttributionTarget{
		Code:       s.Code,
		Name:       s.Name,
		MarginRate: s.MarginRate,
		BasketSize: s.BasketSize,
		Attempts:   s.Attempts,
		Status:     s.Status,
	}
}

func (s *SeasonalAttributionTarget) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalAttributionTarget starts a seasonal attribution target in status planned.
func NewSeasonalAttributionTarget(code string, name string) *SeasonalAttributionTarget {
	return &SeasonalAttributionTarget{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		BasketSize: 0,
		Attempts:   0,
		Status:     SeasonalAttributionTargetStatusPlanned,
	}
}

// SeasonalAttributionTargetRule is a rule a seasonal attribution target must pass. Check returns its
// problems, or none.
type SeasonalAttributionTargetRule interface {
	Check(item *SeasonalAttributionTarget) []string
}

type SeasonalAttributionTargetCodePrefixRule struct {
	Prefix string
}

var _ SeasonalAttributionTargetRule = (*SeasonalAttributionTargetCodePrefixRule)(nil)

func (s *SeasonalAttributionTargetCodePrefixRule) Check(item *SeasonalAttributionTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalAttributionTargetAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalAttributionTargetRule = (*SeasonalAttributionTargetAllowedCodeRule)(nil)

func (s *SeasonalAttributionTargetAllowedCodeRule) Check(item *SeasonalAttributionTarget) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type SeasonalAttributionTargetNameLengthRule struct {
	MaxLength int
}

var _ SeasonalAttributionTargetRule = (*SeasonalAttributionTargetNameLengthRule)(nil)

func (s *SeasonalAttributionTargetNameLengthRule) Check(item *SeasonalAttributionTarget) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAttributionTargetRequiredCodeRule struct {
	Message string
}

var _ SeasonalAttributionTargetRule = (*SeasonalAttributionTargetRequiredCodeRule)(nil)

func (s *SeasonalAttributionTargetRequiredCodeRule) Check(item *SeasonalAttributionTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalAttributionTargetValidator runs every rule of a seasonal attribution target.
type SeasonalAttributionTargetValidator struct {
	Rules []SeasonalAttributionTargetRule
}

func (s *SeasonalAttributionTargetValidator) Validate(item *SeasonalAttributionTarget) []string {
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

func (s *SeasonalAttributionTargetValidator) RequireValid(item *SeasonalAttributionTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAttributionTargetValidator) ValidateAll(items []*SeasonalAttributionTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAttributionTargetValidator() *SeasonalAttributionTargetValidator {
	return &SeasonalAttributionTargetValidator{
		Rules: []SeasonalAttributionTargetRule{
			&SeasonalAttributionTargetCodePrefixRule{Prefix: "X"},
			&SeasonalAttributionTargetAllowedCodeRule{Allowed: []string{}},
			&SeasonalAttributionTargetNameLengthRule{MaxLength: 16},
			&SeasonalAttributionTargetRequiredCodeRule{Message: "seasonal attribution target needs this field"},
		},
	}
}

// SeasonalAttributionTargetModifier is one step of the seasonal attribution target calculation.
type SeasonalAttributionTargetModifier interface {
	Describe() string
	Adjust(item *SeasonalAttributionTarget, value float64) float64
}

type FlaggedSeasonalAttributionTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalAttributionTargetModifier = (*FlaggedSeasonalAttributionTargetAdjuster)(nil)

func (f *FlaggedSeasonalAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalAttributionTargetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSeasonalAttributionTargetAdjuster struct {
	Minimum float64
}

var _ SeasonalAttributionTargetModifier = (*MinimumSeasonalAttributionTargetAdjuster)(nil)

func (m *MinimumSeasonalAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalAttributionTargetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingSeasonalAttributionTargetAdjuster struct {
	Step float64
}

var _ SeasonalAttributionTargetModifier = (*RoundingSeasonalAttributionTargetAdjuster)(nil)

func (r *RoundingSeasonalAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalAttributionTargetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SeasonalAttributionTargetBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalAttributionTargetModifier = (*SeasonalAttributionTargetBasketSizeOffsetAdjuster)(nil)

func (s *SeasonalAttributionTargetBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", s.Weight)
}

func (s *SeasonalAttributionTargetBasketSizeOffsetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	return value + float64(item.BasketSize)*s.Weight
}

type CapSeasonalAttributionTargetAdjuster struct {
	Cap float64
}

var _ SeasonalAttributionTargetModifier = (*CapSeasonalAttributionTargetAdjuster)(nil)

func (c *CapSeasonalAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalAttributionTargetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSeasonalAttributionTargetAdjuster struct {
	Percent float64
}

var _ SeasonalAttributionTargetModifier = (*PercentSeasonalAttributionTargetAdjuster)(nil)

func (p *PercentSeasonalAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalAttributionTargetAdjuster) Adjust(item *SeasonalAttributionTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SeasonalAttributionTargetEngine runs the seasonal attribution target steps in order and keeps a trace of
// each.
type SeasonalAttributionTargetEngine struct {
	Steps   []SeasonalAttributionTargetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAttributionTargetEngine) Compute(item *SeasonalAttributionTarget) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalAttributionTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAttributionTargetEngine) EvaluateAll(items []*SeasonalAttributionTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalAttributionTargetEngine(flagsValue *flags.Registry) *SeasonalAttributionTargetEngine {
	return &SeasonalAttributionTargetEngine{
		Steps: []SeasonalAttributionTargetModifier{
			&FlaggedSeasonalAttributionTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-attribution-target-manual",
				Percent: -7.5,
			},
			&MinimumSeasonalAttributionTargetAdjuster{Minimum: 38.3},
			&RoundingSeasonalAttributionTargetAdjuster{Step: 0.5},
			&SeasonalAttributionTargetBasketSizeOffsetAdjuster{Weight: 0.04},
			&CapSeasonalAttributionTargetAdjuster{Cap: 17426.0},
			&PercentSeasonalAttributionTargetAdjuster{Percent: -17.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 13500.9,
	}
}

// SeasonalAttributionTargetReport totals of seasonal attribution targets by name.
type SeasonalAttributionTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalAttributionTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalAttributionTargetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSeasonalAttributionTargetReport(title string, items []*SeasonalAttributionTarget, clockValue clock.Clock) *SeasonalAttributionTargetReport {
	groups := collections.GroupBy(items, func(entry *SeasonalAttributionTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalAttributionTarget) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalAttributionTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSeasonalAttributionTarget runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalAttributionTarget() int {
	policy := retry.DefaultPolicy("seasonal-attribution-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SeasonalAttributionTargetBudgetFit counts how many amounts fit in a budget of 77215.0, in order.
func SeasonalAttributionTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77215.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalAttributionTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
