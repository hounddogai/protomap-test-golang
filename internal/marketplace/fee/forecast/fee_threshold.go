package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeThresholdStatus where a fee threshold is in its life cycle.
type FeeThresholdStatus string

const (
	FeeThresholdStatusOpen     FeeThresholdStatus = "open"
	FeeThresholdStatusInReview FeeThresholdStatus = "in_review"
	FeeThresholdStatusResolved FeeThresholdStatus = "resolved"
	FeeThresholdStatusReopened FeeThresholdStatus = "reopened"
	FeeThresholdStatusArchived FeeThresholdStatus = "archived"
)

// FeeThreshold is one fee threshold, with what the planners need to act on it.
type FeeThreshold struct {
	Code            string
	Name            string
	Limit           int
	Visible         bool
	DurationMinutes int
	TaxCode         string
	VendorID        string
	Rate            float64
	Status          FeeThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeThreshold) IsTerminal() bool {
	switch f.Status {
	case FeeThresholdStatusArchived:
		return true
	}
	return false
}

func (f *FeeThreshold) CanMoveTo(next FeeThresholdStatus) bool {
	switch f.Status {
	case FeeThresholdStatusOpen:
		return next == FeeThresholdStatusInReview || next == FeeThresholdStatusResolved
	case FeeThresholdStatusInReview:
		return next == FeeThresholdStatusResolved || next == FeeThresholdStatusReopened
	case FeeThresholdStatusResolved:
		return next == FeeThresholdStatusArchived
	case FeeThresholdStatusReopened:
		return next == FeeThresholdStatusArchived
	}
	return false
}

func (f *FeeThreshold) MoveTo(next FeeThresholdStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee threshold %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *FeeThreshold) EffectiveValue() float64 {
	return math.Round((float64(f.Limit)+float64(f.DurationMinutes))*100) / 100
}

func (f *FeeThreshold) Copy() *FeeThreshold {
	return &FeeThreshold{
		Code:            f.Code,
		Name:            f.Name,
		Limit:           f.Limit,
		Visible:         f.Visible,
		DurationMinutes: f.DurationMinutes,
		TaxCode:         f.TaxCode,
		VendorID:        f.VendorID,
		Rate:            f.Rate,
		Status:          f.Status,
	}
}

func (f *FeeThreshold) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFeeThreshold starts a fee threshold in status open.
func NewFeeThreshold(code string, name string) *FeeThreshold {
	return &FeeThreshold{
		Code:            code,
		Name:            name,
		Limit:           0,
		Visible:         false,
		DurationMinutes: 0,
		TaxCode:         "",
		VendorID:        "",
		Rate:            0.0,
		Status:          FeeThresholdStatusOpen,
	}
}

// FeeThresholdRule is a rule a fee threshold must pass. Check returns its problems, or none.
type FeeThresholdRule interface {
	Check(item *FeeThreshold) []string
}

type FeeThresholdRequiredNameRule struct {
	Message string
}

var _ FeeThresholdRule = (*FeeThresholdRequiredNameRule)(nil)

