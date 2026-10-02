package entry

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

// LegacyPriceZoneSegmentStatus where a legacy price zone segment is in its life cycle.
type LegacyPriceZoneSegmentStatus string

const (
	LegacyPriceZoneSegmentStatusCreated   LegacyPriceZoneSegmentStatus = "created"
	LegacyPriceZoneSegmentStatusValidated LegacyPriceZoneSegmentStatus = "validated"
	LegacyPriceZoneSegmentStatusPublished LegacyPriceZoneSegmentStatus = "published"
	LegacyPriceZoneSegmentStatusRetired   LegacyPriceZoneSegmentStatus = "retired"
)

// LegacyPriceZoneSegment is the record of a legacy price zone segment and its current status.
type LegacyPriceZoneSegment struct {
	Code            string
	Title           string
	Priority        int
	Category        string
	ContactEmail    string
	StoreID         string
	Discount        float64
	DurationMinutes int
	Minimum         float64
	Status          LegacyPriceZoneSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyPriceZoneSegment) IsTerminal() bool {
	switch l.Status {
	case LegacyPriceZoneSegmentStatusRetired:
		return true
	}
	return false
}

func (l *LegacyPriceZoneSegment) CanMoveTo(next LegacyPriceZoneSegmentStatus) bool {
	switch l.Status {
	case LegacyPriceZoneSegmentStatusCreated:
		return next == LegacyPriceZoneSegmentStatusValidated
	case LegacyPriceZoneSegmentStatusValidated:
		return next == LegacyPriceZoneSegmentStatusPublished || next == LegacyPriceZoneSegmentStatusRetired
	case LegacyPriceZoneSegmentStatusPublished:
		return next == LegacyPriceZoneSegmentStatusRetired
	}
	return false
}

func (l *LegacyPriceZoneSegment) MoveTo(next LegacyPriceZoneSegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy price zone segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyPriceZoneSegment) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LegacyPriceZoneSegment) ProjectedTotal() float64 {
	return math.Round((l.Discount-l.Minimum)*100) / 100
}

func (l *LegacyPriceZoneSegment) Copy() *LegacyPriceZoneSegment {
	return &LegacyPriceZoneSegment{
		Code:            l.Code,
		Title:           l.Title,
		Priority:        l.Priority,
		Category:        l.Category,
		ContactEmail:    l.ContactEmail,
		StoreID:         l.StoreID,
		Discount:        l.Discount,
		DurationMinutes: l.DurationMinutes,
		Minimum:         l.Minimum,
		Status:          l.Status,
	}
}

func (l *LegacyPriceZoneSegment) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLegacyPriceZoneSegment starts a legacy price zone segment in status created.
func NewLegacyPriceZoneSegment(code string, title string) *LegacyPriceZoneSegment {
	return &LegacyPriceZoneSegment{
		Code:            code,
		Title:           title,
		Priority:        0,
		Category:        "",
		ContactEmail:    "",
		StoreID:         "",
		Discount:        0.0,
		DurationMinutes: 0,
		Minimum:         0.0,
		Status:          LegacyPriceZoneSegmentStatusCreated,
	}
}

// LegacyPriceZoneSegmentRule is a rule a legacy price zone segment must pass. Check returns its problems, or
// none.
type LegacyPriceZoneSegmentRule interface {
	Check(item *LegacyPriceZoneSegment) []string
}

type LegacyPriceZoneSegmentRequiredCodeRule struct {
	Message string
}

var _ LegacyPriceZoneSegmentRule = (*LegacyPriceZoneSegmentRequiredCodeRule)(nil)

func (l *LegacyPriceZoneSegmentRequiredCodeRule) Check(item *LegacyPriceZoneSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyPriceZoneSegmentMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyPriceZoneSegmentRule = (*LegacyPriceZoneSegmentMinimumRangeRule)(nil)

func (l *LegacyPriceZoneSegmentMinimumRangeRule) Check(item *LegacyPriceZoneSegment) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyPriceZoneSegmentPriorityRangeRule struct {
	Min int
	Max int
}

var _ LegacyPriceZoneSegmentRule = (*LegacyPriceZoneSegmentPriorityRangeRule)(nil)

func (l *LegacyPriceZoneSegmentPriorityRangeRule) Check(item *LegacyPriceZoneSegment) []string {
	value := item.Priority
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyPriceZoneSegmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyPriceZoneSegmentRule = (*LegacyPriceZoneSegmentDiscountRangeRule)(nil)

func (l *LegacyPriceZoneSegmentDiscountRangeRule) Check(item *LegacyPriceZoneSegment) []string {
	value := item.Discount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, l.Max))
	}
	return problems
}

