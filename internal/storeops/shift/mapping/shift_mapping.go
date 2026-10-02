// Package mapping holds the shift mapping records of storeops's shift work, and the rules, stores, and
// calculations around them.
package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftMappingStatus where a shift mapping is in its life cycle.
type ShiftMappingStatus string

const (
	ShiftMappingStatusIdle     ShiftMappingStatus = "idle"
	ShiftMappingStatusWarming  ShiftMappingStatus = "warming"
	ShiftMappingStatusReady    ShiftMappingStatus = "ready"
	ShiftMappingStatusDraining ShiftMappingStatus = "draining"
	ShiftMappingStatusStopped  ShiftMappingStatus = "stopped"
)

// ShiftMapping is a shift mapping as the shift team keeps it.
type ShiftMapping struct {
	Code       string
	Name       string
	Revision   int
	Threshold  float64
	Summary    string
	WindowDays int
	Score      float64
	GraceDays  int
	PackSize   int
	Tags       []string
	Status     ShiftMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftMapping) IsTerminal() bool {
	switch s.Status {
	case ShiftMappingStatusStopped:
		return true
	}
	return false
}

func (s *ShiftMapping) CanMoveTo(next ShiftMappingStatus) bool {
	switch s.Status {
	case ShiftMappingStatusIdle:
		return next == ShiftMappingStatusReady || next == ShiftMappingStatusDraining
	case ShiftMappingStatusWarming:
		switch next {
		case ShiftMappingStatusDraining, ShiftMappingStatusStopped:
			return true
		}
		return false
	case ShiftMappingStatusReady:
		switch next {
		case ShiftMappingStatusDraining, ShiftMappingStatusStopped:
			return true
		}
		return false
	case ShiftMappingStatusDraining:
		switch next {
		case ShiftMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftMapping) MoveTo(next ShiftMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ShiftMapping) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShiftMapping) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftMapping) ProjectedVolume() float64 {
	return math.Round((float64(s.GraceDays)-float64(s.PackSize))*100) / 100
}

func (s *ShiftMapping) Copy() *ShiftMapping {
	return &ShiftMapping{
		Code:       s.Code,
		Name:       s.Name,
		Revision:   s.Revision,
		Threshold:  s.Threshold,
		Summary:    s.Summary,
		WindowDays: s.WindowDays,
		Score:      s.Score,
		GraceDays:  s.GraceDays,
		PackSize:   s.PackSize,
		Tags:       s.Tags,
		Status:     s.Status,
	}
}

func (s *ShiftMapping) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftMapping starts a shift mapping in status idle.
func NewShiftMapping(code string, name string) *ShiftMapping {
	return &ShiftMapping{
		Code:       code,
		Name:       name,
		Revision:   0,
		Threshold:  0.0,
		Summary:    "",
		WindowDays: 0,
		Score:      0.0,
		GraceDays:  0,
		PackSize:   0,
		Tags:       []string{},
		Status:     ShiftMappingStatusIdle,
	}
}

// ShiftMappingRule is a rule a shift mapping must pass. Check returns its problems, or none.
type ShiftMappingRule interface {
	Check(item *ShiftMapping) []string
}

type ShiftMappingTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ShiftMappingRule = (*ShiftMappingTagsLimitRule)(nil)

func (s *ShiftMappingTagsLimitRule) Check(item *ShiftMapping) []string {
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

type ShiftMappingRequiredSummaryRule struct {
	Message string
}

var _ ShiftMappingRule = (*ShiftMappingRequiredSummaryRule)(nil)

func (s *ShiftMappingRequiredSummaryRule) Check(item *ShiftMapping) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftMappingAllowedSummaryRule struct {
	Allowed []string
}

var _ ShiftMappingRule = (*ShiftMappingAllowedSummaryRule)(nil)

func (s *ShiftMappingAllowedSummaryRule) Check(item *ShiftMapping) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is below minimum", item.Summary)}
	}
	return []string{}
}

type ShiftMappingCodeLengthRule struct {
	MaxLength int
}

var _ ShiftMappingRule = (*ShiftMappingCodeLengthRule)(nil)

func (s *ShiftMappingCodeLengthRule) Check(item *ShiftMapping) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftMappingNameLengthRule struct {
	MaxLength int
}

var _ ShiftMappingRule = (*ShiftMappingNameLengthRule)(nil)

func (s *ShiftMappingNameLengthRule) Check(item *ShiftMapping) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftMappingSummaryLengthRule struct {
	MaxLength int
}

