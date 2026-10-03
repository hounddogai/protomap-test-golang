package checkpoint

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

// LookbookThresholdStatus where a lookbook threshold is in its life cycle.
type LookbookThresholdStatus string

const (
	LookbookThresholdStatusCreated   LookbookThresholdStatus = "created"
	LookbookThresholdStatusValidated LookbookThresholdStatus = "validated"
	LookbookThresholdStatusPublished LookbookThresholdStatus = "published"
	LookbookThresholdStatusRetired   LookbookThresholdStatus = "retired"
)

// LookbookThreshold is a lookbook threshold. Its code is unique within a tenant.
type LookbookThreshold struct {
	Code      string
	Title     string
	Tags      []string
	Threshold float64
	Attempts  int
	Source    string
	Capacity  int
	Reviewer  string
	StoreID   string
	Category  string
	OwnerID   string
	Status    LookbookThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookThreshold) IsTerminal() bool {
	switch l.Status {
	case LookbookThresholdStatusRetired:
		return true
	}
	return false
}

func (l *LookbookThreshold) CanMoveTo(next LookbookThresholdStatus) bool {
	switch l.Status {
	case LookbookThresholdStatusCreated:
		return next == LookbookThresholdStatusValidated || next == LookbookThresholdStatusRetired
	case LookbookThresholdStatusValidated:
		return next == LookbookThresholdStatusPublished || next == LookbookThresholdStatusRetired
	case LookbookThresholdStatusPublished:
		return next == LookbookThresholdStatusRetired
	}
	return false
}

func (l *LookbookThreshold) MoveTo(next LookbookThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookThreshold) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LookbookThreshold) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LookbookThreshold) AdjustedTotal() float64 {
	return math.Round((float64(l.Attempts)-float64(l.Capacity))*100) / 100
}

func (l *LookbookThreshold) Copy() *LookbookThreshold {
	return &LookbookThreshold{
		Code:      l.Code,
		Title:     l.Title,
		Tags:      l.Tags,
		Threshold: l.Threshold,
		Attempts:  l.Attempts,
		Source:    l.Source,
		Capacity:  l.Capacity,
		Reviewer:  l.Reviewer,
		StoreID:   l.StoreID,
		Category:  l.Category,
		OwnerID:   l.OwnerID,
		Status:    l.Status,
	}
}

func (l *LookbookThreshold) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLookbookThreshold starts a lookbook threshold in status created.
func NewLookbookThreshold(code string, title string) *LookbookThreshold {
	return &LookbookThreshold{
		Code:      code,
		Title:     title,
		Tags:      []string{},
		Threshold: 0.0,
		Attempts:  0,
		Source:    "",
		Capacity:  0,
		Reviewer:  "",
		StoreID:   "",
		Category:  "",
		OwnerID:   "",
		Status:    LookbookThresholdStatusCreated,
	}
}

// LookbookThresholdRule is a rule a lookbook threshold must pass. Check returns its problems, or none.
type LookbookThresholdRule interface {
	Check(item *LookbookThreshold) []string
}

type LookbookThresholdCodeLengthRule struct {
	MaxLength int
}

var _ LookbookThresholdRule = (*LookbookThresholdCodeLengthRule)(nil)

func (l *LookbookThresholdCodeLengthRule) Check(item *LookbookThreshold) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookThresholdAttemptsRangeRule struct {
	Min int
	Max int
}

var _ LookbookThresholdRule = (*LookbookThresholdAttemptsRangeRule)(nil)

