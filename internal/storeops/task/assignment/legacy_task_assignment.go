// Package assignment holds the legacy task assignment records of storeops's task work, and the rules, stores,
// and calculations around them.
package assignment

import (
	"fmt"
	"maps"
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

// LegacyTaskAssignmentStatus where a legacy task assignment is in its life cycle.
type LegacyTaskAssignmentStatus string

const (
	LegacyTaskAssignmentStatusRequested LegacyTaskAssignmentStatus = "requested"
	LegacyTaskAssignmentStatusGranted   LegacyTaskAssignmentStatus = "granted"
	LegacyTaskAssignmentStatusRevoked   LegacyTaskAssignmentStatus = "revoked"
	LegacyTaskAssignmentStatusExpired   LegacyTaskAssignmentStatus = "expired"
)

// LegacyTaskAssignment is a legacy task assignment as the task team keeps it.
type LegacyTaskAssignment struct {
	Code      string
	Name      string
	ShelfCode string
	Score     float64
	PromoCode string
	Pinned    bool
	Status    LegacyTaskAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyTaskAssignment) IsTerminal() bool {
	switch l.Status {
	case LegacyTaskAssignmentStatusExpired:
		return true
	}
	return false
}

func (l *LegacyTaskAssignment) CanMoveTo(next LegacyTaskAssignmentStatus) bool {
	switch l.Status {
	case LegacyTaskAssignmentStatusRequested:
		switch next {
		case LegacyTaskAssignmentStatusRevoked, LegacyTaskAssignmentStatusExpired:
			return true
		}
		return false
	case LegacyTaskAssignmentStatusGranted:
		return next == LegacyTaskAssignmentStatusRevoked
	case LegacyTaskAssignmentStatusRevoked:
		switch next {
		case LegacyTaskAssignmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyTaskAssignment) MoveTo(next LegacyTaskAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy task assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyTaskAssignment) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyTaskAssignment) MeasuredValue() float64 {
	return l.Score
}

func (l *LegacyTaskAssignment) Copy() *LegacyTaskAssignment {
	return &LegacyTaskAssignment{
		Code:      l.Code,
		Name:      l.Name,
		ShelfCode: l.ShelfCode,
		Score:     l.Score,
		PromoCode: l.PromoCode,
		Pinned:    l.Pinned,
		Status:    l.Status,
	}
}

func (l *LegacyTaskAssignment) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyTaskAssignment starts a legacy task assignment in status requested.
func NewLegacyTaskAssignment(code string, name string) *LegacyTaskAssignment {
	return &LegacyTaskAssignment{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		Score:     0.0,
		PromoCode: "",
		Pinned:    false,
		Status:    LegacyTaskAssignmentStatusRequested,
	}
}

// LegacyTaskAssignmentRule is a rule a legacy task assignment must pass. Check returns its problems, or none.
type LegacyTaskAssignmentRule interface {
	Check(item *LegacyTaskAssignment) []string
}

type LegacyTaskAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyTaskAssignmentRule = (*LegacyTaskAssignmentAllowedCodeRule)(nil)

func (l *LegacyTaskAssignmentAllowedCodeRule) Check(item *LegacyTaskAssignment) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type LegacyTaskAssignmentRequiredPromoCodeRule struct {
	Message string
}

var _ LegacyTaskAssignmentRule = (*LegacyTaskAssignmentRequiredPromoCodeRule)(nil)

func (l *LegacyTaskAssignmentRequiredPromoCodeRule) Check(item *LegacyTaskAssignment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTaskAssignmentCodePrefixRule struct {
	Prefix string
}

var _ LegacyTaskAssignmentRule = (*LegacyTaskAssignmentCodePrefixRule)(nil)

func (l *LegacyTaskAssignmentCodePrefixRule) Check(item *LegacyTaskAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyTaskAssignmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyTaskAssignmentRule = (*LegacyTaskAssignmentScoreRangeRule)(nil)

func (l *LegacyTaskAssignmentScoreRangeRule) Check(item *LegacyTaskAssignment) []string {
	value := item.Score
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyTaskAssignmentPromoCodeLengthRule struct {
	MaxLength int
}

var _ LegacyTaskAssignmentRule = (*LegacyTaskAssignmentPromoCodeLengthRule)(nil)

func (l *LegacyTaskAssignmentPromoCodeLengthRule) Check(item *LegacyTaskAssignment) []string {
	size := len(item.PromoCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyTaskAssignmentValidator runs every rule of a legacy task assignment.
type LegacyTaskAssignmentValidator struct {
	Rules []LegacyTaskAssignmentRule
}

func (l *LegacyTaskAssignmentValidator) Validate(item *LegacyTaskAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyTaskAssignmentValidator) RequireValid(item *LegacyTaskAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyTaskAssignmentValidator) ValidateAll(items []*LegacyTaskAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyTaskAssignmentValidator() *LegacyTaskAssignmentValidator {
	return &LegacyTaskAssignmentValidator{
		Rules: []LegacyTaskAssignmentRule{
			&LegacyTaskAssignmentAllowedCodeRule{Allowed: []string{"primary", "primary", "primary"}},
			&LegacyTaskAssignmentRequiredPromoCodeRule{Message: "legacy task assignment needs a value"},
			&LegacyTaskAssignmentCodePrefixRule{Prefix: "Q"},
			&LegacyTaskAssignmentScoreRangeRule{Min: 2.4, Max: 4547.0},
			&LegacyTaskAssignmentPromoCodeLengthRule{MaxLength: 64},
		},
	}
}

// LegacyTaskAssignmentAdjuster is one step of the legacy task assignment calculation.
type LegacyTaskAssignmentAdjuster interface {
	Describe() string
	Adjust(item *LegacyTaskAssignment, value float64) float64
}

type FlaggedLegacyTaskAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyTaskAssignmentAdjuster = (*FlaggedLegacyTaskAssignmentAdjuster)(nil)

func (f *FlaggedLegacyTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyTaskAssignmentAdjuster) Adjust(item *LegacyTaskAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLegacyTaskAssignmentAdjuster struct {
	Percent float64
}

var _ LegacyTaskAssignmentAdjuster = (*PercentLegacyTaskAssignmentAdjuster)(nil)

func (p *PercentLegacyTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyTaskAssignmentAdjuster) Adjust(item *LegacyTaskAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLegacyTaskAssignmentAdjuster struct {
	Minimum float64
}

var _ LegacyTaskAssignmentAdjuster = (*MinimumLegacyTaskAssignmentAdjuster)(nil)

func (m *MinimumLegacyTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyTaskAssignmentAdjuster) Adjust(item *LegacyTaskAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLegacyTaskAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyTaskAssignmentAdjuster = (*TieredLegacyTaskAssignmentAdjuster)(nil)

func (tltaa *TieredLegacyTaskAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tltaa.Bounds))
}

func (tltaa *TieredLegacyTaskAssignmentAdjuster) Adjust(item *LegacyTaskAssignment, value float64) float64 {
	for index := range len(tltaa.Bounds) {
		if value <= tltaa.Bounds[index] && index < len(tltaa.Rates) {
			return value * tltaa.Rates[index]
		}
	}
	return value
}

// LegacyTaskAssignmentEngine runs the legacy task assignment steps in order and keeps a trace of each.
type LegacyTaskAssignmentEngine struct {
	Steps   []LegacyTaskAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyTaskAssignmentEngine) Run(item *LegacyTaskAssignment) float64 {
	current := item.MeasuredValue()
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

func (l *LegacyTaskAssignmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyTaskAssignmentEngine) EvaluateAll(items []*LegacyTaskAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyTaskAssignmentEngine(flagsValue *flags.Registry) *LegacyTaskAssignmentEngine {
	return &LegacyTaskAssignmentEngine{
		Steps: []LegacyTaskAssignmentAdjuster{
			&FlaggedLegacyTaskAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-task-assignment-scheduled",
				Percent: -2.3,
			},
			&PercentLegacyTaskAssignmentAdjuster{Percent: 0.5},
			&MinimumLegacyTaskAssignmentAdjuster{Minimum: 43.1},
			&TieredLegacyTaskAssignmentAdjuster{Bounds: []float64{313.0, 2559.0}, Rates: []float64{0.84, 1.05}},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 44413.9,
	}
}

// LegacyTaskAssignmentView how screens and exports show a legacy task assignment.
type LegacyTaskAssignmentView struct {
	CodeText    string
	Name        string
	ShelfCode   string
	Score       string
	PromoCode   string
	PinnedText  string
	StatusLabel string
}

func ToLegacyTaskAssignmentView(item *LegacyTaskAssignment) *LegacyTaskAssignmentView {
	return &LegacyTaskAssignmentView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		ShelfCode:   item.ShelfCode,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyTaskAssignmentViews(items []*LegacyTaskAssignment) []*LegacyTaskAssignmentView {
	views := []*LegacyTaskAssignmentView{}
	for _, item := range items {
		views = append(views, ToLegacyTaskAssignmentView(item))
	}
	return views
}

func SumLegacyTaskAssignmentView(view *LegacyTaskAssignmentView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// LegacyTaskAssignmentReport totals of legacy task assignments by name.
type LegacyTaskAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyTaskAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyTaskAssignmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLegacyTaskAssignmentReport(title string, items []*LegacyTaskAssignment, clockValue clock.Clock) *LegacyTaskAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LegacyTaskAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLegacyTaskAssignment runs the default retry policy against a probe that succeeds late.
func ProbeLegacyTaskAssignment() int {
	policy := retry.DefaultPolicy("legacy-task-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LegacyTaskAssignmentBudgetFit counts how many amounts fit in a budget of 32869.0, in order.
func LegacyTaskAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32869.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLegacyTaskAssignment names the band a legacy task assignment score falls in.
func ClassifyLegacyTaskAssignment(score float64) string {
	if score < 53.9 {
		return "high"
	}
	if score < 83.2 {
		return "ok"
	}
	return "elevated"
}

func MergeLegacyTaskAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
