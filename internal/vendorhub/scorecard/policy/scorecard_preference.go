package policy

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

// ScorecardPreferenceStatus where a scorecard preference is in its life cycle.
type ScorecardPreferenceStatus string

const (
	ScorecardPreferenceStatusPlanned    ScorecardPreferenceStatus = "planned"
	ScorecardPreferenceStatusScheduled  ScorecardPreferenceStatus = "scheduled"
	ScorecardPreferenceStatusInProgress ScorecardPreferenceStatus = "in_progress"
	ScorecardPreferenceStatusCompleted  ScorecardPreferenceStatus = "completed"
	ScorecardPreferenceStatusCancelled  ScorecardPreferenceStatus = "cancelled"
)

// ScorecardPreference is a scorecard preference as the scorecard team keeps it.
type ScorecardPreference struct {
	Code            string
	Title           string
	ExternalRef     string
	Region          string
	DurationMinutes int
	Retries         int
	Status          ScorecardPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardPreference) IsTerminal() bool {
	switch s.Status {
	case ScorecardPreferenceStatusCancelled:
		return true
	}
	return false
}

func (s *ScorecardPreference) CanMoveTo(next ScorecardPreferenceStatus) bool {
	switch s.Status {
	case ScorecardPreferenceStatusPlanned:
		return next == ScorecardPreferenceStatusScheduled || next == ScorecardPreferenceStatusCancelled
	case ScorecardPreferenceStatusScheduled:
		switch next {
		case ScorecardPreferenceStatusCancelled:
			return true
		}
		return false
	case ScorecardPreferenceStatusInProgress:
		return next == ScorecardPreferenceStatusCancelled
	case ScorecardPreferenceStatusCompleted:
		return next == ScorecardPreferenceStatusCancelled
	}
	return false
}

func (s *ScorecardPreference) MoveTo(next ScorecardPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardPreference) Label() string {
	return fmt.Sprintf("%v %v", "scorecard preference", s.Code)
}

func (s *ScorecardPreference) EffectiveLoad() float64 {
	return math.Round(float64(s.Retries)*float64(s.DurationMinutes)*100) / 100
}

func (s *ScorecardPreference) Copy() *ScorecardPreference {
	return &ScorecardPreference{
		Code:            s.Code,
		Title:           s.Title,
		ExternalRef:     s.ExternalRef,
		Region:          s.Region,
		DurationMinutes: s.DurationMinutes,
		Retries:         s.Retries,
		Status:          s.Status,
	}
}

func (s *ScorecardPreference) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewScorecardPreference starts a scorecard preference in status planned.
func NewScorecardPreference(code string, title string) *ScorecardPreference {
	return &ScorecardPreference{
		Code:            code,
		Title:           title,
		ExternalRef:     "",
		Region:          "",
		DurationMinutes: 0,
		Retries:         0,
		Status:          ScorecardPreferenceStatusPlanned,
	}
}

// ScorecardPreferenceRule is a rule a scorecard preference must pass. Check returns its problems, or none.
type ScorecardPreferenceRule interface {
	Check(item *ScorecardPreference) []string
}

type ScorecardPreferenceRetriesRangeRule struct {
	Min int
	Max int
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceRetriesRangeRule)(nil)

func (s *ScorecardPreferenceRetriesRangeRule) Check(item *ScorecardPreference) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceTitleLengthRule)(nil)

func (s *ScorecardPreferenceTitleLengthRule) Check(item *ScorecardPreference) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardPreferenceExternalRefLengthRule struct {
	MaxLength int
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceExternalRefLengthRule)(nil)

func (s *ScorecardPreferenceExternalRefLengthRule) Check(item *ScorecardPreference) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardPreferenceRequiredTitleRule struct {
	Message string
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceRequiredTitleRule)(nil)

