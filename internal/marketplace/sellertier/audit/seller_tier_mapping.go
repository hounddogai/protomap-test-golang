package audit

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

// SellerTierMappingStatus where a seller tier mapping is in its life cycle.
type SellerTierMappingStatus string

const (
	SellerTierMappingStatusIdle     SellerTierMappingStatus = "idle"
	SellerTierMappingStatusWarming  SellerTierMappingStatus = "warming"
	SellerTierMappingStatusReady    SellerTierMappingStatus = "ready"
	SellerTierMappingStatusDraining SellerTierMappingStatus = "draining"
	SellerTierMappingStatusStopped  SellerTierMappingStatus = "stopped"
)

// SellerTierMapping is the record of a seller tier mapping and its current status.
type SellerTierMapping struct {
	Code     string
	Title    string
	Cost     float64
	Discount float64
	Attempts int
	Archived bool
	Summary  string
	Region   string
	Minimum  float64
	Status   SellerTierMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierMapping) IsTerminal() bool {
	switch s.Status {
	case SellerTierMappingStatusStopped:
		return true
	}
	return false
}

func (s *SellerTierMapping) CanMoveTo(next SellerTierMappingStatus) bool {
	switch s.Status {
	case SellerTierMappingStatusIdle:
		switch next {
		case SellerTierMappingStatusDraining, SellerTierMappingStatusStopped:
			return true
		}
		return false
	case SellerTierMappingStatusWarming:
		switch next {
		case SellerTierMappingStatusReady, SellerTierMappingStatusDraining:
			return true
		}
		return false
	case SellerTierMappingStatusReady:
		return next == SellerTierMappingStatusDraining || next == SellerTierMappingStatusStopped
	case SellerTierMappingStatusDraining:
		switch next {
		case SellerTierMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierMapping) MoveTo(next SellerTierMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierMapping) Label() string {
	return fmt.Sprintf("%v %v", "seller tier mapping", s.Code)
}

func (s *SellerTierMapping) NetValue() float64 {
	return math.Round((s.Cost-s.Discount)*100) / 100
}

func (s *SellerTierMapping) Copy() *SellerTierMapping {
	return &SellerTierMapping{
		Code:     s.Code,
		Title:    s.Title,
		Cost:     s.Cost,
		Discount: s.Discount,
		Attempts: s.Attempts,
		Archived: s.Archived,
		Summary:  s.Summary,
		Region:   s.Region,
		Minimum:  s.Minimum,
		Status:   s.Status,
	}
}

func (s *SellerTierMapping) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSellerTierMapping starts a seller tier mapping in status idle.
func NewSellerTierMapping(code string, title string) *SellerTierMapping {
	return &SellerTierMapping{
		Code:     code,
		Title:    title,
		Cost:     0.0,
		Discount: 0.0,
		Attempts: 0,
		Archived: false,
		Summary:  "",
		Region:   "",
		Minimum:  0.0,
		Status:   SellerTierMappingStatusIdle,
	}
}

// SellerTierMappingRule is a rule a seller tier mapping must pass. Check returns its problems, or none.
type SellerTierMappingRule interface {
	Check(item *SellerTierMapping) []string
}

type SellerTierMappingRequiredSummaryRule struct {
	Message string
}

var _ SellerTierMappingRule = (*SellerTierMappingRequiredSummaryRule)(nil)

func (s *SellerTierMappingRequiredSummaryRule) Check(item *SellerTierMapping) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierMappingRequiredRegionRule struct {
	Message string
}

var _ SellerTierMappingRule = (*SellerTierMappingRequiredRegionRule)(nil)

func (s *SellerTierMappingRequiredRegionRule) Check(item *SellerTierMapping) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierMappingRequiredTitleRule struct {
	Message string
}

var _ SellerTierMappingRule = (*SellerTierMappingRequiredTitleRule)(nil)

func (s *SellerTierMappingRequiredTitleRule) Check(item *SellerTierMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierMappingSummaryLengthRule struct {
	MaxLength int
}

var _ SellerTierMappingRule = (*SellerTierMappingSummaryLengthRule)(nil)

func (s *SellerTierMappingSummaryLengthRule) Check(item *SellerTierMapping) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierMappingTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierMappingRule = (*SellerTierMappingTitleLengthRule)(nil)

func (s *SellerTierMappingTitleLengthRule) Check(item *SellerTierMapping) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierMappingAllowedCodeRule struct {
	Allowed []string
}

var _ SellerTierMappingRule = (*SellerTierMappingAllowedCodeRule)(nil)

func (s *SellerTierMappingAllowedCodeRule) Check(item *SellerTierMapping) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

// SellerTierMappingValidator runs every rule of a seller tier mapping.
type SellerTierMappingValidator struct {
	Rules []SellerTierMappingRule
}

func (s *SellerTierMappingValidator) Validate(item *SellerTierMapping) []string {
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

func (s *SellerTierMappingValidator) RequireValid(item *SellerTierMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierMappingValidator) ValidateAll(items []*SellerTierMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierMappingValidator() *SellerTierMappingValidator {
	return &SellerTierMappingValidator{
		Rules: []SellerTierMappingRule{
			&SellerTierMappingRequiredSummaryRule{Message: "seller tier mapping needs an entry"},
			&SellerTierMappingRequiredRegionRule{Message: "seller tier mapping needs an entry"},
			&SellerTierMappingRequiredTitleRule{Message: "seller tier mapping needs a value"},
			&SellerTierMappingSummaryLengthRule{MaxLength: 32},
			&SellerTierMappingTitleLengthRule{MaxLength: 120},
			&SellerTierMappingAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// SellerTierMappingModifier is one step of the seller tier mapping calculation.
type SellerTierMappingModifier interface {
	Describe() string
	Adjust(item *SellerTierMapping, value float64) float64
}

type MinimumSellerTierMappingAdjuster struct {
	Minimum float64
}

var _ SellerTierMappingModifier = (*MinimumSellerTierMappingAdjuster)(nil)

func (m *MinimumSellerTierMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierMappingAdjuster) Adjust(item *SellerTierMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SellerTierMappingAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierMappingModifier = (*SellerTierMappingAttemptsOffsetAdjuster)(nil)

func (s *SellerTierMappingAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", s.Weight)
}

func (s *SellerTierMappingAttemptsOffsetAdjuster) Adjust(item *SellerTierMapping, value float64) float64 {
	return value + float64(item.Attempts)*s.Weight
}

type TieredSellerTierMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierMappingModifier = (*TieredSellerTierMappingAdjuster)(nil)

func (tstma *TieredSellerTierMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstma.Bounds))
}

func (tstma *TieredSellerTierMappingAdjuster) Adjust(item *SellerTierMapping, value float64) float64 {
	for index := range len(tstma.Bounds) {
		if value <= tstma.Bounds[index] && index < len(tstma.Rates) {
			return value * tstma.Rates[index]
		}
	}
	return value
}

// SellerTierMappingEngine runs the seller tier mapping steps in order and keeps a trace of each.
type SellerTierMappingEngine struct {
	Steps   []SellerTierMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierMappingEngine) Compute(item *SellerTierMapping) float64 {
	current := item.NetValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierMappingEngine) EvaluateAll(items []*SellerTierMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierMappingEngine() *SellerTierMappingEngine {
	return &SellerTierMappingEngine{
		Steps: []SellerTierMappingModifier{
			&MinimumSellerTierMappingAdjuster{Minimum: 17.8},
			&SellerTierMappingAttemptsOffsetAdjuster{Weight: 1.44},
			&TieredSellerTierMappingAdjuster{
				Bounds: []float64{3685.0, 6333.0, 6679.0, 7613.0},
				Rates:  []float64{1.03, 0.87, 1.01, 1.04},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 6920.2,
	}
}

// SellerTierMappingReport totals of seller tier mappings by region.
type SellerTierMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierMappingReport) Render() string {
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

func BuildSellerTierMappingReport(title string, items []*SellerTierMapping, clockValue clock.Clock) *SellerTierMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &SellerTierMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeSellerTierMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySellerTierMapping names the band a seller tier mapping score falls in.
func ClassifySellerTierMapping(score float64) string {
	if score < 1.9 {
		return "minimal"
	}
	if score < 25.8 {
		return "critical"
	}
	if score < 44.5 {
		return "low"
	}
	if score < 73.9 {
		return "elevated"
	}
	return "ok"
}
