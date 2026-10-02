package adjustment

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

// SeasonalUpliftAdjustmentStatus where a seasonal uplift adjustment is in its life cycle.
type SeasonalUpliftAdjustmentStatus string

const (
	SeasonalUpliftAdjustmentStatusDraft     SeasonalUpliftAdjustmentStatus = "draft"
	SeasonalUpliftAdjustmentStatusPending   SeasonalUpliftAdjustmentStatus = "pending"
	SeasonalUpliftAdjustmentStatusActive    SeasonalUpliftAdjustmentStatus = "active"
	SeasonalUpliftAdjustmentStatusSuspended SeasonalUpliftAdjustmentStatus = "suspended"
	SeasonalUpliftAdjustmentStatusClosed    SeasonalUpliftAdjustmentStatus = "closed"
)

// SeasonalUpliftAdjustment is one seasonal uplift adjustment, with what the planners need to act on it.
type SeasonalUpliftAdjustment struct {
	Code     string
	Title    string
	Attempts int
	Cost     float64
	Unit     string
	Status   SeasonalUpliftAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalUpliftAdjustment) IsTerminal() bool {
	switch s.Status {
	case SeasonalUpliftAdjustmentStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalUpliftAdjustment) CanMoveTo(next SeasonalUpliftAdjustmentStatus) bool {
	switch s.Status {
	case SeasonalUpliftAdjustmentStatusDraft:
		switch next {
		case SeasonalUpliftAdjustmentStatusPending, SeasonalUpliftAdjustmentStatusSuspended:
			return true
		}
		return false
	case SeasonalUpliftAdjustmentStatusPending:
		switch next {
		case SeasonalUpliftAdjustmentStatusActive, SeasonalUpliftAdjustmentStatusClosed:
			return true
		}
		return false
	case SeasonalUpliftAdjustmentStatusActive:
		switch next {
		case SeasonalUpliftAdjustmentStatusSuspended, SeasonalUpliftAdjustmentStatusClosed:
			return true
		}
		return false
	case SeasonalUpliftAdjustmentStatusSuspended:
		return next == SeasonalUpliftAdjustmentStatusClosed
	}
	return false
}

func (s *SeasonalUpliftAdjustment) MoveTo(next SeasonalUpliftAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal uplift adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalUpliftAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "seasonal uplift adjustment", s.Code)
}

func (s *SeasonalUpliftAdjustment) EffectiveLoad() float64 {
	return math.Round((float64(s.Attempts)-s.Cost)*100) / 100
}

func (s *SeasonalUpliftAdjustment) Copy() *SeasonalUpliftAdjustment {
	return &SeasonalUpliftAdjustment{
		Code:     s.Code,
		Title:    s.Title,
		Attempts: s.Attempts,
		Cost:     s.Cost,
		Unit:     s.Unit,
		Status:   s.Status,
	}
}

func (s *SeasonalUpliftAdjustment) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSeasonalUpliftAdjustment starts a seasonal uplift adjustment in status draft.
func NewSeasonalUpliftAdjustment(code string, title string) *SeasonalUpliftAdjustment {
	return &SeasonalUpliftAdjustment{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Cost:     0.0,
		Unit:     "",
		Status:   SeasonalUpliftAdjustmentStatusDraft,
	}
}

// SeasonalUpliftAdjustmentRule is a rule a seasonal uplift adjustment must pass. Check returns its problems,
// or none.
type SeasonalUpliftAdjustmentRule interface {
	Check(item *SeasonalUpliftAdjustment) []string
}

type SeasonalUpliftAdjustmentRequiredUnitRule struct {
	Message string
}

var _ SeasonalUpliftAdjustmentRule = (*SeasonalUpliftAdjustmentRequiredUnitRule)(nil)

func (s *SeasonalUpliftAdjustmentRequiredUnitRule) Check(item *SeasonalUpliftAdjustment) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalUpliftAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ SeasonalUpliftAdjustmentRule = (*SeasonalUpliftAdjustmentTitleLengthRule)(nil)

func (s *SeasonalUpliftAdjustmentTitleLengthRule) Check(item *SeasonalUpliftAdjustment) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalUpliftAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ SeasonalUpliftAdjustmentRule = (*SeasonalUpliftAdjustmentCodePrefixRule)(nil)

