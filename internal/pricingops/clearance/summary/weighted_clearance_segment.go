package summary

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

// WeightedClearanceSegmentStatus where a weighted clearance segment is in its life cycle.
type WeightedClearanceSegmentStatus string

const (
	WeightedClearanceSegmentStatusRequested WeightedClearanceSegmentStatus = "requested"
	WeightedClearanceSegmentStatusGranted   WeightedClearanceSegmentStatus = "granted"
	WeightedClearanceSegmentStatusRevoked   WeightedClearanceSegmentStatus = "revoked"
	WeightedClearanceSegmentStatusExpired   WeightedClearanceSegmentStatus = "expired"
)

// WeightedClearanceSegment is a weighted clearance segment. Its code is unique within a tenant.
type WeightedClearanceSegment struct {
	Code         string
	Title        string
	Locale       string
	ContactEmail string
	GraceDays    int
	Status       WeightedClearanceSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedClearanceSegment) IsTerminal() bool {
	switch w.Status {
	case WeightedClearanceSegmentStatusExpired:
		return true
	}
	return false
}

func (w *WeightedClearanceSegment) CanMoveTo(next WeightedClearanceSegmentStatus) bool {
	switch w.Status {
	case WeightedClearanceSegmentStatusRequested:
		return next == WeightedClearanceSegmentStatusExpired
	case WeightedClearanceSegmentStatusGranted:
		switch next {
		case WeightedClearanceSegmentStatusRevoked, WeightedClearanceSegmentStatusExpired:
			return true
		}
		return false
	case WeightedClearanceSegmentStatusRevoked:
		return next == WeightedClearanceSegmentStatusExpired
	}
	return false
}

func (w *WeightedClearanceSegment) MoveTo(next WeightedClearanceSegmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted clearance segment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedClearanceSegment) Label() string {
	return fmt.Sprintf("%v %v", "weighted clearance segment", w.Code)
}

func (w *WeightedClearanceSegment) MeasuredValue() float64 {
	return float64(w.GraceDays)
}

func (w *WeightedClearanceSegment) Copy() *WeightedClearanceSegment {
	return &WeightedClearanceSegment{
		Code:         w.Code,
		Title:        w.Title,
		Locale:       w.Locale,
		ContactEmail: w.ContactEmail,
		GraceDays:    w.GraceDays,
		Status:       w.Status,
	}
}

func (w *WeightedClearanceSegment) GroupKey() string {
	return text.Normalize(w.Locale)
}

// NewWeightedClearanceSegment starts a weighted clearance segment in status requested.
func NewWeightedClearanceSegment(code string, title string) *WeightedClearanceSegment {
	return &WeightedClearanceSegment{
		Code:         code,
		Title:        title,
		Locale:       "",
		ContactEmail: "",
		GraceDays:    0,
		Status:       WeightedClearanceSegmentStatusRequested,
	}
}

// WeightedClearanceSegmentRule is a rule a weighted clearance segment must pass. Check returns its problems,
// or none.
type WeightedClearanceSegmentRule interface {
	Check(item *WeightedClearanceSegment) []string
}

type WeightedClearanceSegmentContactEmailLengthRule struct {
	MaxLength int
}

var _ WeightedClearanceSegmentRule = (*WeightedClearanceSegmentContactEmailLengthRule)(nil)

