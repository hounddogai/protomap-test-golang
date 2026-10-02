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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledVarianceSegmentStatus where a scheduled variance segment is in its life cycle.
type ScheduledVarianceSegmentStatus string

const (
	ScheduledVarianceSegmentStatusPlanned    ScheduledVarianceSegmentStatus = "planned"
	ScheduledVarianceSegmentStatusScheduled  ScheduledVarianceSegmentStatus = "scheduled"
	ScheduledVarianceSegmentStatusInProgress ScheduledVarianceSegmentStatus = "in_progress"
	ScheduledVarianceSegmentStatusCompleted  ScheduledVarianceSegmentStatus = "completed"
	ScheduledVarianceSegmentStatusCancelled  ScheduledVarianceSegmentStatus = "cancelled"
)

// ScheduledVarianceSegment is a scheduled variance segment as the variance team keeps it.
type ScheduledVarianceSegment struct {
	Code     string
	Name     string
	Priority int
	Channel  string
	VendorID string
	Status   ScheduledVarianceSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledVarianceSegment) IsTerminal() bool {
	switch s.Status {
	case ScheduledVarianceSegmentStatusCancelled:
		return true
	}
	return false
}

func (s *ScheduledVarianceSegment) CanMoveTo(next ScheduledVarianceSegmentStatus) bool {
	switch s.Status {
	case ScheduledVarianceSegmentStatusPlanned:
		switch next {
		case ScheduledVarianceSegmentStatusScheduled, ScheduledVarianceSegmentStatusInProgress:
			return true
		}
		return false
	case ScheduledVarianceSegmentStatusScheduled:
		switch next {
		case ScheduledVarianceSegmentStatusCompleted, ScheduledVarianceSegmentStatusCancelled:
			return true
		}
		return false
	case ScheduledVarianceSegmentStatusInProgress:
		switch next {
		case ScheduledVarianceSegmentStatusCompleted, ScheduledVarianceSegmentStatusCancelled:
			return true
		}
		return false
	case ScheduledVarianceSegmentStatusCompleted:
		switch next {
		case ScheduledVarianceSegmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledVarianceSegment) MoveTo(next ScheduledVarianceSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled variance segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledVarianceSegment) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ScheduledVarianceSegment) MeasuredValue() float64 {
	return float64(s.Priority)
}

func (s *ScheduledVarianceSegment) Copy() *ScheduledVarianceSegment {
	return &ScheduledVarianceSegment{
		Code:     s.Code,
		Name:     s.Name,
		Priority: s.Priority,
		Channel:  s.Channel,
		VendorID: s.VendorID,
		Status:   s.Status,
	}
}

func (s *ScheduledVarianceSegment) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScheduledVarianceSegment starts a scheduled variance segment in status planned.
func NewScheduledVarianceSegment(code string, name string) *ScheduledVarianceSegment {
	return &ScheduledVarianceSegment{
		Code:     code,
		Name:     name,
		Priority: 0,
		Channel:  "",
		VendorID: "",
		Status:   ScheduledVarianceSegmentStatusPlanned,
	}
}

// ScheduledVarianceSegmentRule is a rule a scheduled variance segment must pass. Check returns its problems,
// or none.
type ScheduledVarianceSegmentRule interface {
	Check(item *ScheduledVarianceSegment) []string
}

type ScheduledVarianceSegmentAllowedNameRule struct {
	Allowed []string
}

var _ ScheduledVarianceSegmentRule = (*ScheduledVarianceSegmentAllowedNameRule)(nil)

func (s *ScheduledVarianceSegmentAllowedNameRule) Check(item *ScheduledVarianceSegment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is unknown", item.Name)}
	}
	return []string{}
}

type ScheduledVarianceSegmentRequiredChannelRule struct {
	Message string
}

var _ ScheduledVarianceSegmentRule = (*ScheduledVarianceSegmentRequiredChannelRule)(nil)

func (s *ScheduledVarianceSegmentRequiredChannelRule) Check(item *ScheduledVarianceSegment) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledVarianceSegmentPriorityRangeRule struct {
	Min int
	Max int
}

var _ ScheduledVarianceSegmentRule = (*ScheduledVarianceSegmentPriorityRangeRule)(nil)

