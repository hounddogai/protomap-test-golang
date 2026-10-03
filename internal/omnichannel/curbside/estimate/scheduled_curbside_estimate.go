// Package estimate holds the scheduled curbside estimate records of omnichannel's curbside work, and the
// rules, stores, and calculations around them.
package estimate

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

// ScheduledCurbsideEstimateStatus where a scheduled curbside estimate is in its life cycle.
type ScheduledCurbsideEstimateStatus string

const (
	ScheduledCurbsideEstimateStatusRequested ScheduledCurbsideEstimateStatus = "requested"
	ScheduledCurbsideEstimateStatusGranted   ScheduledCurbsideEstimateStatus = "granted"
	ScheduledCurbsideEstimateStatusRevoked   ScheduledCurbsideEstimateStatus = "revoked"
	ScheduledCurbsideEstimateStatusExpired   ScheduledCurbsideEstimateStatus = "expired"
)

// ScheduledCurbsideEstimate is the record of a scheduled curbside estimate and its current status.
type ScheduledCurbsideEstimate struct {
	Code       string
	Title      string
	Ratio      float64
	Score      float64
	PackSize   int
	Source     string
	FloorValue float64
	Sequence   int
	Tags       []string
	Visible    bool
	Status     ScheduledCurbsideEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCurbsideEstimate) IsTerminal() bool {
	switch s.Status {
	case ScheduledCurbsideEstimateStatusExpired:
		return true
	}
	return false
}

func (s *ScheduledCurbsideEstimate) CanMoveTo(next ScheduledCurbsideEstimateStatus) bool {
	switch s.Status {
	case ScheduledCurbsideEstimateStatusRequested:
		return next == ScheduledCurbsideEstimateStatusGranted || next == ScheduledCurbsideEstimateStatusExpired
	case ScheduledCurbsideEstimateStatusGranted:
		switch next {
		case ScheduledCurbsideEstimateStatusRevoked, ScheduledCurbsideEstimateStatusExpired:
			return true
		}
		return false
	case ScheduledCurbsideEstimateStatusRevoked:
		switch next {
		case ScheduledCurbsideEstimateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledCurbsideEstimate) MoveTo(next ScheduledCurbsideEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled curbside estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCurbsideEstimate) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScheduledCurbsideEstimate) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledCurbsideEstimate) AdjustedValue() float64 {
	return math.Round((s.Ratio+float64(s.PackSize))*100) / 100
}

func (s *ScheduledCurbsideEstimate) Copy() *ScheduledCurbsideEstimate {
	return &ScheduledCurbsideEstimate{
		Code:       s.Code,
		Title:      s.Title,
		Ratio:      s.Ratio,
		Score:      s.Score,
		PackSize:   s.PackSize,
		Source:     s.Source,
		FloorValue: s.FloorValue,
		Sequence:   s.Sequence,
		Tags:       s.Tags,
		Visible:    s.Visible,
		Status:     s.Status,
	}
}

func (s *ScheduledCurbsideEstimate) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledCurbsideEstimate starts a scheduled curbside estimate in status requested.
func NewScheduledCurbsideEstimate(code string, title string) *ScheduledCurbsideEstimate {
	return &ScheduledCurbsideEstimate{
		Code:       code,
		Title:      title,
		Ratio:      0.0,
		Score:      0.0,
		PackSize:   0,
		Source:     "",
		FloorValue: 0.0,
		Sequence:   0,
		Tags:       []string{},
		Visible:    false,
		Status:     ScheduledCurbsideEstimateStatusRequested,
	}
}

// ScheduledCurbsideEstimateRule is a rule a scheduled curbside estimate must pass. Check returns its
// problems, or none.
type ScheduledCurbsideEstimateRule interface {
	Check(item *ScheduledCurbsideEstimate) []string
}

type ScheduledCurbsideEstimateTitleLengthRule struct {
	MaxLength int
}

var _ ScheduledCurbsideEstimateRule = (*ScheduledCurbsideEstimateTitleLengthRule)(nil)

func (s *ScheduledCurbsideEstimateTitleLengthRule) Check(item *ScheduledCurbsideEstimate) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCurbsideEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ ScheduledCurbsideEstimateRule = (*ScheduledCurbsideEstimateAllowedCodeRule)(nil)

