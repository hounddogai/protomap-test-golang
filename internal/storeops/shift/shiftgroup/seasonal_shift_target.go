package shiftgroup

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

// SeasonalShiftTargetStatus where a seasonal shift target is in its life cycle.
type SeasonalShiftTargetStatus string

const (
	SeasonalShiftTargetStatusNew     SeasonalShiftTargetStatus = "new"
	SeasonalShiftTargetStatusQueued  SeasonalShiftTargetStatus = "queued"
	SeasonalShiftTargetStatusRunning SeasonalShiftTargetStatus = "running"
	SeasonalShiftTargetStatusDone    SeasonalShiftTargetStatus = "done"
	SeasonalShiftTargetStatusFailed  SeasonalShiftTargetStatus = "failed"
)

// SeasonalShiftTarget is one seasonal shift target, with what the planners need to act on it.
type SeasonalShiftTarget struct {
	Code         string
	Title        string
	DiscountRate float64
	Limit        int
	UnitPrice    float64
	Status       SeasonalShiftTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalShiftTarget) IsTerminal() bool {
	switch s.Status {
	case SeasonalShiftTargetStatusFailed:
		return true
	}
	return false
}

func (s *SeasonalShiftTarget) CanMoveTo(next SeasonalShiftTargetStatus) bool {
	switch s.Status {
	case SeasonalShiftTargetStatusNew:
		switch next {
		case SeasonalShiftTargetStatusRunning:
			return true
		}
		return false
	case SeasonalShiftTargetStatusQueued:
		return next == SeasonalShiftTargetStatusRunning
	case SeasonalShiftTargetStatusRunning:
		switch next {
		case SeasonalShiftTargetStatusFailed:
			return true
		}
		return false
	case SeasonalShiftTargetStatusDone:
		switch next {
		case SeasonalShiftTargetStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalShiftTarget) MoveTo(next SeasonalShiftTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal shift target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalShiftTarget) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SeasonalShiftTarget) ProjectedExposure() float64 {
	return math.Round((s.DiscountRate+s.UnitPrice)*100) / 100
}

func (s *SeasonalShiftTarget) Copy() *SeasonalShiftTarget {
	return &SeasonalShiftTarget{
		Code:         s.Code,
		Title:        s.Title,
		DiscountRate: s.DiscountRate,
		Limit:        s.Limit,
		UnitPrice:    s.UnitPrice,
		Status:       s.Status,
	}
}

func (s *SeasonalShiftTarget) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSeasonalShiftTarget starts a seasonal shift target in status new.
func NewSeasonalShiftTarget(code string, title string) *SeasonalShiftTarget {
	return &SeasonalShiftTarget{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		Limit:        0,
		UnitPrice:    0.0,
		Status:       SeasonalShiftTargetStatusNew,
	}
}

// SeasonalShiftTargetRule is a rule a seasonal shift target must pass. Check returns its problems, or none.
type SeasonalShiftTargetRule interface {
	Check(item *SeasonalShiftTarget) []string
}

type SeasonalShiftTargetLimitRangeRule struct {
	Min int
	Max int
}

var _ SeasonalShiftTargetRule = (*SeasonalShiftTargetLimitRangeRule)(nil)

func (s *SeasonalShiftTargetLimitRangeRule) Check(item *SeasonalShiftTarget) []string {
	value := item.Limit
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalShiftTargetCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalShiftTargetRule = (*SeasonalShiftTargetCodeLengthRule)(nil)

func (s *SeasonalShiftTargetCodeLengthRule) Check(item *SeasonalShiftTarget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalShiftTargetAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalShiftTargetRule = (*SeasonalShiftTargetAllowedCodeRule)(nil)

func (s *SeasonalShiftTargetAllowedCodeRule) Check(item *SeasonalShiftTarget) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type SeasonalShiftTargetDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalShiftTargetRule = (*SeasonalShiftTargetDiscountRateRangeRule)(nil)

func (s *SeasonalShiftTargetDiscountRateRangeRule) Check(item *SeasonalShiftTarget) []string {
	value := item.DiscountRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SeasonalShiftTargetValidator runs every rule of a seasonal shift target.
type SeasonalShiftTargetValidator struct {
	Rules []SeasonalShiftTargetRule
}

func (s *SeasonalShiftTargetValidator) Validate(item *SeasonalShiftTarget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalShiftTargetValidator) RequireValid(item *SeasonalShiftTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalShiftTargetValidator) ValidateAll(items []*SeasonalShiftTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalShiftTargetValidator() *SeasonalShiftTargetValidator {
	return &SeasonalShiftTargetValidator{
		Rules: []SeasonalShiftTargetRule{
			&SeasonalShiftTargetLimitRangeRule{Min: 16, Max: 16},
			&SeasonalShiftTargetCodeLengthRule{MaxLength: 86400},
			&SeasonalShiftTargetAllowedCodeRule{Allowed: []string{"seasonal"}},
			&SeasonalShiftTargetDiscountRateRangeRule{Min: 5.5, Max: 1322.2},
		},
	}
}

// SeasonalShiftTargetAdjuster is one step of the seasonal shift target calculation.
type SeasonalShiftTargetAdjuster interface {
	Describe() string
	Adjust(item *SeasonalShiftTarget, value float64) float64
}

type PercentSeasonalShiftTargetAdjuster struct {
	Percent float64
}

var _ SeasonalShiftTargetAdjuster = (*PercentSeasonalShiftTargetAdjuster)(nil)

func (p *PercentSeasonalShiftTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalShiftTargetAdjuster) Adjust(item *SeasonalShiftTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedSeasonalShiftTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalShiftTargetAdjuster = (*FlaggedSeasonalShiftTargetAdjuster)(nil)

func (f *FlaggedSeasonalShiftTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalShiftTargetAdjuster) Adjust(item *SeasonalShiftTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredSeasonalShiftTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalShiftTargetAdjuster = (*TieredSeasonalShiftTargetAdjuster)(nil)

func (tssta *TieredSeasonalShiftTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssta.Bounds))
}

func (tssta *TieredSeasonalShiftTargetAdjuster) Adjust(item *SeasonalShiftTarget, value float64) float64 {
	for index := range len(tssta.Bounds) {
		if value <= tssta.Bounds[index] && index < len(tssta.Rates) {
			return value * tssta.Rates[index]
		}
	}
	return value
}

type TitleSeasonalShiftTargetAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalShiftTargetAdjuster = (*TitleSeasonalShiftTargetAdjuster)(nil)

func (tssta *TitleSeasonalShiftTargetAdjuster) Describe() string {
	return "by title"
}

func (tssta *TitleSeasonalShiftTargetAdjuster) Adjust(item *SeasonalShiftTarget, value float64) float64 {
	factor, ok := tssta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SeasonalShiftTargetEngine runs the seasonal shift target steps in order and keeps a trace of each.
type SeasonalShiftTargetEngine struct {
	Steps   []SeasonalShiftTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalShiftTargetEngine) Price(item *SeasonalShiftTarget) float64 {
	current := item.ProjectedExposure()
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

func (s *SeasonalShiftTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalShiftTargetEngine) EvaluateAll(items []*SeasonalShiftTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalShiftTargetEngine(flagsValue *flags.Registry) *SeasonalShiftTargetEngine {
	return &SeasonalShiftTargetEngine{
		Steps: []SeasonalShiftTargetAdjuster{
			&PercentSeasonalShiftTargetAdjuster{Percent: 2.5},
			&FlaggedSeasonalShiftTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-shift-target-seasonal",
				Percent: 4.0,
			},
			&TieredSeasonalShiftTargetAdjuster{
				Bounds: []float64{911.0, 3356.0, 8868.0},
				Rates:  []float64{1.01, 0.93, 0.82},
			},
			&TitleSeasonalShiftTargetAdjuster{
				Factors: map[string]float64{"online": 1.21, "south": 1.17, "retail": 1.16},
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 3761.2,
	}
}

// SeasonalShiftTargetView how screens and exports show a seasonal shift target.
type SeasonalShiftTargetView struct {
	Code             string
	TitleText        string
	DiscountRateText string
	LimitText        string
	UnitPriceText    string
	StatusLabel      string
}

func ToSeasonalShiftTargetView(item *SeasonalShiftTarget) *SeasonalShiftTargetView {
	return &SeasonalShiftTargetView{
		Code:             item.Code,
		TitleText:        item.Title,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LimitText:        strconv.Itoa(item.Limit),
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalShiftTargetViews(items []*SeasonalShiftTarget) []*SeasonalShiftTargetView {
	views := []*SeasonalShiftTargetView{}
	for _, item := range items {
		views = append(views, ToSeasonalShiftTargetView(item))
	}
	return views
}

func SumSeasonalShiftTargetView(view *SeasonalShiftTargetView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedDiscountRate + float64(parsedLimit) + parsedUnitPrice, nil
}

// SeasonalShiftTargetReport totals of seasonal shift targets by title.
type SeasonalShiftTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalShiftTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalShiftTargetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildSeasonalShiftTargetReport(title string, items []*SeasonalShiftTarget, clockValue clock.Clock) *SeasonalShiftTargetReport {
	groups := collections.GroupBy(items, func(entry *SeasonalShiftTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalShiftTarget) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalShiftTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SeasonalShiftTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalShiftTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
