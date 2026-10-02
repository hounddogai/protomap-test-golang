// Package overrideitem holds the shift override records of storeops's shift work, and the rules, stores, and
// calculations around them.
package overrideitem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftOverrideStatus where a shift override is in its life cycle.
type ShiftOverrideStatus string

const (
	ShiftOverrideStatusNew     ShiftOverrideStatus = "new"
	ShiftOverrideStatusQueued  ShiftOverrideStatus = "queued"
	ShiftOverrideStatusRunning ShiftOverrideStatus = "running"
	ShiftOverrideStatusDone    ShiftOverrideStatus = "done"
	ShiftOverrideStatusFailed  ShiftOverrideStatus = "failed"
)

// ShiftOverride is one shift override, with what the planners need to act on it.
type ShiftOverride struct {
	Code         string
	Label        string
	Revision     int
	Tags         []string
	LeadTimeDays int
	EndsAt       int
	StartsAt     int
	Status       ShiftOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftOverride) IsTerminal() bool {
	switch s.Status {
	case ShiftOverrideStatusFailed:
		return true
	}
	return false
}

func (s *ShiftOverride) CanMoveTo(next ShiftOverrideStatus) bool {
	switch s.Status {
	case ShiftOverrideStatusNew:
		return next == ShiftOverrideStatusQueued
	case ShiftOverrideStatusQueued:
		switch next {
		case ShiftOverrideStatusRunning, ShiftOverrideStatusDone:
			return true
		}
		return false
	case ShiftOverrideStatusRunning:
		return next == ShiftOverrideStatusFailed
	case ShiftOverrideStatusDone:
		return next == ShiftOverrideStatusFailed
	}
	return false
}

func (s *ShiftOverride) MoveTo(next ShiftOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *ShiftOverride) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShiftOverride) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftOverride) NetExposure() float64 {
	return math.Round((float64(s.StartsAt)-float64(s.EndsAt))*100) / 100
}

func (s *ShiftOverride) Copy() *ShiftOverride {
	return &ShiftOverride{
		Code:         s.Code,
		Label:        s.Label,
		Revision:     s.Revision,
		Tags:         s.Tags,
		LeadTimeDays: s.LeadTimeDays,
		EndsAt:       s.EndsAt,
		StartsAt:     s.StartsAt,
		Status:       s.Status,
	}
}

func (s *ShiftOverride) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShiftOverride starts a shift override in status new.
func NewShiftOverride(code string, label string) *ShiftOverride {
	return &ShiftOverride{
		Code:         code,
		Label:        label,
		Revision:     0,
		Tags:         []string{},
		LeadTimeDays: 0,
		EndsAt:       0,
		StartsAt:     0,
		Status:       ShiftOverrideStatusNew,
	}
}

// ShiftOverrideRule is a rule a shift override must pass. Check returns its problems, or none.
type ShiftOverrideRule interface {
	Check(item *ShiftOverride) []string
}

type ShiftOverrideWindowRule struct {
	MaxSpan int
}

var _ ShiftOverrideRule = (*ShiftOverrideWindowRule)(nil)

func (s *ShiftOverrideWindowRule) Check(item *ShiftOverride) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if s.MaxSpan > 0 && item.EndsAt-item.StartsAt > s.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", s.MaxSpan)}
	}
	return []string{}
}

type ShiftOverrideStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ShiftOverrideRule = (*ShiftOverrideStartsAtRangeRule)(nil)

func (s *ShiftOverrideStartsAtRangeRule) Check(item *ShiftOverride) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftOverrideTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ShiftOverrideRule = (*ShiftOverrideTagsLimitRule)(nil)

func (s *ShiftOverrideTagsLimitRule) Check(item *ShiftOverride) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ShiftOverrideRevisionRangeRule struct {
	Min int
	Max int
}

var _ ShiftOverrideRule = (*ShiftOverrideRevisionRangeRule)(nil)