func (s *ScheduledVarianceSegmentPriorityRangeRule) Check(item *ScheduledVarianceSegment) []string {
	value := item.Priority
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledVarianceSegmentCodePrefixRule struct {
	Prefix string
}

var _ ScheduledVarianceSegmentRule = (*ScheduledVarianceSegmentCodePrefixRule)(nil)

func (s *ScheduledVarianceSegmentCodePrefixRule) Check(item *ScheduledVarianceSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScheduledVarianceSegmentValidator runs every rule of a scheduled variance segment.
type ScheduledVarianceSegmentValidator struct {
	Rules []ScheduledVarianceSegmentRule
}

func (s *ScheduledVarianceSegmentValidator) Validate(item *ScheduledVarianceSegment) []string {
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

func (s *ScheduledVarianceSegmentValidator) RequireValid(item *ScheduledVarianceSegment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledVarianceSegmentValidator) ValidateAll(items []*ScheduledVarianceSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledVarianceSegmentValidator() *ScheduledVarianceSegmentValidator {
	return &ScheduledVarianceSegmentValidator{
		Rules: []ScheduledVarianceSegmentRule{
			&ScheduledVarianceSegmentAllowedNameRule{Allowed: []string{}},
			&ScheduledVarianceSegmentRequiredChannelRule{Message: "scheduled variance segment needs a value"},
			&ScheduledVarianceSegmentPriorityRangeRule{Min: 80, Max: 86400},
			&ScheduledVarianceSegmentCodePrefixRule{Prefix: "X"},
		},
	}
}

// ScheduledVarianceSegmentModifier is one step of the scheduled variance segment calculation.
type ScheduledVarianceSegmentModifier interface {
	Describe() string
	Adjust(item *ScheduledVarianceSegment, value float64) float64
}

type PercentScheduledVarianceSegmentAdjuster struct {
	Percent float64
}

var _ ScheduledVarianceSegmentModifier = (*PercentScheduledVarianceSegmentAdjuster)(nil)

func (p *PercentScheduledVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledVarianceSegmentAdjuster) Adjust(item *ScheduledVarianceSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScheduledVarianceSegmentAdjuster struct {
	Minimum float64
}

var _ ScheduledVarianceSegmentModifier = (*MinimumScheduledVarianceSegmentAdjuster)(nil)

func (m *MinimumScheduledVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledVarianceSegmentAdjuster) Adjust(item *ScheduledVarianceSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapScheduledVarianceSegmentAdjuster struct {
	Cap float64
}

var _ ScheduledVarianceSegmentModifier = (*CapScheduledVarianceSegmentAdjuster)(nil)

func (c *CapScheduledVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledVarianceSegmentAdjuster) Adjust(item *ScheduledVarianceSegment, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledVarianceSegmentEngine runs the scheduled variance segment steps in order and keeps a trace of
// each.
type ScheduledVarianceSegmentEngine struct {
	Steps   []ScheduledVarianceSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledVarianceSegmentEngine) Run(item *ScheduledVarianceSegment) float64 {
	current := item.MeasuredValue()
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

func (s *ScheduledVarianceSegmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledVarianceSegmentEngine) EvaluateAll(items []*ScheduledVarianceSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledVarianceSegmentEngine() *ScheduledVarianceSegmentEngine {
	return &ScheduledVarianceSegmentEngine{
		Steps: []ScheduledVarianceSegmentModifier{
			&PercentScheduledVarianceSegmentAdjuster{Percent: 23.8},
			&MinimumScheduledVarianceSegmentAdjuster{Minimum: 1.0},
			&CapScheduledVarianceSegmentAdjuster{Cap: 2555.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 82447.8,
	}
}

// ScheduledVarianceSegmentReport totals of scheduled variance segments by channel.
type ScheduledVarianceSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledVarianceSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledVarianceSegmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildScheduledVarianceSegmentReport(title string, items []*ScheduledVarianceSegment, clockValue clock.Clock) *ScheduledVarianceSegmentReport {
	groups := collections.GroupBy(items, func(entry *ScheduledVarianceSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledVarianceSegment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledVarianceSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledVarianceSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledVarianceSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