func (f *FeeThresholdRequiredNameRule) Check(item *FeeThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeThresholdRequiredCodeRule struct {
	Message string
}

var _ FeeThresholdRule = (*FeeThresholdRequiredCodeRule)(nil)

func (f *FeeThresholdRequiredCodeRule) Check(item *FeeThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeThresholdRequiredTaxCodeRule struct {
	Message string
}

var _ FeeThresholdRule = (*FeeThresholdRequiredTaxCodeRule)(nil)

func (f *FeeThresholdRequiredTaxCodeRule) Check(item *FeeThreshold) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeThresholdValidator runs every rule of a fee threshold.
type FeeThresholdValidator struct {
	Rules []FeeThresholdRule
}

func (f *FeeThresholdValidator) Validate(item *FeeThreshold) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeThresholdValidator) RequireValid(item *FeeThreshold) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeThresholdValidator) ValidateAll(items []*FeeThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeThresholdValidator() *FeeThresholdValidator {
	return &FeeThresholdValidator{
		Rules: []FeeThresholdRule{
			&FeeThresholdRequiredNameRule{Message: "fee threshold needs a value"},
			&FeeThresholdRequiredCodeRule{Message: "fee threshold needs this field"},
			&FeeThresholdRequiredTaxCodeRule{Message: "fee threshold needs this field"},
		},
	}
}

// FeeThresholdStore keeps fee thresholds by code.
type FeeThresholdStore interface {
	Find(code string) (*FeeThreshold, bool)
	Save(item *FeeThreshold)
	Remove(code string) bool
	List() []*FeeThreshold
}

// MemoryFeeThresholdStore keeps records in memory, in the order they were first saved.
type MemoryFeeThresholdStore struct {
	Items map[string]*FeeThreshold
	Order []string
}

var _ FeeThresholdStore = (*MemoryFeeThresholdStore)(nil)

func (m *MemoryFeeThresholdStore) Find(code string) (*FeeThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeThresholdStore) Save(item *FeeThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeThresholdStore) Remove(code string) bool {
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

func (m *MemoryFeeThresholdStore) List() []*FeeThreshold {
	out := []*FeeThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeThresholdStore() FeeThresholdStore {
	return &MemoryFeeThresholdStore{Items: map[string]*FeeThreshold{}, Order: []string{}}
}

// CachedFeeThresholdStore serves reads from a short-lived cache in front of another store.
type CachedFeeThresholdStore struct {
	Inner  FeeThresholdStore
	Cache  *cache.TTLCache[*FeeThreshold]
	Hits   int
	Misses int
}

var _ FeeThresholdStore = (*CachedFeeThresholdStore)(nil)

func (c *CachedFeeThresholdStore) Find(code string) (*FeeThreshold, bool) {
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

func (c *CachedFeeThresholdStore) Save(item *FeeThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeThresholdStore) List() []*FeeThreshold {
	return c.Inner.List()
}

func NewCachedFeeThresholdStore(inner FeeThresholdStore, ttl int, clockValue clock.Clock) FeeThresholdStore {
	return &CachedFeeThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeThresholdQuery selects fee thresholds. Empty fields match all.
type FeeThresholdQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (f *FeeThresholdQuery) Matches(item *FeeThreshold) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Rate < f.MinRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeThresholdQuery) Apply(items []*FeeThreshold) []*FeeThreshold {
	matched := collections.Filter(items, func(candidate *FeeThreshold) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeThresholds(store FeeThresholdStore, query *FeeThresholdQuery) []*FeeThreshold {
	return query.Apply(store.List())
}

// FeeThresholdModifier is one step of the fee threshold calculation.
type FeeThresholdModifier interface {
	Describe() string
	Adjust(item *FeeThreshold, value float64) float64
}

type MinimumFeeThresholdAdjuster struct {
	Minimum float64
}

var _ FeeThresholdModifier = (*MinimumFeeThresholdAdjuster)(nil)

func (m *MinimumFeeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeThresholdAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FeeThresholdLimitOffsetAdjuster struct {
	Weight float64
}

var _ FeeThresholdModifier = (*FeeThresholdLimitOffsetAdjuster)(nil)

func (f *FeeThresholdLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", f.Weight)
}

func (f *FeeThresholdLimitOffsetAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	return value + float64(item.Limit)*f.Weight
}

type PercentFeeThresholdAdjuster struct {
	Percent float64
}

var _ FeeThresholdModifier = (*PercentFeeThresholdAdjuster)(nil)

func (p *PercentFeeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeThresholdAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFeeThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeThresholdModifier = (*FlaggedFeeThresholdAdjuster)(nil)

func (f *FlaggedFeeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeThresholdAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapFeeThresholdAdjuster struct {
	Cap float64
}

var _ FeeThresholdModifier = (*CapFeeThresholdAdjuster)(nil)

func (c *CapFeeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeThresholdAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredFeeThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeThresholdModifier = (*TieredFeeThresholdAdjuster)(nil)

func (tfta *TieredFeeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfta.Bounds))
}

func (tfta *TieredFeeThresholdAdjuster) Adjust(item *FeeThreshold, value float64) float64 {
	for index := range len(tfta.Bounds) {
		if value <= tfta.Bounds[index] && index < len(tfta.Rates) {
			return value * tfta.Rates[index]
		}
	}
	return value
}

// FeeThresholdEngine runs the fee threshold steps in order and keeps a trace of each.
type FeeThresholdEngine struct {
	Steps   []FeeThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeThresholdEngine) Evaluate(item *FeeThreshold) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeThresholdEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeThresholdEngine) EvaluateAll(items []*FeeThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeThresholdEngine(flagsValue *flags.Registry) *FeeThresholdEngine {
	return &FeeThresholdEngine{
		Steps: []FeeThresholdModifier{
			&MinimumFeeThresholdAdjuster{Minimum: 36.4},
			&FeeThresholdLimitOffsetAdjuster{Weight: 0.36},
			&PercentFeeThresholdAdjuster{Percent: -9.4},
			&FlaggedFeeThresholdAdjuster{Flags: flagsValue, Flag: "fee-threshold-weighted", Percent: -8.8},
			&CapFeeThresholdAdjuster{Cap: 20888.0},
			&TieredFeeThresholdAdjuster{
				Bounds: []float64{1179.0, 1829.0, 3162.0, 9082.0},
				Rates:  []float64{1.09, 0.96, 1.2, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 92165.5,
	}
}

// FeeThresholdView how screens and exports show a fee threshold.
type FeeThresholdView struct {
	Code            string
	Name            string
	Limit           string
	Visible         string
	DurationMinutes string
	TaxCode         string
	VendorID        string
	Rate            string
	StatusLabel     string
}

func ToFeeThresholdView(item *FeeThreshold) *FeeThresholdView {
	return &FeeThresholdView{
		Code:            item.Code,
		Name:            item.Name,
		Limit:           strconv.Itoa(item.Limit),
		Visible:         fmt.Sprintf("%v", item.Visible),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		TaxCode:         item.TaxCode,
		VendorID:        item.VendorID,
		Rate:            strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFeeThresholdViews(items []*FeeThreshold) []*FeeThresholdView {
	views := []*FeeThresholdView{}
	for _, item := range items {
		views = append(views, ToFeeThresholdView(item))
	}
	return views
}

func SumFeeThresholdView(view *FeeThresholdView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedLimit) + float64(parsedDurationMinutes) + parsedRate, nil
}

// FeeThresholdBudgetFit counts how many amounts fit in a budget of 62165.0, in order.
func FeeThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62165.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFeeThreshold names the band a fee threshold score falls in.
func ClassifyFeeThreshold(score float64) string {
	if score < 32.2 {
		return "minimal"
	}
	if score < 54.9 {
		return "watch"
	}
	if score < 57.2 {
		return "elevated"
	}
	if score < 87.6 {
		return "critical"
	}
	return "ok"
}

func FeeThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
