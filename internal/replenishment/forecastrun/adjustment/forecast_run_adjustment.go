// Package adjustment holds the forecast run adjustment records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package adjustment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunAdjustmentStatus where a forecast run adjustment is in its life cycle.
type ForecastRunAdjustmentStatus string

const (
	ForecastRunAdjustmentStatusOpen     ForecastRunAdjustmentStatus = "open"
	ForecastRunAdjustmentStatusInReview ForecastRunAdjustmentStatus = "in_review"
	ForecastRunAdjustmentStatusResolved ForecastRunAdjustmentStatus = "resolved"
	ForecastRunAdjustmentStatusReopened ForecastRunAdjustmentStatus = "reopened"
	ForecastRunAdjustmentStatusArchived ForecastRunAdjustmentStatus = "archived"
)

// ForecastRunAdjustment is the record of a forecast run adjustment and its current status.
type ForecastRunAdjustment struct {
	Code      string
	Title     string
	SKU       string
	Unit      string
	PromoCode string
	Aisle     string
	Capacity  int
	Limit     int
	Status    ForecastRunAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunAdjustment) IsTerminal() bool {
	switch f.Status {
	case ForecastRunAdjustmentStatusArchived:
		return true
	}
	return false
}

func (f *ForecastRunAdjustment) CanMoveTo(next ForecastRunAdjustmentStatus) bool {
	switch f.Status {
	case ForecastRunAdjustmentStatusOpen:
		return next == ForecastRunAdjustmentStatusInReview
	case ForecastRunAdjustmentStatusInReview:
		return next == ForecastRunAdjustmentStatusResolved || next == ForecastRunAdjustmentStatusReopened
	case ForecastRunAdjustmentStatusResolved:
		switch next {
		case ForecastRunAdjustmentStatusArchived:
			return true
		}
		return false
	case ForecastRunAdjustmentStatusReopened:
		return next == ForecastRunAdjustmentStatusArchived
	}
	return false
}

func (f *ForecastRunAdjustment) MoveTo(next ForecastRunAdjustmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run adjustment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *ForecastRunAdjustment) AdjustedLoad() float64 {
	return math.Round((float64(f.Limit)+float64(f.Capacity))*100) / 100
}

func (f *ForecastRunAdjustment) Copy() *ForecastRunAdjustment {
	return &ForecastRunAdjustment{
		Code:      f.Code,
		Title:     f.Title,
		SKU:       f.SKU,
		Unit:      f.Unit,
		PromoCode: f.PromoCode,
		Aisle:     f.Aisle,
		Capacity:  f.Capacity,
		Limit:     f.Limit,
		Status:    f.Status,
	}
}

func (f *ForecastRunAdjustment) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewForecastRunAdjustment starts a forecast run adjustment in status open.
func NewForecastRunAdjustment(code string, title string) *ForecastRunAdjustment {
	return &ForecastRunAdjustment{
		Code:      code,
		Title:     title,
		SKU:       "",
		Unit:      "",
		PromoCode: "",
		Aisle:     "",
		Capacity:  0,
		Limit:     0,
		Status:    ForecastRunAdjustmentStatusOpen,
	}
}

// ForecastRunAdjustmentRule is a rule a forecast run adjustment must pass. Check returns its problems, or
// none.
type ForecastRunAdjustmentRule interface {
	Check(item *ForecastRunAdjustment) []string
}

type ForecastRunAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentCodePrefixRule)(nil)

