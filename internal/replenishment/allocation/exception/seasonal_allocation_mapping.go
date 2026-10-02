package exception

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

// SeasonalAllocationMappingStatus where a seasonal allocation mapping is in its life cycle.
type SeasonalAllocationMappingStatus string

const (
	SeasonalAllocationMappingStatusNew     SeasonalAllocationMappingStatus = "new"
	SeasonalAllocationMappingStatusQueued  SeasonalAllocationMappingStatus = "queued"
	SeasonalAllocationMappingStatusRunning SeasonalAllocationMappingStatus = "running"
	SeasonalAllocationMappingStatusDone    SeasonalAllocationMappingStatus = "done"
	SeasonalAllocationMappingStatusFailed  SeasonalAllocationMappingStatus = "failed"
)

// SeasonalAllocationMapping is a seasonal allocation mapping. Its code is unique within a tenant.
type SeasonalAllocationMapping struct {
	Code        string
	Label       string
	Description string
	Checksum    string
	BasketSize  int
	SKU         string
	Status      SeasonalAllocationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAllocationMapping) IsTerminal() bool {
	switch s.Status {
	case SeasonalAllocationMappingStatusFailed:
		return true
	}
	return false
}

func (s *SeasonalAllocationMapping) CanMoveTo(next SeasonalAllocationMappingStatus) bool {
	switch s.Status {
	case SeasonalAllocationMappingStatusNew:
		switch next {
		case SeasonalAllocationMappingStatusDone:
			return true
		}
		return false
	case SeasonalAllocationMappingStatusQueued:
		return next == SeasonalAllocationMappingStatusDone || next == SeasonalAllocationMappingStatusFailed
	case SeasonalAllocationMappingStatusRunning:
		switch next {
		case SeasonalAllocationMappingStatusFailed:
			return true
		}
		return false
	case SeasonalAllocationMappingStatusDone:
		return next == SeasonalAllocationMappingStatusFailed
	}
	return false
}

func (s *SeasonalAllocationMapping) MoveTo(next SeasonalAllocationMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal allocation mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalAllocationMapping) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seasonal allocation mapping", s.Code)
}

func (s *SeasonalAllocationMapping) MeasuredValue() float64 {
	return float64(s.BasketSize)
}

func (s *SeasonalAllocationMapping) Copy() *SeasonalAllocationMapping {
	return &SeasonalAllocationMapping{
		Code:        s.Code,
		Label:       s.Label,
		Description: s.Description,
		Checksum:    s.Checksum,
		BasketSize:  s.BasketSize,
		SKU:         s.SKU,
		Status:      s.Status,
	}
}

func (s *SeasonalAllocationMapping) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalAllocationMapping starts a seasonal allocation mapping in status new.
func NewSeasonalAllocationMapping(code string, label string) *SeasonalAllocationMapping {
	return &SeasonalAllocationMapping{
		Code:        code,
		Label:       label,
		Description: "",
		Checksum:    "",
		BasketSize:  0,
		SKU:         "",
		Status:      SeasonalAllocationMappingStatusNew,
	}
}

// SeasonalAllocationMappingRule is a rule a seasonal allocation mapping must pass. Check returns its
// problems, or none.
type SeasonalAllocationMappingRule interface {
	Check(item *SeasonalAllocationMapping) []string
}

type SeasonalAllocationMappingLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalAllocationMappingRule = (*SeasonalAllocationMappingLabelLengthRule)(nil)

func (s *SeasonalAllocationMappingLabelLengthRule) Check(item *SeasonalAllocationMapping) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAllocationMappingChecksumLengthRule struct {
	MaxLength int
}

var _ SeasonalAllocationMappingRule = (*SeasonalAllocationMappingChecksumLengthRule)(nil)

func (s *SeasonalAllocationMappingChecksumLengthRule) Check(item *SeasonalAllocationMapping) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAllocationMappingDescriptionLengthRule struct {
	MaxLength int
}

var _ SeasonalAllocationMappingRule = (*SeasonalAllocationMappingDescriptionLengthRule)(nil)

