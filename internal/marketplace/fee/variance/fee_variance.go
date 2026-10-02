// Package variance holds the fee variance records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package variance

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeVarianceStatus where a fee variance is in its life cycle.
type FeeVarianceStatus string

const (
	FeeVarianceStatusOpen     FeeVarianceStatus = "open"
	FeeVarianceStatusInReview FeeVarianceStatus = "in_review"
	FeeVarianceStatusResolved FeeVarianceStatus = "resolved"
	FeeVarianceStatusReopened FeeVarianceStatus = "reopened"
	FeeVarianceStatusArchived FeeVarianceStatus = "archived"
)

// FeeVariance is a fee variance. Its code is unique within a tenant.
type FeeVariance struct {
	Code       string
	Name       string
	ShelfCode  string
	UnitPrice  float64
	Source     string
	Region     string
	FloorValue float64
	Version    int
	Locale     string
	Margin     float64
	Status     FeeVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeVariance) IsTerminal() bool {
	switch f.Status {
	case FeeVarianceStatusArchived:
		return true
	}
	return false
}

func (f *FeeVariance) CanMoveTo(next FeeVarianceStatus) bool {
	switch f.Status {
	case FeeVarianceStatusOpen:
		return next == FeeVarianceStatusResolved || next == FeeVarianceStatusArchived
	case FeeVarianceStatusInReview:
		switch next {
		case FeeVarianceStatusReopened, FeeVarianceStatusArchived:
			return true
		}
		return false
	case FeeVarianceStatusResolved:
		switch next {
		case FeeVarianceStatusReopened, FeeVarianceStatusArchived:
			return true
		}
		return false
	case FeeVarianceStatusReopened:
		switch next {
		case FeeVarianceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FeeVariance) MoveTo(next FeeVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FeeVariance) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FeeVariance) WeightedExposure() float64 {
	return math.Round((f.UnitPrice+f.FloorValue)*100) / 100
}

func (f *FeeVariance) Copy() *FeeVariance {
	return &FeeVariance{
		Code:       f.Code,
		Name:       f.Name,
		ShelfCode:  f.ShelfCode,
		UnitPrice:  f.UnitPrice,
		Source:     f.Source,
		Region:     f.Region,
		FloorValue: f.FloorValue,
		Version:    f.Version,
		Locale:     f.Locale,
		Margin:     f.Margin,
		Status:     f.Status,
	}
}

func (f *FeeVariance) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFeeVariance starts a fee variance in status open.
func NewFeeVariance(code string, name string) *FeeVariance {
	return &FeeVariance{
		Code:       code,
		Name:       name,
		ShelfCode:  "",
		UnitPrice:  0.0,
		Source:     "",
		Region:     "",
		FloorValue: 0.0,
		Version:    0,
		Locale:     "",
		Margin:     0.0,
		Status:     FeeVarianceStatusOpen,
	}
}

// FeeVarianceRule is a rule a fee variance must pass. Check returns its problems, or none.
type FeeVarianceRule interface {
	Check(item *FeeVariance) []string
}

type FeeVarianceAllowedSourceRule struct {
	Allowed []string
}

var _ FeeVarianceRule = (*FeeVarianceAllowedSourceRule)(nil)

func (f *FeeVarianceAllowedSourceRule) Check(item *FeeVariance) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is unknown", item.Source)}
	}
	return []string{}
}

type FeeVarianceFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ FeeVarianceRule = (*FeeVarianceFloorValueRangeRule)(nil)

func (f *FeeVarianceFloorValueRangeRule) Check(item *FeeVariance) []string {
	value := item.FloorValue
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, f.Max))
	}
	return problems
}

type FeeVarianceRequiredCodeRule struct {
	Message string
}

var _ FeeVarianceRule = (*FeeVarianceRequiredCodeRule)(nil)