func (s *ScheduledCurbsideEstimateAllowedCodeRule) Check(item *ScheduledCurbsideEstimate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type ScheduledCurbsideEstimateTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ScheduledCurbsideEstimateRule = (*ScheduledCurbsideEstimateTagsLimitRule)(nil)

func (s *ScheduledCurbsideEstimateTagsLimitRule) Check(item *ScheduledCurbsideEstimate) []string {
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

type ScheduledCurbsideEstimateCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledCurbsideEstimateRule = (*ScheduledCurbsideEstimateCodeLengthRule)(nil)

func (s *ScheduledCurbsideEstimateCodeLengthRule) Check(item *ScheduledCurbsideEstimate) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledCurbsideEstimateValidator runs every rule of a scheduled curbside estimate.
type ScheduledCurbsideEstimateValidator struct {
	Rules []ScheduledCurbsideEstimateRule
}

func (s *ScheduledCurbsideEstimateValidator) Validate(item *ScheduledCurbsideEstimate) []string {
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

func (s *ScheduledCurbsideEstimateValidator) RequireValid(item *ScheduledCurbsideEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCurbsideEstimateValidator) ValidateAll(items []*ScheduledCurbsideEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCurbsideEstimateValidator() *ScheduledCurbsideEstimateValidator {
	return &ScheduledCurbsideEstimateValidator{
		Rules: []ScheduledCurbsideEstimateRule{
			&ScheduledCurbsideEstimateTitleLengthRule{MaxLength: 16},
			&ScheduledCurbsideEstimateAllowedCodeRule{Allowed: []string{}},
			&ScheduledCurbsideEstimateTagsLimitRule{
				MaxCount: 3600,
				Banned:   []string{"strict", "lenient", "adaptive"},
			},
			&ScheduledCurbsideEstimateCodeLengthRule{MaxLength: 255},
		},
	}
}

// ScheduledCurbsideEstimateStep is one step of the scheduled curbside estimate calculation.
type ScheduledCurbsideEstimateStep interface {
	Describe() string
	Adjust(item *ScheduledCurbsideEstimate, value float64) float64
}

type MinimumScheduledCurbsideEstimateAdjuster struct {
	Minimum float64
}

var _ ScheduledCurbsideEstimateStep = (*MinimumScheduledCurbsideEstimateAdjuster)(nil)

func (m *MinimumScheduledCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledCurbsideEstimateAdjuster) Adjust(item *ScheduledCurbsideEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentScheduledCurbsideEstimateAdjuster struct {
	Percent float64
}

var _ ScheduledCurbsideEstimateStep = (*PercentScheduledCurbsideEstimateAdjuster)(nil)

func (p *PercentScheduledCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledCurbsideEstimateAdjuster) Adjust(item *ScheduledCurbsideEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedScheduledCurbsideEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCurbsideEstimateStep = (*FlaggedScheduledCurbsideEstimateAdjuster)(nil)

func (f *FlaggedScheduledCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCurbsideEstimateAdjuster) Adjust(item *ScheduledCurbsideEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledCurbsideEstimateEngine runs the scheduled curbside estimate steps in order and keeps a trace of
// each.
type ScheduledCurbsideEstimateEngine struct {
	Steps   []ScheduledCurbsideEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCurbsideEstimateEngine) Compute(item *ScheduledCurbsideEstimate) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledCurbsideEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCurbsideEstimateEngine) EvaluateAll(items []*ScheduledCurbsideEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledCurbsideEstimateEngine(flagsValue *flags.Registry) *ScheduledCurbsideEstimateEngine {
	return &ScheduledCurbsideEstimateEngine{
		Steps: []ScheduledCurbsideEstimateStep{
			&MinimumScheduledCurbsideEstimateAdjuster{Minimum: 22.5},
			&PercentScheduledCurbsideEstimateAdjuster{Percent: 6.2},
			&FlaggedScheduledCurbsideEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-curbside-estimate-strict",
				Percent: 2.1,
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 27392.4,
	}
}

// ScheduledCurbsideEstimateReport totals of scheduled curbside estimates by source.
type ScheduledCurbsideEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledCurbsideEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledCurbsideEstimateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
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

func BuildScheduledCurbsideEstimateReport(title string, items []*ScheduledCurbsideEstimate, clockValue clock.Clock) *ScheduledCurbsideEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ScheduledCurbsideEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledCurbsideEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyScheduledCurbsideEstimate names the band a scheduled curbside estimate score falls in.
func ClassifyScheduledCurbsideEstimate(score float64) string {
	if score < 81.8 {
		return "elevated"
	}
	if score < 87.9 {
		return "minimal"
	}
	return "medium"
}

// NormalizeScheduledCurbsideEstimateCode puts a scheduled curbside estimate code in its canonical SCE- form.
func NormalizeScheduledCurbsideEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCE-") {
		return clean
	}
	return fmt.Sprintf("SCE-%v", strings.ReplaceAll(clean, " ", "-"))
}
