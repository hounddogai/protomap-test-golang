package bundle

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

// OnboardingAssignmentStatus where a onboarding assignment is in its life cycle.
type OnboardingAssignmentStatus string

const (
	OnboardingAssignmentStatusOpen     OnboardingAssignmentStatus = "open"
	OnboardingAssignmentStatusInReview OnboardingAssignmentStatus = "in_review"
	OnboardingAssignmentStatusResolved OnboardingAssignmentStatus = "resolved"
	OnboardingAssignmentStatusReopened OnboardingAssignmentStatus = "reopened"
	OnboardingAssignmentStatusArchived OnboardingAssignmentStatus = "archived"
)

// OnboardingAssignment is one onboarding assignment, with what the planners need to act on it.
type OnboardingAssignment struct {
	Code      string
	Title     string
	BatchSize int
	Timezone  string
	PackSize  int
	Status    OnboardingAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingAssignment) IsTerminal() bool {
	switch o.Status {
	case OnboardingAssignmentStatusArchived:
		return true
	}
	return false
}

func (o *OnboardingAssignment) CanMoveTo(next OnboardingAssignmentStatus) bool {
	switch o.Status {
	case OnboardingAssignmentStatusOpen:
		switch next {
		case OnboardingAssignmentStatusReopened:
			return true
		}
		return false
	case OnboardingAssignmentStatusInReview:
		switch next {
		case OnboardingAssignmentStatusResolved:
			return true
		}
		return false
	case OnboardingAssignmentStatusResolved:
		return next == OnboardingAssignmentStatusReopened
	case OnboardingAssignmentStatusReopened:
		switch next {
		case OnboardingAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingAssignment) MoveTo(next OnboardingAssignmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding assignment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingAssignment) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OnboardingAssignment) WeightedLoad() float64 {
	return math.Round((float64(o.BatchSize)+float64(o.PackSize))*100) / 100
}

func (o *OnboardingAssignment) Copy() *OnboardingAssignment {
	return &OnboardingAssignment{
		Code:      o.Code,
		Title:     o.Title,
		BatchSize: o.BatchSize,
		Timezone:  o.Timezone,
		PackSize:  o.PackSize,
		Status:    o.Status,
	}
}

func (o *OnboardingAssignment) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingAssignment starts a onboarding assignment in status open.
func NewOnboardingAssignment(code string, title string) *OnboardingAssignment {
	return &OnboardingAssignment{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Timezone:  "",
		PackSize:  0,
		Status:    OnboardingAssignmentStatusOpen,
	}
}

// OnboardingAssignmentRule is a rule a onboarding assignment must pass. Check returns its problems, or none.
type OnboardingAssignmentRule interface {
	Check(item *OnboardingAssignment) []string
}

type OnboardingAssignmentRequiredTimezoneRule struct {
	Message string
}

var _ OnboardingAssignmentRule = (*OnboardingAssignmentRequiredTimezoneRule)(nil)

func (o *OnboardingAssignmentRequiredTimezoneRule) Check(item *OnboardingAssignment) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingAssignmentRule = (*OnboardingAssignmentCodeLengthRule)(nil)

func (o *OnboardingAssignmentCodeLengthRule) Check(item *OnboardingAssignment) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingAssignmentCodePrefixRule struct {
	Prefix string
}

var _ OnboardingAssignmentRule = (*OnboardingAssignmentCodePrefixRule)(nil)

func (o *OnboardingAssignmentCodePrefixRule) Check(item *OnboardingAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingAssignmentPackSizeRangeRule struct {
	Min int
	Max int
}

var _ OnboardingAssignmentRule = (*OnboardingAssignmentPackSizeRangeRule)(nil)

func (o *OnboardingAssignmentPackSizeRangeRule) Check(item *OnboardingAssignment) []string {
	value := item.PackSize
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, o.Max))
	}
	return problems
}

// OnboardingAssignmentValidator runs every rule of a onboarding assignment.
type OnboardingAssignmentValidator struct {
	Rules []OnboardingAssignmentRule
}

func (o *OnboardingAssignmentValidator) Validate(item *OnboardingAssignment) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingAssignmentValidator) RequireValid(item *OnboardingAssignment) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingAssignmentValidator) ValidateAll(items []*OnboardingAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingAssignmentValidator() *OnboardingAssignmentValidator {
	return &OnboardingAssignmentValidator{
		Rules: []OnboardingAssignmentRule{
			&OnboardingAssignmentRequiredTimezoneRule{Message: "onboarding assignment needs an entry"},
			&OnboardingAssignmentCodeLengthRule{MaxLength: 3600},
			&OnboardingAssignmentCodePrefixRule{Prefix: "ACM"},
			&OnboardingAssignmentPackSizeRangeRule{Min: 16, Max: 3600},
		},
	}
}

// OnboardingAssignmentFactor is one step of the onboarding assignment calculation.
type OnboardingAssignmentFactor interface {
	Describe() string
	Adjust(item *OnboardingAssignment, value float64) float64
}

type TieredOnboardingAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingAssignmentFactor = (*TieredOnboardingAssignmentAdjuster)(nil)

func (toaa *TieredOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toaa.Bounds))
}

func (toaa *TieredOnboardingAssignmentAdjuster) Adjust(item *OnboardingAssignment, value float64) float64 {
	for index := range len(toaa.Bounds) {
		if value <= toaa.Bounds[index] && index < len(toaa.Rates) {
			return value * toaa.Rates[index]
		}
	}
	return value
}

type FlaggedOnboardingAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingAssignmentFactor = (*FlaggedOnboardingAssignmentAdjuster)(nil)

func (f *FlaggedOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingAssignmentAdjuster) Adjust(item *OnboardingAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumOnboardingAssignmentAdjuster struct {
	Minimum float64
}

var _ OnboardingAssignmentFactor = (*MinimumOnboardingAssignmentAdjuster)(nil)

func (m *MinimumOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingAssignmentAdjuster) Adjust(item *OnboardingAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOnboardingAssignmentAdjuster struct {
	Percent float64
}

var _ OnboardingAssignmentFactor = (*PercentOnboardingAssignmentAdjuster)(nil)

func (p *PercentOnboardingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingAssignmentAdjuster) Adjust(item *OnboardingAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OnboardingAssignmentEngine runs the onboarding assignment steps in order and keeps a trace of each.
type OnboardingAssignmentEngine struct {
	Steps   []OnboardingAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingAssignmentEngine) Run(item *OnboardingAssignment) float64 {
	current := item.WeightedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingAssignmentEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingAssignmentEngine) EvaluateAll(items []*OnboardingAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingAssignmentEngine(flagsValue *flags.Registry) *OnboardingAssignmentEngine {
	return &OnboardingAssignmentEngine{
		Steps: []OnboardingAssignmentFactor{
			&TieredOnboardingAssignmentAdjuster{
				Bounds: []float64{2808.0, 9157.0, 9747.0},
				Rates:  []float64{0.89, 1.15, 0.93},
			},
			&FlaggedOnboardingAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "onboarding-assignment-tiered",
				Percent: -8.7,
			},
			&MinimumOnboardingAssignmentAdjuster{Minimum: 49.1},
			&PercentOnboardingAssignmentAdjuster{Percent: 9.2},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 48058.1,
	}
}

// OnboardingAssignmentReport totals of onboarding assignments by title.
type OnboardingAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingAssignmentReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingAssignmentReport(title string, items []*OnboardingAssignment, clockValue clock.Clock) *OnboardingAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &OnboardingAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeOnboardingAssignment runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingAssignment() int {
	policy := retry.DefaultPolicy("onboarding-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOnboardingAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