// LegacyPriceZoneSegmentValidator runs every rule of a legacy price zone segment.
type LegacyPriceZoneSegmentValidator struct {
	Rules []LegacyPriceZoneSegmentRule
}

func (l *LegacyPriceZoneSegmentValidator) Validate(item *LegacyPriceZoneSegment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyPriceZoneSegmentValidator) RequireValid(item *LegacyPriceZoneSegment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyPriceZoneSegmentValidator) ValidateAll(items []*LegacyPriceZoneSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyPriceZoneSegmentValidator() *LegacyPriceZoneSegmentValidator {
	return &LegacyPriceZoneSegmentValidator{
		Rules: []LegacyPriceZoneSegmentRule{
			&LegacyPriceZoneSegmentRequiredCodeRule{Message: "legacy price zone segment needs this field"},
			&LegacyPriceZoneSegmentMinimumRangeRule{Min: 7.2, Max: 1838.2},
			&LegacyPriceZoneSegmentPriorityRangeRule{Min: 1000, Max: 3600},
			&LegacyPriceZoneSegmentDiscountRangeRule{Min: 0.4, Max: 3371.5},
		},
	}
}

// LegacyPriceZoneSegmentModifier is one step of the legacy price zone segment calculation.
type LegacyPriceZoneSegmentModifier interface {
	Describe() string
	Adjust(item *LegacyPriceZoneSegment, value float64) float64
}

type TieredLegacyPriceZoneSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyPriceZoneSegmentModifier = (*TieredLegacyPriceZoneSegmentAdjuster)(nil)

func (tlpzsa *TieredLegacyPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpzsa.Bounds))
}

func (tlpzsa *TieredLegacyPriceZoneSegmentAdjuster) Adjust(item *LegacyPriceZoneSegment, value float64) float64 {
	for index := range len(tlpzsa.Bounds) {
		if value <= tlpzsa.Bounds[index] && index < len(tlpzsa.Rates) {
			return value * tlpzsa.Rates[index]
		}
	}
	return value
}

type FlaggedLegacyPriceZoneSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyPriceZoneSegmentModifier = (*FlaggedLegacyPriceZoneSegmentAdjuster)(nil)

func (f *FlaggedLegacyPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyPriceZoneSegmentAdjuster) Adjust(item *LegacyPriceZoneSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LegacyPriceZoneSegmentPriorityOffsetAdjuster struct {
	Weight float64
}

var _ LegacyPriceZoneSegmentModifier = (*LegacyPriceZoneSegmentPriorityOffsetAdjuster)(nil)

func (l *LegacyPriceZoneSegmentPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", l.Weight)
}

func (l *LegacyPriceZoneSegmentPriorityOffsetAdjuster) Adjust(item *LegacyPriceZoneSegment, value float64) float64 {
	return value + float64(item.Priority)*l.Weight
}

// LegacyPriceZoneSegmentEngine runs the legacy price zone segment steps in order and keeps a trace of each.
type LegacyPriceZoneSegmentEngine struct {
	Steps   []LegacyPriceZoneSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyPriceZoneSegmentEngine) Evaluate(item *LegacyPriceZoneSegment) float64 {
	current := item.ProjectedTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyPriceZoneSegmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyPriceZoneSegmentEngine) EvaluateAll(items []*LegacyPriceZoneSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyPriceZoneSegmentEngine(flagsValue *flags.Registry) *LegacyPriceZoneSegmentEngine {
	return &LegacyPriceZoneSegmentEngine{
		Steps: []LegacyPriceZoneSegmentModifier{
			&TieredLegacyPriceZoneSegmentAdjuster{
				Bounds: []float64{1311.0, 2557.0, 5522.0},
				Rates:  []float64{1.01, 0.88, 1.07},
			},
			&FlaggedLegacyPriceZoneSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-price-zone-segment-capped",
				Percent: -4.6,
			},
			&LegacyPriceZoneSegmentPriorityOffsetAdjuster{Weight: 0.38},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 77387.9,
	}
}

// LegacyPriceZoneSegmentReport totals of legacy price zone segments by category.
type LegacyPriceZoneSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyPriceZoneSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyPriceZoneSegmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyPriceZoneSegmentReport(title string, items []*LegacyPriceZoneSegment, clockValue clock.Clock) *LegacyPriceZoneSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &LegacyPriceZoneSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LegacyPriceZoneSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LegacyPriceZoneSegmentBudgetFit counts how many amounts fit in a budget of 13854.0, in order.
func LegacyPriceZoneSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13854.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLegacyPriceZoneSegment names the band a legacy price zone segment score falls in.
func ClassifyLegacyPriceZoneSegment(score float64) string {
	if score < 5.5 {
		return "critical"
	}
	if score < 60.4 {
		return "low"
	}
	if score < 93.2 {
		return "watch"
	}
	return "medium"
}
