// Package forecast holds the fallback fee forecast records of marketplace's fee work, and the rules, stores,
// and calculations around them.
package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackFeeForecastStatus where a fallback fee forecast is in its life cycle.
type FallbackFeeForecastStatus string

const (
	FallbackFeeForecastStatusPlanned    FallbackFeeForecastStatus = "planned"
	FallbackFeeForecastStatusScheduled  FallbackFeeForecastStatus = "scheduled"
	FallbackFeeForecastStatusInProgress FallbackFeeForecastStatus = "in_progress"
	FallbackFeeForecastStatusCompleted  FallbackFeeForecastStatus = "completed"
	FallbackFeeForecastStatusCancelled  FallbackFeeForecastStatus = "cancelled"
)

// FallbackFeeForecast is a fallback fee forecast. Its code is unique within a tenant.
type FallbackFeeForecast struct {
	Code       string
	Label      string
	BasketSize int
	ListPrice  float64
	Sequence   int
	EndsAt     int
	FloorValue float64
	Unit       string
	Version    int
	Status     FallbackFeeForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackFeeForecast) IsTerminal() bool {
	switch f.Status {
	case FallbackFeeForecastStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackFeeForecast) CanMoveTo(next FallbackFeeForecastStatus) bool {
	switch f.Status {
	case FallbackFeeForecastStatusPlanned:
		switch next {
		case FallbackFeeForecastStatusScheduled, FallbackFeeForecastStatusCancelled:
			return true
		}
		return false
	case FallbackFeeForecastStatusScheduled:
		return next == FallbackFeeForecastStatusInProgress || next == FallbackFeeForecastStatusCompleted
	case FallbackFeeForecastStatusInProgress:
		switch next {
		case FallbackFeeForecastStatusCompleted, FallbackFeeForecastStatusCancelled:
			return true
		}
		return false
	case FallbackFeeForecastStatusCompleted:
		switch next {
		case FallbackFeeForecastStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackFeeForecast) MoveTo(next FallbackFeeForecastStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback fee forecast %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	f.Version += 1
	return nil
}

func (f *FallbackFeeForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback fee forecast", f.Code)
}

func (f *FallbackFeeForecast) AdjustedTotal() float64 {
	return math.Round((f.ListPrice-float64(f.EndsAt))*100) / 100
}

func (f *FallbackFeeForecast) Copy() *FallbackFeeForecast {
	return &FallbackFeeForecast{
		Code:       f.Code,
		Label:      f.Label,
		BasketSize: f.BasketSize,
		ListPrice:  f.ListPrice,
		Sequence:   f.Sequence,
		EndsAt:     f.EndsAt,
		FloorValue: f.FloorValue,
		Unit:       f.Unit,
		Version:    f.Version,
		Status:     f.Status,
	}
}

func (f *FallbackFeeForecast) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFallbackFeeForecast starts a fallback fee forecast in status planned.
func NewFallbackFeeForecast(code string, label string) *FallbackFeeForecast {
	return &FallbackFeeForecast{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		ListPrice:  0.0,
		Sequence:   0,
		EndsAt:     0,
		FloorValue: 0.0,
		Unit:       "",
		Version:    0,
		Status:     FallbackFeeForecastStatusPlanned,
	}
}

// FallbackFeeForecastRule is a rule a fallback fee forecast must pass. Check returns its problems, or none.
type FallbackFeeForecastRule interface {
	Check(item *FallbackFeeForecast) []string
}

type FallbackFeeForecastRequiredCodeRule struct {
	Message string
}

var _ FallbackFeeForecastRule = (*FallbackFeeForecastRequiredCodeRule)(nil)

func (f *FallbackFeeForecastRequiredCodeRule) Check(item *FallbackFeeForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackFeeForecastSequenceRangeRule struct {
	Min int
	Max int
}

var _ FallbackFeeForecastRule = (*FallbackFeeForecastSequenceRangeRule)(nil)

func (f *FallbackFeeForecastSequenceRangeRule) Check(item *FallbackFeeForecast) []string {
	value := item.Sequence
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackFeeForecastCodePrefixRule struct {
	Prefix string
}

var _ FallbackFeeForecastRule = (*FallbackFeeForecastCodePrefixRule)(nil)

func (f *FallbackFeeForecastCodePrefixRule) Check(item *FallbackFeeForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackFeeForecastListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackFeeForecastRule = (*FallbackFeeForecastListPriceRangeRule)(nil)

func (f *FallbackFeeForecastListPriceRangeRule) Check(item *FallbackFeeForecast) []string {
	value := item.ListPrice
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackFeeForecastEndsAtRangeRule struct {
	Min int
	Max int
}

var _ FallbackFeeForecastRule = (*FallbackFeeForecastEndsAtRangeRule)(nil)

func (f *FallbackFeeForecastEndsAtRangeRule) Check(item *FallbackFeeForecast) []string {
	value := item.EndsAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FallbackFeeForecastValidator runs every rule of a fallback fee forecast.
type FallbackFeeForecastValidator struct {
	Rules []FallbackFeeForecastRule
}

func (f *FallbackFeeForecastValidator) Validate(item *FallbackFeeForecast) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackFeeForecastValidator) RequireValid(item *FallbackFeeForecast) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackFeeForecastValidator) ValidateAll(items []*FallbackFeeForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackFeeForecastValidator() *FallbackFeeForecastValidator {
	return &FallbackFeeForecastValidator{
		Rules: []FallbackFeeForecastRule{
			&FallbackFeeForecastRequiredCodeRule{Message: "fallback fee forecast needs an entry"},
			&FallbackFeeForecastSequenceRangeRule{Min: 64, Max: 1000},
			&FallbackFeeForecastCodePrefixRule{Prefix: "OPS"},
			&FallbackFeeForecastListPriceRangeRule{Min: 5.3, Max: 2630.4},
			&FallbackFeeForecastEndsAtRangeRule{Min: 64, Max: 255},
		},
	}
}

// FallbackFeeForecastStore keeps fallback fee forecasts by code.
type FallbackFeeForecastStore interface {
	Find(code string) (*FallbackFeeForecast, bool)
	Save(item *FallbackFeeForecast)
	Remove(code string) bool
	List() []*FallbackFeeForecast
}

// MemoryFallbackFeeForecastStore keeps records in memory, in the order they were first saved.
type MemoryFallbackFeeForecastStore struct {
	Items map[string]*FallbackFeeForecast
	Order []string
}

var _ FallbackFeeForecastStore = (*MemoryFallbackFeeForecastStore)(nil)

func (m *MemoryFallbackFeeForecastStore) Find(code string) (*FallbackFeeForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackFeeForecastStore) Save(item *FallbackFeeForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackFeeForecastStore) Remove(code string) bool {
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

func (m *MemoryFallbackFeeForecastStore) List() []*FallbackFeeForecast {
	out := []*FallbackFeeForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackFeeForecastStore() FallbackFeeForecastStore {
	return &MemoryFallbackFeeForecastStore{Items: map[string]*FallbackFeeForecast{}, Order: []string{}}
}

// CachedFallbackFeeForecastStore serves reads from a short-lived cache in front of another store.
type CachedFallbackFeeForecastStore struct {
	Inner  FallbackFeeForecastStore
	Cache  *cache.TTLCache[*FallbackFeeForecast]
	Hits   int
	Misses int
}

var _ FallbackFeeForecastStore = (*CachedFallbackFeeForecastStore)(nil)

func (c *CachedFallbackFeeForecastStore) Find(code string) (*FallbackFeeForecast, bool) {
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

func (c *CachedFallbackFeeForecastStore) Save(item *FallbackFeeForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackFeeForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackFeeForecastStore) List() []*FallbackFeeForecast {
	return c.Inner.List()
}

func NewCachedFallbackFeeForecastStore(inner FallbackFeeForecastStore, ttl int, clockValue clock.Clock) FallbackFeeForecastStore {
	return &CachedFallbackFeeForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackFeeForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackFeeForecastQuery selects fallback fee forecasts. Empty fields match all.
type FallbackFeeForecastQuery struct {
	Unit          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (f *FallbackFeeForecastQuery) Matches(item *FallbackFeeForecast) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.BasketSize < f.MinBasketSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackFeeForecastQuery) Apply(items []*FallbackFeeForecast) []*FallbackFeeForecast {
	matched := collections.Filter(items, func(candidate *FallbackFeeForecast) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackFeeForecasts(store FallbackFeeForecastStore, query *FallbackFeeForecastQuery) []*FallbackFeeForecast {
	return query.Apply(store.List())
}

// FallbackFeeForecastFactor is one step of the fallback fee forecast calculation.
type FallbackFeeForecastFactor interface {
	Describe() string
	Adjust(item *FallbackFeeForecast, value float64) float64
}

type TieredFallbackFeeForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackFeeForecastFactor = (*TieredFallbackFeeForecastAdjuster)(nil)

func (tfffa *TieredFallbackFeeForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfffa.Bounds))
}

func (tfffa *TieredFallbackFeeForecastAdjuster) Adjust(item *FallbackFeeForecast, value float64) float64 {
	for index := range len(tfffa.Bounds) {
		if value <= tfffa.Bounds[index] && index < len(tfffa.Rates) {
			return value * tfffa.Rates[index]
		}
	}
	return value
}

type RoundingFallbackFeeForecastAdjuster struct {
	Step float64
}

var _ FallbackFeeForecastFactor = (*RoundingFallbackFeeForecastAdjuster)(nil)

func (r *RoundingFallbackFeeForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackFeeForecastAdjuster) Adjust(item *FallbackFeeForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentFallbackFeeForecastAdjuster struct {
	Percent float64
}

var _ FallbackFeeForecastFactor = (*PercentFallbackFeeForecastAdjuster)(nil)

func (p *PercentFallbackFeeForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackFeeForecastAdjuster) Adjust(item *FallbackFeeForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapFallbackFeeForecastAdjuster struct {
	Cap float64
}

var _ FallbackFeeForecastFactor = (*CapFallbackFeeForecastAdjuster)(nil)

func (c *CapFallbackFeeForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackFeeForecastAdjuster) Adjust(item *FallbackFeeForecast, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFallbackFeeForecastAdjuster struct {
	Minimum float64
}

var _ FallbackFeeForecastFactor = (*MinimumFallbackFeeForecastAdjuster)(nil)

func (m *MinimumFallbackFeeForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackFeeForecastAdjuster) Adjust(item *FallbackFeeForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FallbackFeeForecastEngine runs the fallback fee forecast steps in order and keeps a trace of each.
type FallbackFeeForecastEngine struct {
	Steps   []FallbackFeeForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackFeeForecastEngine) Compute(item *FallbackFeeForecast) float64 {
	current := item.AdjustedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackFeeForecastEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackFeeForecastEngine) EvaluateAll(items []*FallbackFeeForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackFeeForecastEngine() *FallbackFeeForecastEngine {
	return &FallbackFeeForecastEngine{
		Steps: []FallbackFeeForecastFactor{
			&TieredFallbackFeeForecastAdjuster{
				Bounds: []float64{766.0, 1773.0, 6773.0},
				Rates:  []float64{0.96, 1.09, 0.92},
			},
			&RoundingFallbackFeeForecastAdjuster{Step: 5.0},
			&PercentFallbackFeeForecastAdjuster{Percent: 0.8},
			&CapFallbackFeeForecastAdjuster{Cap: 4187.0},
			&MinimumFallbackFeeForecastAdjuster{Minimum: 17.5},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 24733.2,
	}
}

// FallbackFeeForecastView how screens and exports show a fallback fee forecast.
type FallbackFeeForecastView struct {
	Code          string
	Label         string
	BasketSize    string
	ListPriceText string
	Sequence      string
	EndsAt        string
	FloorValue    string
	Unit          string
	Version       string
	StatusLabel   string
}

func ToFallbackFeeForecastView(item *FallbackFeeForecast) *FallbackFeeForecastView {
	return &FallbackFeeForecastView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		BasketSize:    strconv.Itoa(item.BasketSize),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Sequence:      strconv.Itoa(item.Sequence),
		EndsAt:        strconv.Itoa(item.EndsAt),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Unit:          item.Unit,
		Version:       strconv.Itoa(item.Version),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackFeeForecastViews(items []*FallbackFeeForecast) []*FallbackFeeForecastView {
	views := []*FallbackFeeForecastView{}
	for _, item := range items {
		views = append(views, ToFallbackFeeForecastView(item))
	}
	return views
}

func SumFallbackFeeForecastView(view *FallbackFeeForecastView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedBasketSize) + parsedListPrice + float64(parsedSequence), nil
}

// FallbackFeeForecastBudgetFit counts how many amounts fit in a budget of 2495.0, in order.
func FallbackFeeForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2495.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeFallbackFeeForecast runs the default retry policy against a probe that succeeds late.
func ProbeFallbackFeeForecast() int {
	policy := retry.DefaultPolicy("fallback-fee-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackFeeForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeFallbackFeeForecastCode puts a fallback fee forecast code in its canonical FFF- form.
func NormalizeFallbackFeeForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FFF-") {
		return clean
	}
	return fmt.Sprintf("FFF-%v", strings.ReplaceAll(clean, " ", "-"))
}