func (f *FeeVarianceRequiredCodeRule) Check(item *FeeVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeVarianceSourceLengthRule struct {
	MaxLength int
}

var _ FeeVarianceRule = (*FeeVarianceSourceLengthRule)(nil)

func (f *FeeVarianceSourceLengthRule) Check(item *FeeVariance) []string {
	size := len(item.Source)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeVarianceValidator runs every rule of a fee variance.
type FeeVarianceValidator struct {
	Rules []FeeVarianceRule
}

func (f *FeeVarianceValidator) Validate(item *FeeVariance) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeVarianceValidator) RequireValid(item *FeeVariance) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeVarianceValidator) ValidateAll(items []*FeeVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeVarianceValidator() *FeeVarianceValidator {
	return &FeeVarianceValidator{
		Rules: []FeeVarianceRule{
			&FeeVarianceAllowedSourceRule{Allowed: []string{}},
			&FeeVarianceFloorValueRangeRule{Min: 7.8, Max: 388.0},
			&FeeVarianceRequiredCodeRule{Message: "fee variance needs an entry"},
			&FeeVarianceSourceLengthRule{MaxLength: 16},
		},
	}
}

// FeeVarianceStore keeps fee variances by code.
type FeeVarianceStore interface {
	Find(code string) (*FeeVariance, bool)
	Save(item *FeeVariance)
	Remove(code string) bool
	List() []*FeeVariance
}

// MemoryFeeVarianceStore keeps records in memory, in the order they were first saved.
type MemoryFeeVarianceStore struct {
	Items map[string]*FeeVariance
	Order []string
}

var _ FeeVarianceStore = (*MemoryFeeVarianceStore)(nil)

func (m *MemoryFeeVarianceStore) Find(code string) (*FeeVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeVarianceStore) Save(item *FeeVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeVarianceStore) Remove(code string) bool {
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

func (m *MemoryFeeVarianceStore) List() []*FeeVariance {
	out := []*FeeVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeVarianceStore() FeeVarianceStore {
	return &MemoryFeeVarianceStore{Items: map[string]*FeeVariance{}, Order: []string{}}
}

// CachedFeeVarianceStore serves reads from a short-lived cache in front of another store.
type CachedFeeVarianceStore struct {
	Inner  FeeVarianceStore
	Cache  *cache.TTLCache[*FeeVariance]
	Hits   int
	Misses int
}

var _ FeeVarianceStore = (*CachedFeeVarianceStore)(nil)

func (c *CachedFeeVarianceStore) Find(code string) (*FeeVariance, bool) {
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

func (c *CachedFeeVarianceStore) Save(item *FeeVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeVarianceStore) List() []*FeeVariance {
	return c.Inner.List()
}

func NewCachedFeeVarianceStore(inner FeeVarianceStore, ttl int, clockValue clock.Clock) FeeVarianceStore {
	return &CachedFeeVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeVarianceQuery selects fee variances. Empty fields match all.
type FeeVarianceQuery struct {
	Source     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (f *FeeVarianceQuery) Matches(item *FeeVariance) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
		return false
	}
	if item.Version < f.MinVersion {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeVarianceQuery) Apply(items []*FeeVariance) []*FeeVariance {
	matched := collections.Filter(items, func(candidate *FeeVariance) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeVariances(store FeeVarianceStore, query *FeeVarianceQuery) []*FeeVariance {
	return query.Apply(store.List())
}

// FeeVarianceStep is one step of the fee variance calculation.
type FeeVarianceStep interface {
	Describe() string
	Adjust(item *FeeVariance, value float64) float64
}

type TieredFeeVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeVarianceStep = (*TieredFeeVarianceAdjuster)(nil)

func (tfva *TieredFeeVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfva.Bounds))
}

func (tfva *TieredFeeVarianceAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	for index := range len(tfva.Bounds) {
		if value <= tfva.Bounds[index] && index < len(tfva.Rates) {
			return value * tfva.Rates[index]
		}
	}
	return value
}

type RoundingFeeVarianceAdjuster struct {
	Step float64
}

var _ FeeVarianceStep = (*RoundingFeeVarianceAdjuster)(nil)

func (r *RoundingFeeVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeVarianceAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FeeVarianceUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ FeeVarianceStep = (*FeeVarianceUnitPriceOffsetAdjuster)(nil)

func (f *FeeVarianceUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", f.Weight)
}

func (f *FeeVarianceUnitPriceOffsetAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	return value + item.UnitPrice*f.Weight
}

type PercentFeeVarianceAdjuster struct {
	Percent float64
}

var _ FeeVarianceStep = (*PercentFeeVarianceAdjuster)(nil)

func (p *PercentFeeVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeVarianceAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFeeVarianceAdjuster struct {
	Minimum float64
}

var _ FeeVarianceStep = (*MinimumFeeVarianceAdjuster)(nil)

func (m *MinimumFeeVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeVarianceAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceFeeVarianceAdjuster struct {
	Factors map[string]float64
}

var _ FeeVarianceStep = (*SourceFeeVarianceAdjuster)(nil)

func (s *SourceFeeVarianceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceFeeVarianceAdjuster) Adjust(item *FeeVariance, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FeeVarianceEngine runs the fee variance steps in order and keeps a trace of each.
type FeeVarianceEngine struct {
	Steps   []FeeVarianceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeVarianceEngine) Evaluate(item *FeeVariance) float64 {
	current := item.WeightedExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeVarianceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeVarianceEngine) EvaluateAll(items []*FeeVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeVarianceEngine() *FeeVarianceEngine {
	return &FeeVarianceEngine{
		Steps: []FeeVarianceStep{
			&TieredFeeVarianceAdjuster{
				Bounds: []float64{4139.0, 4166.0, 4424.0, 5105.0},
				Rates:  []float64{0.9, 1.14, 1.1, 1.07},
			},
			&RoundingFeeVarianceAdjuster{Step: 1.0},
			&FeeVarianceUnitPriceOffsetAdjuster{Weight: 1.82},
			&PercentFeeVarianceAdjuster{Percent: 24.1},
			&MinimumFeeVarianceAdjuster{Minimum: 38.9},
			&SourceFeeVarianceAdjuster{
				Factors: map[string]float64{"west": 1.06, "central": 1.03, "south": 0.95},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 72936.2,
	}
}

// FeeVarianceView how screens and exports show a fee variance.
type FeeVarianceView struct {
	Code        string
	NameText    string
	ShelfCode   string
	UnitPrice   string
	Source      string
	RegionText  string
	FloorValue  string
	Version     string
	Locale      string
	MarginText  string
	StatusLabel string
}

func ToFeeVarianceView(item *FeeVariance) *FeeVarianceView {
	return &FeeVarianceView{
		Code:        item.Code,
		NameText:    item.Name,
		ShelfCode:   item.ShelfCode,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Source:      item.Source,
		RegionText:  item.Region,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		Locale:      text.Truncate(item.Locale, 40),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeVarianceViews(items []*FeeVariance) []*FeeVarianceView {
	views := []*FeeVarianceView{}
	for _, item := range items {
		views = append(views, ToFeeVarianceView(item))
	}
	return views
}

func SumFeeVarianceView(view *FeeVarianceView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedUnitPrice + parsedFloorValue + float64(parsedVersion), nil
}

func FeeVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FeeVarianceBudgetFit counts how many amounts fit in a budget of 13532.0, in order.
func FeeVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13532.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeFeeVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