func (w *WeightedClearanceSegmentContactEmailLengthRule) Check(item *WeightedClearanceSegment) []string {
	size := len(item.ContactEmail)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedClearanceSegmentTitleLengthRule struct {
	MaxLength int
}

var _ WeightedClearanceSegmentRule = (*WeightedClearanceSegmentTitleLengthRule)(nil)

func (w *WeightedClearanceSegmentTitleLengthRule) Check(item *WeightedClearanceSegment) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedClearanceSegmentRequiredLocaleRule struct {
	Message string
}

var _ WeightedClearanceSegmentRule = (*WeightedClearanceSegmentRequiredLocaleRule)(nil)

func (w *WeightedClearanceSegmentRequiredLocaleRule) Check(item *WeightedClearanceSegment) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedClearanceSegmentCodePrefixRule struct {
	Prefix string
}

var _ WeightedClearanceSegmentRule = (*WeightedClearanceSegmentCodePrefixRule)(nil)

func (w *WeightedClearanceSegmentCodePrefixRule) Check(item *WeightedClearanceSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

// WeightedClearanceSegmentValidator runs every rule of a weighted clearance segment.
type WeightedClearanceSegmentValidator struct {
	Rules []WeightedClearanceSegmentRule
}

func (w *WeightedClearanceSegmentValidator) Validate(item *WeightedClearanceSegment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedClearanceSegmentValidator) RequireValid(item *WeightedClearanceSegment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedClearanceSegmentValidator) ValidateAll(items []*WeightedClearanceSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedClearanceSegmentValidator() *WeightedClearanceSegmentValidator {
	return &WeightedClearanceSegmentValidator{
		Rules: []WeightedClearanceSegmentRule{
			&WeightedClearanceSegmentContactEmailLengthRule{MaxLength: 32},
			&WeightedClearanceSegmentTitleLengthRule{MaxLength: 1000},
			&WeightedClearanceSegmentRequiredLocaleRule{Message: "weighted clearance segment needs a value"},
			&WeightedClearanceSegmentCodePrefixRule{Prefix: "X"},
		},
	}
}

// WeightedClearanceSegmentModifier is one step of the weighted clearance segment calculation.
type WeightedClearanceSegmentModifier interface {
	Describe() string
	Adjust(item *WeightedClearanceSegment, value float64) float64
}

type LocaleWeightedClearanceSegmentAdjuster struct {
	Factors map[string]float64
}

var _ WeightedClearanceSegmentModifier = (*LocaleWeightedClearanceSegmentAdjuster)(nil)

func (l *LocaleWeightedClearanceSegmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleWeightedClearanceSegmentAdjuster) Adjust(item *WeightedClearanceSegment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWeightedClearanceSegmentAdjuster struct {
	Percent float64
}

var _ WeightedClearanceSegmentModifier = (*PercentWeightedClearanceSegmentAdjuster)(nil)

func (p *PercentWeightedClearanceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedClearanceSegmentAdjuster) Adjust(item *WeightedClearanceSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedClearanceSegmentAdjuster struct {
	Step float64
}

var _ WeightedClearanceSegmentModifier = (*RoundingWeightedClearanceSegmentAdjuster)(nil)

func (r *RoundingWeightedClearanceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedClearanceSegmentAdjuster) Adjust(item *WeightedClearanceSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredWeightedClearanceSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedClearanceSegmentModifier = (*TieredWeightedClearanceSegmentAdjuster)(nil)

func (twcsa *TieredWeightedClearanceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twcsa.Bounds))
}

func (twcsa *TieredWeightedClearanceSegmentAdjuster) Adjust(item *WeightedClearanceSegment, value float64) float64 {
	for index := range len(twcsa.Bounds) {
		if value <= twcsa.Bounds[index] && index < len(twcsa.Rates) {
			return value * twcsa.Rates[index]
		}
	}
	return value
}

type MinimumWeightedClearanceSegmentAdjuster struct {
	Minimum float64
}

var _ WeightedClearanceSegmentModifier = (*MinimumWeightedClearanceSegmentAdjuster)(nil)

func (m *MinimumWeightedClearanceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedClearanceSegmentAdjuster) Adjust(item *WeightedClearanceSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// WeightedClearanceSegmentEngine runs the weighted clearance segment steps in order and keeps a trace of
// each.
type WeightedClearanceSegmentEngine struct {
	Steps   []WeightedClearanceSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedClearanceSegmentEngine) Evaluate(item *WeightedClearanceSegment) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedClearanceSegmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedClearanceSegmentEngine) EvaluateAll(items []*WeightedClearanceSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedClearanceSegmentEngine() *WeightedClearanceSegmentEngine {
	return &WeightedClearanceSegmentEngine{
		Steps: []WeightedClearanceSegmentModifier{
			&LocaleWeightedClearanceSegmentAdjuster{
				Factors: map[string]float64{"west": 1.19, "online": 1.26, "retail": 0.88},
			},
			&PercentWeightedClearanceSegmentAdjuster{Percent: -10.4},
			&RoundingWeightedClearanceSegmentAdjuster{Step: 0.05},
			&TieredWeightedClearanceSegmentAdjuster{
				Bounds: []float64{481.0, 6235.0, 6402.0, 9392.0},
				Rates:  []float64{0.94, 0.93, 0.91, 0.89},
			},
			&MinimumWeightedClearanceSegmentAdjuster{Minimum: 30.8},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 25431.3,
	}
}

// WeightedClearanceSegmentReport totals of weighted clearance segments by locale.
type WeightedClearanceSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedClearanceSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedClearanceSegmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedClearanceSegmentReport(title string, items []*WeightedClearanceSegment, clockValue clock.Clock) *WeightedClearanceSegmentReport {
	groups := collections.GroupBy(items, func(entry *WeightedClearanceSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedClearanceSegment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedClearanceSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedClearanceSegmentBudgetFit counts how many amounts fit in a budget of 32120.0, in order.
func WeightedClearanceSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32120.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWeightedClearanceSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
