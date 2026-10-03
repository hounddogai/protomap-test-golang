// Package stockestimate holds the adaptive safety stock estimate records of replenishment's safety stock
// work, and the rules, stores, and calculations around them.
package stockestimate

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveSafetyStockEstimateStatus where a adaptive safety stock estimate is in its life cycle.
type AdaptiveSafetyStockEstimateStatus string

const (
	AdaptiveSafetyStockEstimateStatusIdle     AdaptiveSafetyStockEstimateStatus = "idle"
	AdaptiveSafetyStockEstimateStatusWarming  AdaptiveSafetyStockEstimateStatus = "warming"
	AdaptiveSafetyStockEstimateStatusReady    AdaptiveSafetyStockEstimateStatus = "ready"
	AdaptiveSafetyStockEstimateStatusDraining AdaptiveSafetyStockEstimateStatus = "draining"
	AdaptiveSafetyStockEstimateStatusStopped  AdaptiveSafetyStockEstimateStatus = "stopped"
)

// AdaptiveSafetyStockEstimate is a adaptive safety stock estimate. Its code is unique within a tenant.
type AdaptiveSafetyStockEstimate struct {
	Code      string
	Label     string
	Ratio     float64
	Margin    float64
	ShelfCode string
	Amount    float64
	Weight    float64
	Status    AdaptiveSafetyStockEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveSafetyStockEstimate) IsTerminal() bool {
	switch a.Status {
	case AdaptiveSafetyStockEstimateStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveSafetyStockEstimate) CanMoveTo(next AdaptiveSafetyStockEstimateStatus) bool {
	switch a.Status {
	case AdaptiveSafetyStockEstimateStatusIdle:
		return next == AdaptiveSafetyStockEstimateStatusWarming || next == AdaptiveSafetyStockEstimateStatusStopped
	case AdaptiveSafetyStockEstimateStatusWarming:
		return next == AdaptiveSafetyStockEstimateStatusDraining
	case AdaptiveSafetyStockEstimateStatusReady:
		switch next {
		case AdaptiveSafetyStockEstimateStatusDraining, AdaptiveSafetyStockEstimateStatusStopped:
			return true
		}
		return false
	case AdaptiveSafetyStockEstimateStatusDraining:
		switch next {
		case AdaptiveSafetyStockEstimateStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveSafetyStockEstimate) MoveTo(next AdaptiveSafetyStockEstimateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive safety stock estimate %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveSafetyStockEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AdaptiveSafetyStockEstimate) WeightedExposure() float64 {
	return math.Round((a.Ratio+a.Amount)*100) / 100
}

func (a *AdaptiveSafetyStockEstimate) Copy() *AdaptiveSafetyStockEstimate {
	return &AdaptiveSafetyStockEstimate{
		Code:      a.Code,
		Label:     a.Label,
		Ratio:     a.Ratio,
		Margin:    a.Margin,
		ShelfCode: a.ShelfCode,
		Amount:    a.Amount,
		Weight:    a.Weight,
		Status:    a.Status,
	}
}

func (a *AdaptiveSafetyStockEstimate) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveSafetyStockEstimate starts a adaptive safety stock estimate in status idle.
func NewAdaptiveSafetyStockEstimate(code string, label string) *AdaptiveSafetyStockEstimate {
	return &AdaptiveSafetyStockEstimate{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		Margin:    0.0,
		ShelfCode: "",
		Amount:    0.0,
		Weight:    0.0,
		Status:    AdaptiveSafetyStockEstimateStatusIdle,
	}
}

// AdaptiveSafetyStockEstimateRule is a rule a adaptive safety stock estimate must pass. Check returns its
// problems, or none.
type AdaptiveSafetyStockEstimateRule interface {
	Check(item *AdaptiveSafetyStockEstimate) []string
}

type AdaptiveSafetyStockEstimateWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveSafetyStockEstimateRule = (*AdaptiveSafetyStockEstimateWeightRangeRule)(nil)

func (a *AdaptiveSafetyStockEstimateWeightRangeRule) Check(item *AdaptiveSafetyStockEstimate) []string {
	value := item.Weight
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveSafetyStockEstimateCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveSafetyStockEstimateRule = (*AdaptiveSafetyStockEstimateCodePrefixRule)(nil)

func (a *AdaptiveSafetyStockEstimateCodePrefixRule) Check(item *AdaptiveSafetyStockEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveSafetyStockEstimateRatioRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveSafetyStockEstimateRule = (*AdaptiveSafetyStockEstimateRatioRangeRule)(nil)

func (a *AdaptiveSafetyStockEstimateRatioRangeRule) Check(item *AdaptiveSafetyStockEstimate) []string {
	value := item.Ratio
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveSafetyStockEstimateShelfCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveSafetyStockEstimateRule = (*AdaptiveSafetyStockEstimateShelfCodeLengthRule)(nil)

func (a *AdaptiveSafetyStockEstimateShelfCodeLengthRule) Check(item *AdaptiveSafetyStockEstimate) []string {
	size := len(item.ShelfCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveSafetyStockEstimateValidator runs every rule of a adaptive safety stock estimate.
type AdaptiveSafetyStockEstimateValidator struct {
	Rules []AdaptiveSafetyStockEstimateRule
}

func (a *AdaptiveSafetyStockEstimateValidator) Validate(item *AdaptiveSafetyStockEstimate) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveSafetyStockEstimateValidator) RequireValid(item *AdaptiveSafetyStockEstimate) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveSafetyStockEstimateValidator) ValidateAll(items []*AdaptiveSafetyStockEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveSafetyStockEstimateValidator() *AdaptiveSafetyStockEstimateValidator {
	return &AdaptiveSafetyStockEstimateValidator{
		Rules: []AdaptiveSafetyStockEstimateRule{
			&AdaptiveSafetyStockEstimateWeightRangeRule{Min: 4.0, Max: 4588.0},
			&AdaptiveSafetyStockEstimateCodePrefixRule{Prefix: "OPS"},
			&AdaptiveSafetyStockEstimateRatioRangeRule{Min: 5.6, Max: 1537.4},
			&AdaptiveSafetyStockEstimateShelfCodeLengthRule{MaxLength: 1000},
		},
	}
}

// AdaptiveSafetyStockEstimateStore keeps adaptive safety stock estimates by code.
type AdaptiveSafetyStockEstimateStore interface {
	Find(code string) (*AdaptiveSafetyStockEstimate, bool)
	Save(item *AdaptiveSafetyStockEstimate)
	Remove(code string) bool
	List() []*AdaptiveSafetyStockEstimate
}

// MemoryAdaptiveSafetyStockEstimateStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveSafetyStockEstimateStore struct {
	Items map[string]*AdaptiveSafetyStockEstimate
	Order []string
}

var _ AdaptiveSafetyStockEstimateStore = (*MemoryAdaptiveSafetyStockEstimateStore)(nil)

func (m *MemoryAdaptiveSafetyStockEstimateStore) Find(code string) (*AdaptiveSafetyStockEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveSafetyStockEstimateStore) Save(item *AdaptiveSafetyStockEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveSafetyStockEstimateStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveSafetyStockEstimateStore) List() []*AdaptiveSafetyStockEstimate {
	out := []*AdaptiveSafetyStockEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveSafetyStockEstimateStore() AdaptiveSafetyStockEstimateStore {
	return &MemoryAdaptiveSafetyStockEstimateStore{
		Items: map[string]*AdaptiveSafetyStockEstimate{},
		Order: []string{},
	}
}

// CachedAdaptiveSafetyStockEstimateStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveSafetyStockEstimateStore struct {
	Inner  AdaptiveSafetyStockEstimateStore
	Cache  *cache.TTLCache[*AdaptiveSafetyStockEstimate]
	Hits   int
	Misses int
}

var _ AdaptiveSafetyStockEstimateStore = (*CachedAdaptiveSafetyStockEstimateStore)(nil)

func (c *CachedAdaptiveSafetyStockEstimateStore) Find(code string) (*AdaptiveSafetyStockEstimate, bool) {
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

func (c *CachedAdaptiveSafetyStockEstimateStore) Save(item *AdaptiveSafetyStockEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveSafetyStockEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveSafetyStockEstimateStore) List() []*AdaptiveSafetyStockEstimate {
	return c.Inner.List()
}

func NewCachedAdaptiveSafetyStockEstimateStore(inner AdaptiveSafetyStockEstimateStore, ttl int, clockValue clock.Clock) AdaptiveSafetyStockEstimateStore {
	return &CachedAdaptiveSafetyStockEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveSafetyStockEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveSafetyStockEstimateQuery selects adaptive safety stock estimates. Empty fields match all.
type AdaptiveSafetyStockEstimateQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (a *AdaptiveSafetyStockEstimateQuery) Matches(item *AdaptiveSafetyStockEstimate) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Weight < a.MinWeight {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveSafetyStockEstimateQuery) Apply(items []*AdaptiveSafetyStockEstimate) []*AdaptiveSafetyStockEstimate {
	matched := collections.Filter(items, func(candidate *AdaptiveSafetyStockEstimate) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveSafetyStockEstimates(store AdaptiveSafetyStockEstimateStore, query *AdaptiveSafetyStockEstimateQuery) []*AdaptiveSafetyStockEstimate {
	return query.Apply(store.List())
}

// AdaptiveSafetyStockEstimateFactor is one step of the adaptive safety stock estimate calculation.
type AdaptiveSafetyStockEstimateFactor interface {
	Describe() string
	Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64
}

type LabelAdaptiveSafetyStockEstimateAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*LabelAdaptiveSafetyStockEstimateAdjuster)(nil)

func (l *LabelAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAdaptiveSafetyStockEstimateAdjuster struct {
	Cap float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*CapAdaptiveSafetyStockEstimateAdjuster)(nil)

func (c *CapAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAdaptiveSafetyStockEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*FlaggedAdaptiveSafetyStockEstimateAdjuster)(nil)

func (f *FlaggedAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAdaptiveSafetyStockEstimateAdjuster struct {
	Step float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*RoundingAdaptiveSafetyStockEstimateAdjuster)(nil)

func (r *RoundingAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAdaptiveSafetyStockEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*TieredAdaptiveSafetyStockEstimateAdjuster)(nil)

func (tassea *TieredAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tassea.Bounds))
}

func (tassea *TieredAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	for index := range len(tassea.Bounds) {
		if value <= tassea.Bounds[index] && index < len(tassea.Rates) {
			return value * tassea.Rates[index]
		}
	}
	return value
}

type MinimumAdaptiveSafetyStockEstimateAdjuster struct {
	Minimum float64
}

var _ AdaptiveSafetyStockEstimateFactor = (*MinimumAdaptiveSafetyStockEstimateAdjuster)(nil)

func (m *MinimumAdaptiveSafetyStockEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveSafetyStockEstimateAdjuster) Adjust(item *AdaptiveSafetyStockEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AdaptiveSafetyStockEstimateEngine runs the adaptive safety stock estimate steps in order and keeps a trace
// of each.
type AdaptiveSafetyStockEstimateEngine struct {
	Steps   []AdaptiveSafetyStockEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveSafetyStockEstimateEngine) Run(item *AdaptiveSafetyStockEstimate) float64 {
	current := item.WeightedExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveSafetyStockEstimateEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveSafetyStockEstimateEngine) EvaluateAll(items []*AdaptiveSafetyStockEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveSafetyStockEstimateEngine(flagsValue *flags.Registry) *AdaptiveSafetyStockEstimateEngine {
	return &AdaptiveSafetyStockEstimateEngine{
		Steps: []AdaptiveSafetyStockEstimateFactor{
			&LabelAdaptiveSafetyStockEstimateAdjuster{Factors: map[string]float64{"south": 1.32}},
			&CapAdaptiveSafetyStockEstimateAdjuster{Cap: 37190.0},
			&FlaggedAdaptiveSafetyStockEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-safety-stock-estimate-strict",
				Percent: -0.4,
			},
			&RoundingAdaptiveSafetyStockEstimateAdjuster{Step: 0.1},
			&TieredAdaptiveSafetyStockEstimateAdjuster{
				Bounds: []float64{4776.0, 6362.0},
				Rates:  []float64{0.97, 0.82},
			},
			&MinimumAdaptiveSafetyStockEstimateAdjuster{Minimum: 36.2},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 20846.9,
	}
}

// ClassifyAdaptiveSafetyStockEstimate names the band a adaptive safety stock estimate score falls in.
func ClassifyAdaptiveSafetyStockEstimate(score float64) string {
	if score < 45.6 {
		return "minimal"
	}
	if score < 57.3 {
		return "watch"
	}
	return "critical"
}

func AdaptiveSafetyStockEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAdaptiveSafetyStockEstimateCode puts a adaptive safety stock estimate code in its canonical ASSE-
// form.
func NormalizeAdaptiveSafetyStockEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ASSE-") {
		return clean
	}
	return fmt.Sprintf("ASSE-%v", strings.ReplaceAll(clean, " ", "-"))
}