func (s *SeasonalUpliftAdjustmentCodePrefixRule) Check(item *SeasonalUpliftAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalUpliftAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalUpliftAdjustmentRule = (*SeasonalUpliftAdjustmentCodeLengthRule)(nil)

func (s *SeasonalUpliftAdjustmentCodeLengthRule) Check(item *SeasonalUpliftAdjustment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalUpliftAdjustmentAllowedUnitRule struct {
	Allowed []string
}

var _ SeasonalUpliftAdjustmentRule = (*SeasonalUpliftAdjustmentAllowedUnitRule)(nil)

func (s *SeasonalUpliftAdjustmentAllowedUnitRule) Check(item *SeasonalUpliftAdjustment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is blocked", item.Unit)}
	}
	return []string{}
}

// SeasonalUpliftAdjustmentValidator runs every rule of a seasonal uplift adjustment.
type SeasonalUpliftAdjustmentValidator struct {
	Rules []SeasonalUpliftAdjustmentRule
}

func (s *SeasonalUpliftAdjustmentValidator) Validate(item *SeasonalUpliftAdjustment) []string {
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

func (s *SeasonalUpliftAdjustmentValidator) RequireValid(item *SeasonalUpliftAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalUpliftAdjustmentValidator) ValidateAll(items []*SeasonalUpliftAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalUpliftAdjustmentValidator() *SeasonalUpliftAdjustmentValidator {
	return &SeasonalUpliftAdjustmentValidator{
		Rules: []SeasonalUpliftAdjustmentRule{
			&SeasonalUpliftAdjustmentRequiredUnitRule{Message: "seasonal uplift adjustment needs an entry"},
			&SeasonalUpliftAdjustmentTitleLengthRule{MaxLength: 3600},
			&SeasonalUpliftAdjustmentCodePrefixRule{Prefix: "OPS"},
			&SeasonalUpliftAdjustmentCodeLengthRule{MaxLength: 1000},
			&SeasonalUpliftAdjustmentAllowedUnitRule{Allowed: []string{"tiered", "batched", "scheduled"}},
		},
	}
}

// SeasonalUpliftAdjustmentStep is one step of the seasonal uplift adjustment calculation.
type SeasonalUpliftAdjustmentStep interface {
	Describe() string
	Adjust(item *SeasonalUpliftAdjustment, value float64) float64
}

type PercentSeasonalUpliftAdjustmentAdjuster struct {
	Percent float64
}

var _ SeasonalUpliftAdjustmentStep = (*PercentSeasonalUpliftAdjustmentAdjuster)(nil)

func (p *PercentSeasonalUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalUpliftAdjustmentAdjuster) Adjust(item *SeasonalUpliftAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumSeasonalUpliftAdjustmentAdjuster struct {
	Minimum float64
}

var _ SeasonalUpliftAdjustmentStep = (*MinimumSeasonalUpliftAdjustmentAdjuster)(nil)

func (m *MinimumSeasonalUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalUpliftAdjustmentAdjuster) Adjust(item *SeasonalUpliftAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SeasonalUpliftAdjustmentAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalUpliftAdjustmentStep = (*SeasonalUpliftAdjustmentAttemptsOffsetAdjuster)(nil)

func (s *SeasonalUpliftAdjustmentAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", s.Weight)
}

func (s *SeasonalUpliftAdjustmentAttemptsOffsetAdjuster) Adjust(item *SeasonalUpliftAdjustment, value float64) float64 {
	return value + float64(item.Attempts)*s.Weight
}

type TieredSeasonalUpliftAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalUpliftAdjustmentStep = (*TieredSeasonalUpliftAdjustmentAdjuster)(nil)

func (tsuaa *TieredSeasonalUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsuaa.Bounds))
}

func (tsuaa *TieredSeasonalUpliftAdjustmentAdjuster) Adjust(item *SeasonalUpliftAdjustment, value float64) float64 {
	for index := range len(tsuaa.Bounds) {
		if value <= tsuaa.Bounds[index] && index < len(tsuaa.Rates) {
			return value * tsuaa.Rates[index]
		}
	}
	return value
}

// SeasonalUpliftAdjustmentEngine runs the seasonal uplift adjustment steps in order and keeps a trace of
// each.
type SeasonalUpliftAdjustmentEngine struct {
	Steps   []SeasonalUpliftAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalUpliftAdjustmentEngine) Price(item *SeasonalUpliftAdjustment) float64 {
	current := item.EffectiveLoad()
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

func (s *SeasonalUpliftAdjustmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalUpliftAdjustmentEngine) EvaluateAll(items []*SeasonalUpliftAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalUpliftAdjustmentEngine() *SeasonalUpliftAdjustmentEngine {
	return &SeasonalUpliftAdjustmentEngine{
		Steps: []SeasonalUpliftAdjustmentStep{
			&PercentSeasonalUpliftAdjustmentAdjuster{Percent: -5.0},
			&MinimumSeasonalUpliftAdjustmentAdjuster{Minimum: 21.0},
			&SeasonalUpliftAdjustmentAttemptsOffsetAdjuster{Weight: 0.42},
			&TieredSeasonalUpliftAdjustmentAdjuster{
				Bounds: []float64{770.0, 9546.0},
				Rates:  []float64{1.08, 1.01},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 10757.8,
	}
}

// SeasonalUpliftAdjustmentView how screens and exports show a seasonal uplift adjustment.
type SeasonalUpliftAdjustmentView struct {
	Code        string
	Title       string
	Attempts    string
	CostText    string
	Unit        string
	StatusLabel string
}

func ToSeasonalUpliftAdjustmentView(item *SeasonalUpliftAdjustment) *SeasonalUpliftAdjustmentView {
	return &SeasonalUpliftAdjustmentView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 40),
		Attempts:    strconv.Itoa(item.Attempts),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalUpliftAdjustmentViews(items []*SeasonalUpliftAdjustment) []*SeasonalUpliftAdjustmentView {
	views := []*SeasonalUpliftAdjustmentView{}
	for _, item := range items {
		views = append(views, ToSeasonalUpliftAdjustmentView(item))
	}
	return views
}

func SumSeasonalUpliftAdjustmentView(view *SeasonalUpliftAdjustmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedAttempts) + parsedCost, nil
}

// SeasonalUpliftAdjustmentReport totals of seasonal uplift adjustments by unit.
type SeasonalUpliftAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalUpliftAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalUpliftAdjustmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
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

func BuildSeasonalUpliftAdjustmentReport(title string, items []*SeasonalUpliftAdjustment, clockValue clock.Clock) *SeasonalUpliftAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *SeasonalUpliftAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalUpliftAdjustment) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalUpliftAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SeasonalUpliftAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// SeasonalUpliftAdjustmentBudgetFit counts how many amounts fit in a budget of 19316.0, in order.
func SeasonalUpliftAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19316.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySeasonalUpliftAdjustment names the band a seasonal uplift adjustment score falls in.
func ClassifySeasonalUpliftAdjustment(score float64) string {
	if score < 28.8 {
		return "ok"
	}
	if score < 30.7 {
		return "critical"
	}
	if score < 52.5 {
		return "elevated"
	}
	if score < 67.9 {
		return "high"
	}
	return "low"
}