func (l *LookbookThresholdAttemptsRangeRule) Check(item *LookbookThreshold) []string {
	value := item.Attempts
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookThresholdTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ LookbookThresholdRule = (*LookbookThresholdTagsLimitRule)(nil)

func (l *LookbookThresholdTagsLimitRule) Check(item *LookbookThreshold) []string {
	problems := []string{}
	if len(item.Tags) > l.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), l.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(l.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type LookbookThresholdCodePrefixRule struct {
	Prefix string
}

var _ LookbookThresholdRule = (*LookbookThresholdCodePrefixRule)(nil)

func (l *LookbookThresholdCodePrefixRule) Check(item *LookbookThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LookbookThresholdValidator runs every rule of a lookbook threshold.
type LookbookThresholdValidator struct {
	Rules []LookbookThresholdRule
}

func (l *LookbookThresholdValidator) Validate(item *LookbookThreshold) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookThresholdValidator) RequireValid(item *LookbookThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookThresholdValidator) ValidateAll(items []*LookbookThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookThresholdValidator() *LookbookThresholdValidator {
	return &LookbookThresholdValidator{
		Rules: []LookbookThresholdRule{
			&LookbookThresholdCodeLengthRule{MaxLength: 86400},
			&LookbookThresholdAttemptsRangeRule{Min: 64, Max: 80},
			&LookbookThresholdTagsLimitRule{MaxCount: 86400, Banned: []string{"weighted"}},
			&LookbookThresholdCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// LookbookThresholdFactor is one step of the lookbook threshold calculation.
type LookbookThresholdFactor interface {
	Describe() string
	Adjust(item *LookbookThreshold, value float64) float64
}

type TieredLookbookThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookThresholdFactor = (*TieredLookbookThresholdAdjuster)(nil)

func (tlta *TieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlta.Bounds))
}

func (tlta *TieredLookbookThresholdAdjuster) Adjust(item *LookbookThreshold, value float64) float64 {
	for index := range len(tlta.Bounds) {
		if value <= tlta.Bounds[index] && index < len(tlta.Rates) {
			return value * tlta.Rates[index]
		}
	}
	return value
}

type MinimumLookbookThresholdAdjuster struct {
	Minimum float64
}

var _ LookbookThresholdFactor = (*MinimumLookbookThresholdAdjuster)(nil)

func (m *MinimumLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookThresholdAdjuster) Adjust(item *LookbookThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceLookbookThresholdAdjuster struct {
	Factors map[string]float64
}

var _ LookbookThresholdFactor = (*SourceLookbookThresholdAdjuster)(nil)

func (s *SourceLookbookThresholdAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLookbookThresholdAdjuster) Adjust(item *LookbookThreshold, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLookbookThresholdAdjuster struct {
	Percent float64
}

var _ LookbookThresholdFactor = (*PercentLookbookThresholdAdjuster)(nil)

func (p *PercentLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookThresholdAdjuster) Adjust(item *LookbookThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LookbookThresholdThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LookbookThresholdFactor = (*LookbookThresholdThresholdOffsetAdjuster)(nil)

func (l *LookbookThresholdThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LookbookThresholdThresholdOffsetAdjuster) Adjust(item *LookbookThreshold, value float64) float64 {
	return value + item.Threshold*l.Weight
}

// LookbookThresholdEngine runs the lookbook threshold steps in order and keeps a trace of each.
type LookbookThresholdEngine struct {
	Steps   []LookbookThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookThresholdEngine) Price(item *LookbookThreshold) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookThresholdEngine) EvaluateAll(items []*LookbookThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookThresholdEngine() *LookbookThresholdEngine {
	return &LookbookThresholdEngine{
		Steps: []LookbookThresholdFactor{
			&TieredLookbookThresholdAdjuster{
				Bounds: []float64{324.0, 2210.0, 4836.0},
				Rates:  []float64{1.04, 1.01, 1.1},
			},
			&MinimumLookbookThresholdAdjuster{Minimum: 3.8},
			&SourceLookbookThresholdAdjuster{
				Factors: map[string]float64{"south": 1.38, "retail": 1.14, "central": 1.24},
			},
			&PercentLookbookThresholdAdjuster{Percent: -0.7},
			&LookbookThresholdThresholdOffsetAdjuster{Weight: 0.07},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 85156.4,
	}
}

// LookbookThresholdView how screens and exports show a lookbook threshold.
type LookbookThresholdView struct {
	Code         string
	TitleText    string
	Threshold    string
	AttemptsText string
	Source       string
	Capacity     string
	Reviewer     string
	StoreID      string
	Category     string
	OwnerID      string
	StatusLabel  string
}

func ToLookbookThresholdView(item *LookbookThreshold) *LookbookThresholdView {
	return &LookbookThresholdView{
		Code:         item.Code,
		TitleText:    item.Title,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		Source:       item.Source,
		Capacity:     strconv.Itoa(item.Capacity),
		Reviewer:     item.Reviewer,
		StoreID:      item.StoreID,
		Category:     text.Truncate(item.Category, 64),
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookThresholdViews(items []*LookbookThreshold) []*LookbookThresholdView {
	views := []*LookbookThresholdView{}
	for _, item := range items {
		views = append(views, ToLookbookThresholdView(item))
	}
	return views
}

func SumLookbookThresholdView(view *LookbookThresholdView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedThreshold + float64(parsedAttempts) + float64(parsedCapacity), nil
}

// LookbookThresholdReport totals of lookbook thresholds by source.
type LookbookThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookThresholdReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLookbookThresholdReport(title string, items []*LookbookThreshold, clockValue clock.Clock) *LookbookThresholdReport {
	groups := collections.GroupBy(items, func(entry *LookbookThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookThreshold) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LookbookThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// LookbookThresholdBudgetFit counts how many amounts fit in a budget of 46182.0, in order.
func LookbookThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46182.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LookbookThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