func (s *ScorecardPreferenceRequiredTitleRule) Check(item *ScorecardPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardPreferenceRequiredCodeRule struct {
	Message string
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceRequiredCodeRule)(nil)

func (s *ScorecardPreferenceRequiredCodeRule) Check(item *ScorecardPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardPreferenceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ScorecardPreferenceRule = (*ScorecardPreferenceDurationMinutesRangeRule)(nil)

func (s *ScorecardPreferenceDurationMinutesRangeRule) Check(item *ScorecardPreference) []string {
	value := item.DurationMinutes
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ScorecardPreferenceValidator runs every rule of a scorecard preference.
type ScorecardPreferenceValidator struct {
	Rules []ScorecardPreferenceRule
}

func (s *ScorecardPreferenceValidator) Validate(item *ScorecardPreference) []string {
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

func (s *ScorecardPreferenceValidator) RequireValid(item *ScorecardPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardPreferenceValidator) ValidateAll(items []*ScorecardPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardPreferenceValidator() *ScorecardPreferenceValidator {
	return &ScorecardPreferenceValidator{
		Rules: []ScorecardPreferenceRule{
			&ScorecardPreferenceRetriesRangeRule{Min: 32, Max: 1000},
			&ScorecardPreferenceTitleLengthRule{MaxLength: 3600},
			&ScorecardPreferenceExternalRefLengthRule{MaxLength: 32},
			&ScorecardPreferenceRequiredTitleRule{Message: "scorecard preference needs this field"},
			&ScorecardPreferenceRequiredCodeRule{Message: "scorecard preference needs an entry"},
			&ScorecardPreferenceDurationMinutesRangeRule{Min: 32, Max: 64},
		},
	}
}

// ScorecardPreferenceAdjuster is one step of the scorecard preference calculation.
type ScorecardPreferenceAdjuster interface {
	Describe() string
	Adjust(item *ScorecardPreference, value float64) float64
}

type ScorecardPreferenceDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardPreferenceAdjuster = (*ScorecardPreferenceDurationMinutesOffsetAdjuster)(nil)

func (s *ScorecardPreferenceDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", s.Weight)
}

func (s *ScorecardPreferenceDurationMinutesOffsetAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	return value + float64(item.DurationMinutes)*s.Weight
}

type RegionScorecardPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardPreferenceAdjuster = (*RegionScorecardPreferenceAdjuster)(nil)

func (r *RegionScorecardPreferenceAdjuster) Describe() string {
	return "by region"
}

func (r *RegionScorecardPreferenceAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedScorecardPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardPreferenceAdjuster = (*FlaggedScorecardPreferenceAdjuster)(nil)

func (f *FlaggedScorecardPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardPreferenceAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredScorecardPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardPreferenceAdjuster = (*TieredScorecardPreferenceAdjuster)(nil)

func (tspa *TieredScorecardPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredScorecardPreferenceAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type CapScorecardPreferenceAdjuster struct {
	Cap float64
}

var _ ScorecardPreferenceAdjuster = (*CapScorecardPreferenceAdjuster)(nil)

func (c *CapScorecardPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardPreferenceAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumScorecardPreferenceAdjuster struct {
	Minimum float64
}

var _ ScorecardPreferenceAdjuster = (*MinimumScorecardPreferenceAdjuster)(nil)

func (m *MinimumScorecardPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardPreferenceAdjuster) Adjust(item *ScorecardPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScorecardPreferenceEngine runs the scorecard preference steps in order and keeps a trace of each.
type ScorecardPreferenceEngine struct {
	Steps   []ScorecardPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardPreferenceEngine) Compute(item *ScorecardPreference) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardPreferenceEngine) EvaluateAll(items []*ScorecardPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScorecardPreferenceEngine(flagsValue *flags.Registry) *ScorecardPreferenceEngine {
	return &ScorecardPreferenceEngine{
		Steps: []ScorecardPreferenceAdjuster{
			&ScorecardPreferenceDurationMinutesOffsetAdjuster{Weight: 1.11},
			&RegionScorecardPreferenceAdjuster{Factors: map[string]float64{"east": 0.85, "south": 1.26}},
			&FlaggedScorecardPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-preference-seasonal",
				Percent: 7.0,
			},
			&TieredScorecardPreferenceAdjuster{
				Bounds: []float64{291.0, 2666.0, 5480.0, 6605.0},
				Rates:  []float64{1.08, 1.19, 0.81, 0.93},
			},
			&CapScorecardPreferenceAdjuster{Cap: 15614.0},
			&MinimumScorecardPreferenceAdjuster{Minimum: 2.3},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 96514.4,
	}
}

// ScorecardPreferenceView how screens and exports show a scorecard preference.
type ScorecardPreferenceView struct {
	Code                string
	Title               string
	ExternalRefText     string
	Region              string
	DurationMinutesText string
	RetriesText         string
	StatusLabel         string
}

func ToScorecardPreferenceView(item *ScorecardPreference) *ScorecardPreferenceView {
	return &ScorecardPreferenceView{
		Code:                item.Code,
		Title:               text.Truncate(item.Title, 80),
		ExternalRefText:     item.ExternalRef,
		Region:              item.Region,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		RetriesText:         strconv.Itoa(item.Retries),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardPreferenceViews(items []*ScorecardPreference) []*ScorecardPreferenceView {
	views := []*ScorecardPreferenceView{}
	for _, item := range items {
		views = append(views, ToScorecardPreferenceView(item))
	}
	return views
}

func SumScorecardPreferenceView(view *ScorecardPreferenceView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedRetries), nil
}

// ScorecardPreferenceReport totals of scorecard preferences by region.
type ScorecardPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardPreferenceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildScorecardPreferenceReport(title string, items []*ScorecardPreference, clockValue clock.Clock) *ScorecardPreferenceReport {
	groups := collections.GroupBy(items, func(entry *ScorecardPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardPreference) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeScorecardPreferenceCode puts a scorecard preference code in its canonical SP- form.
func NormalizeScorecardPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SP-") {
		return clean
	}
	return fmt.Sprintf("SP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeScorecardPreference runs the default retry policy against a probe that succeeds late.
func ProbeScorecardPreference() int {
	policyValue := retry.DefaultPolicy("scorecard-preference")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