func (s *ShiftOverrideRevisionRangeRule) Check(item *ShiftOverride) []string {
	value := item.Revision
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftOverrideRequiredLabelRule struct {
	Message string
}

var _ ShiftOverrideRule = (*ShiftOverrideRequiredLabelRule)(nil)

func (s *ShiftOverrideRequiredLabelRule) Check(item *ShiftOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftOverrideValidator runs every rule of a shift override.
type ShiftOverrideValidator struct {
	Rules []ShiftOverrideRule
}

func (s *ShiftOverrideValidator) Validate(item *ShiftOverride) []string {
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

func (s *ShiftOverrideValidator) RequireValid(item *ShiftOverride) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftOverrideValidator) ValidateAll(items []*ShiftOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftOverrideValidator() *ShiftOverrideValidator {
	return &ShiftOverrideValidator{
		Rules: []ShiftOverrideRule{
			&ShiftOverrideWindowRule{MaxSpan: 1000},
			&ShiftOverrideStartsAtRangeRule{Min: 16, Max: 80},
			&ShiftOverrideTagsLimitRule{MaxCount: 3600, Banned: []string{"tiered"}},
			&ShiftOverrideRevisionRangeRule{Min: 32, Max: 255},
			&ShiftOverrideRequiredLabelRule{Message: "shift override needs an entry"},
		},
	}
}

// ShiftOverrideAdjuster is one step of the shift override calculation.
type ShiftOverrideAdjuster interface {
	Describe() string
	Adjust(item *ShiftOverride, value float64) float64
}

type CapShiftOverrideAdjuster struct {
	Cap float64
}

var _ ShiftOverrideAdjuster = (*CapShiftOverrideAdjuster)(nil)

func (c *CapShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftOverrideAdjuster) Adjust(item *ShiftOverride, value float64) float64 {
	return min(value, c.Cap)
}

type PercentShiftOverrideAdjuster struct {
	Percent float64
}

var _ ShiftOverrideAdjuster = (*PercentShiftOverrideAdjuster)(nil)

func (p *PercentShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftOverrideAdjuster) Adjust(item *ShiftOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ShiftOverrideRevisionOffsetAdjuster struct {
	Weight float64
}

var _ ShiftOverrideAdjuster = (*ShiftOverrideRevisionOffsetAdjuster)(nil)

func (s *ShiftOverrideRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", s.Weight)
}

func (s *ShiftOverrideRevisionOffsetAdjuster) Adjust(item *ShiftOverride, value float64) float64 {
	return value + float64(item.Revision)*s.Weight
}

type RoundingShiftOverrideAdjuster struct {
	Step float64
}

var _ ShiftOverrideAdjuster = (*RoundingShiftOverrideAdjuster)(nil)

func (r *RoundingShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftOverrideAdjuster) Adjust(item *ShiftOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShiftOverrideAdjuster struct {
	Minimum float64
}

var _ ShiftOverrideAdjuster = (*MinimumShiftOverrideAdjuster)(nil)

func (m *MinimumShiftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftOverrideAdjuster) Adjust(item *ShiftOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftOverrideEngine runs the shift override steps in order and keeps a trace of each.
type ShiftOverrideEngine struct {
	Steps   []ShiftOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftOverrideEngine) Run(item *ShiftOverride) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftOverrideEngine) EvaluateAll(items []*ShiftOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShiftOverrideEngine() *ShiftOverrideEngine {
	return &ShiftOverrideEngine{
		Steps: []ShiftOverrideAdjuster{
			&CapShiftOverrideAdjuster{Cap: 10417.0},
			&PercentShiftOverrideAdjuster{Percent: -18.6},
			&ShiftOverrideRevisionOffsetAdjuster{Weight: 0.45},
			&RoundingShiftOverrideAdjuster{Step: 0.5},
			&MinimumShiftOverrideAdjuster{Minimum: 43.2},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 25656.7,
	}
}

// ShiftOverrideView how screens and exports show a shift override.
type ShiftOverrideView struct {
	CodeText     string
	Label        string
	Revision     string
	LeadTimeDays string
	EndsAt       string
	StartsAt     string
	StatusLabel  string
}

func ToShiftOverrideView(item *ShiftOverride) *ShiftOverrideView {
	return &ShiftOverrideView{
		CodeText:     item.Code,
		Label:        item.Label,
		Revision:     strconv.Itoa(item.Revision),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		EndsAt:       strconv.Itoa(item.EndsAt),
		StartsAt:     strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShiftOverrideViews(items []*ShiftOverride) []*ShiftOverrideView {
	views := []*ShiftOverrideView{}
	for _, item := range items {
		views = append(views, ToShiftOverrideView(item))
	}
	return views
}

func SumShiftOverrideView(view *ShiftOverrideView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedRevision) + float64(parsedLeadTimeDays) + float64(parsedEndsAt), nil
}

// ShiftOverrideReport totals of shift overrides by label.
type ShiftOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftOverrideReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildShiftOverrideReport(title string, items []*ShiftOverride, clockValue clock.Clock) *ShiftOverrideReport {
	groups := collections.GroupBy(items, func(entry *ShiftOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShiftOverride) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShiftOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeShiftOverride runs the default retry policy against a probe that succeeds late.
func ProbeShiftOverride() int {
	policy := retry.DefaultPolicy("shift-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ShiftOverrideBudgetFit counts how many amounts fit in a budget of 73956.0, in order.
func ShiftOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73956.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