var _ ShiftMappingRule = (*ShiftMappingSummaryLengthRule)(nil)

func (s *ShiftMappingSummaryLengthRule) Check(item *ShiftMapping) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftMappingValidator runs every rule of a shift mapping.
type ShiftMappingValidator struct {
	Rules []ShiftMappingRule
}

func (s *ShiftMappingValidator) Validate(item *ShiftMapping) []string {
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

func (s *ShiftMappingValidator) RequireValid(item *ShiftMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftMappingValidator) ValidateAll(items []*ShiftMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftMappingValidator() *ShiftMappingValidator {
	return &ShiftMappingValidator{
		Rules: []ShiftMappingRule{
			&ShiftMappingTagsLimitRule{MaxCount: 80, Banned: []string{"pending"}},
			&ShiftMappingRequiredSummaryRule{Message: "shift mapping needs a value"},
			&ShiftMappingAllowedSummaryRule{Allowed: []string{"batched"}},
			&ShiftMappingCodeLengthRule{MaxLength: 3600},
			&ShiftMappingNameLengthRule{MaxLength: 3600},
			&ShiftMappingSummaryLengthRule{MaxLength: 3600},
		},
	}
}

// ShiftMappingStep is one step of the shift mapping calculation.
type ShiftMappingStep interface {
	Describe() string
	Adjust(item *ShiftMapping, value float64) float64
}

type MinimumShiftMappingAdjuster struct {
	Minimum float64
}

var _ ShiftMappingStep = (*MinimumShiftMappingAdjuster)(nil)

func (m *MinimumShiftMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftMappingAdjuster) Adjust(item *ShiftMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedShiftMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftMappingStep = (*FlaggedShiftMappingAdjuster)(nil)

func (f *FlaggedShiftMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftMappingAdjuster) Adjust(item *ShiftMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapShiftMappingAdjuster struct {
	Cap float64
}

var _ ShiftMappingStep = (*CapShiftMappingAdjuster)(nil)

func (c *CapShiftMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftMappingAdjuster) Adjust(item *ShiftMapping, value float64) float64 {
	return min(value, c.Cap)
}

type ShiftMappingThresholdOffsetAdjuster struct {
	Weight float64
}

var _ ShiftMappingStep = (*ShiftMappingThresholdOffsetAdjuster)(nil)

func (s *ShiftMappingThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *ShiftMappingThresholdOffsetAdjuster) Adjust(item *ShiftMapping, value float64) float64 {
	return value + item.Threshold*s.Weight
}

type RoundingShiftMappingAdjuster struct {
	Step float64
}

var _ ShiftMappingStep = (*RoundingShiftMappingAdjuster)(nil)

func (r *RoundingShiftMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftMappingAdjuster) Adjust(item *ShiftMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShiftMappingEngine runs the shift mapping steps in order and keeps a trace of each.
type ShiftMappingEngine struct {
	Steps   []ShiftMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftMappingEngine) Price(item *ShiftMapping) float64 {
	current := item.ProjectedVolume()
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

func (s *ShiftMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftMappingEngine) EvaluateAll(items []*ShiftMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftMappingEngine(flagsValue *flags.Registry) *ShiftMappingEngine {
	return &ShiftMappingEngine{
		Steps: []ShiftMappingStep{
			&MinimumShiftMappingAdjuster{Minimum: 20.2},
			&FlaggedShiftMappingAdjuster{Flags: flagsValue, Flag: "shift-mapping-adaptive", Percent: 7.7},
			&CapShiftMappingAdjuster{Cap: 33327.0},
			&ShiftMappingThresholdOffsetAdjuster{Weight: 0.59},
			&RoundingShiftMappingAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 47180.2,
	}
}

// ShiftMappingReport totals of shift mappings by name.
type ShiftMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftMappingReport) Render() string {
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

func BuildShiftMappingReport(title string, items []*ShiftMapping, clockValue clock.Clock) *ShiftMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &ShiftMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeShiftMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ShiftMappingBudgetFit counts how many amounts fit in a budget of 43249.0, in order.
func ShiftMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43249.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShiftMapping names the band a shift mapping score falls in.
func ClassifyShiftMapping(score float64) string {
	if score < 3.5 {
		return "ok"
	}
	if score < 39.5 {
		return "minimal"
	}
	if score < 40.0 {
		return "low"
	}
	if score < 71.5 {
		return "watch"
	}
	return "elevated"
}