func (s *SeasonalAllocationMappingDescriptionLengthRule) Check(item *SeasonalAllocationMapping) []string {
	size := len(item.Description)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAllocationMappingRequiredChecksumRule struct {
	Message string
}

var _ SeasonalAllocationMappingRule = (*SeasonalAllocationMappingRequiredChecksumRule)(nil)

func (s *SeasonalAllocationMappingRequiredChecksumRule) Check(item *SeasonalAllocationMapping) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalAllocationMappingRequiredCodeRule struct {
	Message string
}

var _ SeasonalAllocationMappingRule = (*SeasonalAllocationMappingRequiredCodeRule)(nil)

func (s *SeasonalAllocationMappingRequiredCodeRule) Check(item *SeasonalAllocationMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalAllocationMappingValidator runs every rule of a seasonal allocation mapping.
type SeasonalAllocationMappingValidator struct {
	Rules []SeasonalAllocationMappingRule
}

func (s *SeasonalAllocationMappingValidator) Validate(item *SeasonalAllocationMapping) []string {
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

func (s *SeasonalAllocationMappingValidator) RequireValid(item *SeasonalAllocationMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAllocationMappingValidator) ValidateAll(items []*SeasonalAllocationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAllocationMappingValidator() *SeasonalAllocationMappingValidator {
	return &SeasonalAllocationMappingValidator{
		Rules: []SeasonalAllocationMappingRule{
			&SeasonalAllocationMappingLabelLengthRule{MaxLength: 120},
			&SeasonalAllocationMappingChecksumLengthRule{MaxLength: 16},
			&SeasonalAllocationMappingDescriptionLengthRule{MaxLength: 255},
			&SeasonalAllocationMappingRequiredChecksumRule{
				Message: "seasonal allocation mapping needs an entry",
			},
			&SeasonalAllocationMappingRequiredCodeRule{Message: "seasonal allocation mapping needs this field"},
		},
	}
}

// SeasonalAllocationMappingModifier is one step of the seasonal allocation mapping calculation.
type SeasonalAllocationMappingModifier interface {
	Describe() string
	Adjust(item *SeasonalAllocationMapping, value float64) float64
}

type PercentSeasonalAllocationMappingAdjuster struct {
	Percent float64
}

var _ SeasonalAllocationMappingModifier = (*PercentSeasonalAllocationMappingAdjuster)(nil)

func (p *PercentSeasonalAllocationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalAllocationMappingAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelSeasonalAllocationMappingAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalAllocationMappingModifier = (*LabelSeasonalAllocationMappingAdjuster)(nil)

func (l *LabelSeasonalAllocationMappingAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSeasonalAllocationMappingAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSeasonalAllocationMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalAllocationMappingModifier = (*TieredSeasonalAllocationMappingAdjuster)(nil)

func (tsama *TieredSeasonalAllocationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsama.Bounds))
}

func (tsama *TieredSeasonalAllocationMappingAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	for index := range len(tsama.Bounds) {
		if value <= tsama.Bounds[index] && index < len(tsama.Rates) {
			return value * tsama.Rates[index]
		}
	}
	return value
}

type SeasonalAllocationMappingBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalAllocationMappingModifier = (*SeasonalAllocationMappingBasketSizeOffsetAdjuster)(nil)

func (s *SeasonalAllocationMappingBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", s.Weight)
}

func (s *SeasonalAllocationMappingBasketSizeOffsetAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	return value + float64(item.BasketSize)*s.Weight
}

type RoundingSeasonalAllocationMappingAdjuster struct {
	Step float64
}

var _ SeasonalAllocationMappingModifier = (*RoundingSeasonalAllocationMappingAdjuster)(nil)

func (r *RoundingSeasonalAllocationMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalAllocationMappingAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSeasonalAllocationMappingAdjuster struct {
	Minimum float64
}

var _ SeasonalAllocationMappingModifier = (*MinimumSeasonalAllocationMappingAdjuster)(nil)

func (m *MinimumSeasonalAllocationMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalAllocationMappingAdjuster) Adjust(item *SeasonalAllocationMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SeasonalAllocationMappingEngine runs the seasonal allocation mapping steps in order and keeps a trace of
// each.
type SeasonalAllocationMappingEngine struct {
	Steps   []SeasonalAllocationMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAllocationMappingEngine) Compute(item *SeasonalAllocationMapping) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalAllocationMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAllocationMappingEngine) EvaluateAll(items []*SeasonalAllocationMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalAllocationMappingEngine() *SeasonalAllocationMappingEngine {
	return &SeasonalAllocationMappingEngine{
		Steps: []SeasonalAllocationMappingModifier{
			&PercentSeasonalAllocationMappingAdjuster{Percent: -13.0},
			&LabelSeasonalAllocationMappingAdjuster{Factors: map[string]float64{"north": 0.97}},
			&TieredSeasonalAllocationMappingAdjuster{
				Bounds: []float64{1180.0, 9290.0},
				Rates:  []float64{1.15, 0.87},
			},
			&SeasonalAllocationMappingBasketSizeOffsetAdjuster{Weight: 1.44},
			&RoundingSeasonalAllocationMappingAdjuster{Step: 0.05},
			&MinimumSeasonalAllocationMappingAdjuster{Minimum: 27.2},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 44299.9,
	}
}

// SeasonalAllocationMappingView how screens and exports show a seasonal allocation mapping.
type SeasonalAllocationMappingView struct {
	Code            string
	LabelText       string
	DescriptionText string
	ChecksumText    string
	BasketSize      string
	SKU             string
	StatusLabel     string
}

func ToSeasonalAllocationMappingView(item *SeasonalAllocationMapping) *SeasonalAllocationMappingView {
	return &SeasonalAllocationMappingView{
		Code:            item.Code,
		LabelText:       text.Truncate(item.Label, 120),
		DescriptionText: item.Description,
		ChecksumText:    item.Checksum,
		BasketSize:      strconv.Itoa(item.BasketSize),
		SKU:             item.SKU,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalAllocationMappingViews(items []*SeasonalAllocationMapping) []*SeasonalAllocationMappingView {
	views := []*SeasonalAllocationMappingView{}
	for _, item := range items {
		views = append(views, ToSeasonalAllocationMappingView(item))
	}
	return views
}

func SumSeasonalAllocationMappingView(view *SeasonalAllocationMappingView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// SeasonalAllocationMappingReport totals of seasonal allocation mappings by label.
type SeasonalAllocationMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalAllocationMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalAllocationMappingReport) Render() string {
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

func BuildSeasonalAllocationMappingReport(title string, items []*SeasonalAllocationMapping, clockValue clock.Clock) *SeasonalAllocationMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SeasonalAllocationMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifySeasonalAllocationMapping names the band a seasonal allocation mapping score falls in.
func ClassifySeasonalAllocationMapping(score float64) string {
	if score < 17.6 {
		return "high"
	}
	if score < 30.8 {
		return "elevated"
	}
	if score < 48.7 {
		return "watch"
	}
	if score < 83.9 {
		return "low"
	}
	return "ok"
}

// SeasonalAllocationMappingBudgetFit counts how many amounts fit in a budget of 211.0, in order.
func SeasonalAllocationMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 211.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