func (f *ForecastRunAdjustmentCodePrefixRule) Check(item *ForecastRunAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunAdjustmentRequiredCodeRule struct {
	Message string
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentRequiredCodeRule)(nil)

func (f *ForecastRunAdjustmentRequiredCodeRule) Check(item *ForecastRunAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunAdjustmentUnitLengthRule struct {
	MaxLength int
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentUnitLengthRule)(nil)

func (f *ForecastRunAdjustmentUnitLengthRule) Check(item *ForecastRunAdjustment) []string {
	size := len(item.Unit)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunAdjustmentRequiredTitleRule struct {
	Message string
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentRequiredTitleRule)(nil)

func (f *ForecastRunAdjustmentRequiredTitleRule) Check(item *ForecastRunAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentCodeLengthRule)(nil)

func (f *ForecastRunAdjustmentCodeLengthRule) Check(item *ForecastRunAdjustment) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunAdjustmentLimitRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunAdjustmentRule = (*ForecastRunAdjustmentLimitRangeRule)(nil)

func (f *ForecastRunAdjustmentLimitRangeRule) Check(item *ForecastRunAdjustment) []string {
	value := item.Limit
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// ForecastRunAdjustmentValidator runs every rule of a forecast run adjustment.
type ForecastRunAdjustmentValidator struct {
	Rules []ForecastRunAdjustmentRule
}

func (f *ForecastRunAdjustmentValidator) Validate(item *ForecastRunAdjustment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunAdjustmentValidator) RequireValid(item *ForecastRunAdjustment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunAdjustmentValidator) ValidateAll(items []*ForecastRunAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunAdjustmentValidator() *ForecastRunAdjustmentValidator {
	return &ForecastRunAdjustmentValidator{
		Rules: []ForecastRunAdjustmentRule{
			&ForecastRunAdjustmentCodePrefixRule{Prefix: "OPS"},
			&ForecastRunAdjustmentRequiredCodeRule{Message: "forecast run adjustment needs a value"},
			&ForecastRunAdjustmentUnitLengthRule{MaxLength: 3600},
			&ForecastRunAdjustmentRequiredTitleRule{Message: "forecast run adjustment needs this field"},
			&ForecastRunAdjustmentCodeLengthRule{MaxLength: 86400},
			&ForecastRunAdjustmentLimitRangeRule{Min: 120, Max: 255},
		},
	}
}

// ForecastRunAdjustmentStore keeps forecast run adjustments by code.
type ForecastRunAdjustmentStore interface {
	Find(code string) (*ForecastRunAdjustment, bool)
	Save(item *ForecastRunAdjustment)
	Remove(code string) bool
	List() []*ForecastRunAdjustment
}

// MemoryForecastRunAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunAdjustmentStore struct {
	Items map[string]*ForecastRunAdjustment
	Order []string
}

var _ ForecastRunAdjustmentStore = (*MemoryForecastRunAdjustmentStore)(nil)

func (m *MemoryForecastRunAdjustmentStore) Find(code string) (*ForecastRunAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunAdjustmentStore) Save(item *ForecastRunAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunAdjustmentStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryForecastRunAdjustmentStore) List() []*ForecastRunAdjustment {
	out := []*ForecastRunAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunAdjustmentStore() ForecastRunAdjustmentStore {
	return &MemoryForecastRunAdjustmentStore{Items: map[string]*ForecastRunAdjustment{}, Order: []string{}}
}

// CachedForecastRunAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunAdjustmentStore struct {
	Inner  ForecastRunAdjustmentStore
	Cache  *cache.TTLCache[*ForecastRunAdjustment]
	Hits   int
	Misses int
}

var _ ForecastRunAdjustmentStore = (*CachedForecastRunAdjustmentStore)(nil)

func (c *CachedForecastRunAdjustmentStore) Find(code string) (*ForecastRunAdjustment, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedForecastRunAdjustmentStore) Save(item *ForecastRunAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunAdjustmentStore) List() []*ForecastRunAdjustment {
	return c.Inner.List()
}

func NewCachedForecastRunAdjustmentStore(inner ForecastRunAdjustmentStore, ttl int, clockValue clock.Clock) ForecastRunAdjustmentStore {
	return &CachedForecastRunAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunAdjustmentQuery selects forecast run adjustments. Empty fields match all.
type ForecastRunAdjustmentQuery struct {
	Unit        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunAdjustmentQuery) Matches(item *ForecastRunAdjustment) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunAdjustmentQuery) Apply(items []*ForecastRunAdjustment) []*ForecastRunAdjustment {
	matched := collections.Filter(items, func(candidate *ForecastRunAdjustment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunAdjustments(store ForecastRunAdjustmentStore, query *ForecastRunAdjustmentQuery) []*ForecastRunAdjustment {
	return query.Apply(store.List())
}

// ForecastRunAdjustmentFactor is one step of the forecast run adjustment calculation.
type ForecastRunAdjustmentFactor interface {
	Describe() string
	Adjust(item *ForecastRunAdjustment, value float64) float64
}

type RoundingForecastRunAdjustmentAdjuster struct {
	Step float64
}

var _ ForecastRunAdjustmentFactor = (*RoundingForecastRunAdjustmentAdjuster)(nil)

func (r *RoundingForecastRunAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunAdjustmentAdjuster) Adjust(item *ForecastRunAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumForecastRunAdjustmentAdjuster struct {
	Minimum float64
}

var _ ForecastRunAdjustmentFactor = (*MinimumForecastRunAdjustmentAdjuster)(nil)

func (m *MinimumForecastRunAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunAdjustmentAdjuster) Adjust(item *ForecastRunAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ForecastRunAdjustmentLimitOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunAdjustmentFactor = (*ForecastRunAdjustmentLimitOffsetAdjuster)(nil)

func (f *ForecastRunAdjustmentLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", f.Weight)
}

func (f *ForecastRunAdjustmentLimitOffsetAdjuster) Adjust(item *ForecastRunAdjustment, value float64) float64 {
	return value + float64(item.Limit)*f.Weight
}

// ForecastRunAdjustmentEngine runs the forecast run adjustment steps in order and keeps a trace of each.
type ForecastRunAdjustmentEngine struct {
	Steps   []ForecastRunAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunAdjustmentEngine) Compute(item *ForecastRunAdjustment) float64 {
	current := item.AdjustedLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunAdjustmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunAdjustmentEngine) EvaluateAll(items []*ForecastRunAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultForecastRunAdjustmentEngine() *ForecastRunAdjustmentEngine {
	return &ForecastRunAdjustmentEngine{
		Steps: []ForecastRunAdjustmentFactor{
			&RoundingForecastRunAdjustmentAdjuster{Step: 0.5},
			&MinimumForecastRunAdjustmentAdjuster{Minimum: 1.0},
			&ForecastRunAdjustmentLimitOffsetAdjuster{Weight: 0.75},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 38499.8,
	}
}

// ForecastRunAdjustmentView how screens and exports show a forecast run adjustment.
type ForecastRunAdjustmentView struct {
	Code         string
	Title        string
	SKU          string
	UnitText     string
	PromoCode    string
	Aisle        string
	CapacityText string
	LimitText    string
	StatusLabel  string
}

func ToForecastRunAdjustmentView(item *ForecastRunAdjustment) *ForecastRunAdjustmentView {
	return &ForecastRunAdjustmentView{
		Code:         item.Code,
		Title:        item.Title,
		SKU:          item.SKU,
		UnitText:     item.Unit,
		PromoCode:    item.PromoCode,
		Aisle:        item.Aisle,
		CapacityText: strconv.Itoa(item.Capacity),
		LimitText:    strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunAdjustmentViews(items []*ForecastRunAdjustment) []*ForecastRunAdjustmentView {
	views := []*ForecastRunAdjustmentView{}
	for _, item := range items {
		views = append(views, ToForecastRunAdjustmentView(item))
	}
	return views
}

func SumForecastRunAdjustmentView(view *ForecastRunAdjustmentView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedLimit), nil
}

// ForecastRunAdjustmentReport totals of forecast run adjustments by unit.
type ForecastRunAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunAdjustmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunAdjustmentReport(title string, items []*ForecastRunAdjustment, clockValue clock.Clock) *ForecastRunAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &ForecastRunAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ForecastRunAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeForecastRunAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunAdjustment() int {
	policy := retry.DefaultPolicy("forecast-run-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func MergeForecastRunAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
