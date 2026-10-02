package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanBundleStatus where a promo plan bundle is in its life cycle.
type PromoPlanBundleStatus string

const (
	PromoPlanBundleStatusDraft     PromoPlanBundleStatus = "draft"
	PromoPlanBundleStatusPending   PromoPlanBundleStatus = "pending"
	PromoPlanBundleStatusActive    PromoPlanBundleStatus = "active"
	PromoPlanBundleStatusSuspended PromoPlanBundleStatus = "suspended"
	PromoPlanBundleStatusClosed    PromoPlanBundleStatus = "closed"
)

// PromoPlanBundle is a promo plan bundle as the promo plan team keeps it.
type PromoPlanBundle struct {
	Code       string
	Label      string
	PackSize   int
	MarginRate float64
	Pinned     bool
	Brand      string
	UnitPrice  float64
	Currency   string
	Ratio      float64
	Status     PromoPlanBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanBundle) IsTerminal() bool {
	switch p.Status {
	case PromoPlanBundleStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanBundle) CanMoveTo(next PromoPlanBundleStatus) bool {
	switch p.Status {
	case PromoPlanBundleStatusDraft:
		return next == PromoPlanBundleStatusActive || next == PromoPlanBundleStatusClosed
	case PromoPlanBundleStatusPending:
		return next == PromoPlanBundleStatusSuspended || next == PromoPlanBundleStatusClosed
	case PromoPlanBundleStatusActive:
		return next == PromoPlanBundleStatusSuspended || next == PromoPlanBundleStatusClosed
	case PromoPlanBundleStatusSuspended:
		return next == PromoPlanBundleStatusClosed
	}
	return false
}

func (p *PromoPlanBundle) MoveTo(next PromoPlanBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan bundle", p.Code)
}

func (p *PromoPlanBundle) ProjectedVolume() float64 {
	return math.Round(p.MarginRate*float64(p.PackSize)*100) / 100
}

func (p *PromoPlanBundle) Copy() *PromoPlanBundle {
	return &PromoPlanBundle{
		Code:       p.Code,
		Label:      p.Label,
		PackSize:   p.PackSize,
		MarginRate: p.MarginRate,
		Pinned:     p.Pinned,
		Brand:      p.Brand,
		UnitPrice:  p.UnitPrice,
		Currency:   p.Currency,
		Ratio:      p.Ratio,
		Status:     p.Status,
	}
}

func (p *PromoPlanBundle) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPromoPlanBundle starts a promo plan bundle in status draft.
func NewPromoPlanBundle(code string, label string) *PromoPlanBundle {
	return &PromoPlanBundle{
		Code:       code,
		Label:      label,
		PackSize:   0,
		MarginRate: 0.0,
		Pinned:     false,
		Brand:      "",
		UnitPrice:  0.0,
		Currency:   "",
		Ratio:      0.0,
		Status:     PromoPlanBundleStatusDraft,
	}
}

// PromoPlanBundleRule is a rule a promo plan bundle must pass. Check returns its problems, or none.
type PromoPlanBundleRule interface {
	Check(item *PromoPlanBundle) []string
}

type PromoPlanBundleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanBundleRule = (*PromoPlanBundleUnitPriceRangeRule)(nil)

func (p *PromoPlanBundleUnitPriceRangeRule) Check(item *PromoPlanBundle) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanBundleRequiredBrandRule struct {
	Message string
}

var _ PromoPlanBundleRule = (*PromoPlanBundleRequiredBrandRule)(nil)

func (p *PromoPlanBundleRequiredBrandRule) Check(item *PromoPlanBundle) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanBundleBrandLengthRule struct {
	MaxLength int
}

var _ PromoPlanBundleRule = (*PromoPlanBundleBrandLengthRule)(nil)

func (p *PromoPlanBundleBrandLengthRule) Check(item *PromoPlanBundle) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanBundleRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanBundleRule = (*PromoPlanBundleRatioRangeRule)(nil)

func (p *PromoPlanBundleRatioRangeRule) Check(item *PromoPlanBundle) []string {
	value := item.Ratio
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanBundleCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanBundleRule = (*PromoPlanBundleCodeLengthRule)(nil)

func (p *PromoPlanBundleCodeLengthRule) Check(item *PromoPlanBundle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanBundleValidator runs every rule of a promo plan bundle.
type PromoPlanBundleValidator struct {
	Rules []PromoPlanBundleRule
}

func (p *PromoPlanBundleValidator) Validate(item *PromoPlanBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanBundleValidator) RequireValid(item *PromoPlanBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanBundleValidator) ValidateAll(items []*PromoPlanBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanBundleValidator() *PromoPlanBundleValidator {
	return &PromoPlanBundleValidator{
		Rules: []PromoPlanBundleRule{
			&PromoPlanBundleUnitPriceRangeRule{Min: 6.5, Max: 603.3},
			&PromoPlanBundleRequiredBrandRule{Message: "promo plan bundle needs a value"},
			&PromoPlanBundleBrandLengthRule{MaxLength: 32},
			&PromoPlanBundleRatioRangeRule{Min: 2.0, Max: 4015.4},
			&PromoPlanBundleCodeLengthRule{MaxLength: 64},
		},
	}
}

// PromoPlanBundleStore keeps promo plan bundles by code.
type PromoPlanBundleStore interface {
	Find(code string) (*PromoPlanBundle, bool)
	Save(item *PromoPlanBundle)
	Remove(code string) bool
	List() []*PromoPlanBundle
}

// MemoryPromoPlanBundleStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanBundleStore struct {
	Items map[string]*PromoPlanBundle
	Order []string
}

var _ PromoPlanBundleStore = (*MemoryPromoPlanBundleStore)(nil)

func (m *MemoryPromoPlanBundleStore) Find(code string) (*PromoPlanBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanBundleStore) Save(item *PromoPlanBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanBundleStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanBundleStore) List() []*PromoPlanBundle {
	out := []*PromoPlanBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanBundleStore() PromoPlanBundleStore {
	return &MemoryPromoPlanBundleStore{Items: map[string]*PromoPlanBundle{}, Order: []string{}}
}

// CachedPromoPlanBundleStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanBundleStore struct {
	Inner  PromoPlanBundleStore
	Cache  *cache.TTLCache[*PromoPlanBundle]
	Hits   int
	Misses int
}

var _ PromoPlanBundleStore = (*CachedPromoPlanBundleStore)(nil)

func (c *CachedPromoPlanBundleStore) Find(code string) (*PromoPlanBundle, bool) {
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

func (c *CachedPromoPlanBundleStore) Save(item *PromoPlanBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanBundleStore) List() []*PromoPlanBundle {
	return c.Inner.List()
}

func NewCachedPromoPlanBundleStore(inner PromoPlanBundleStore, ttl int, clockValue clock.Clock) PromoPlanBundleStore {
	return &CachedPromoPlanBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanBundleQuery selects promo plan bundles. Empty fields match all.
type PromoPlanBundleQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PromoPlanBundleQuery) Matches(item *PromoPlanBundle) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanBundleQuery) Apply(items []*PromoPlanBundle) []*PromoPlanBundle {
	matched := collections.Filter(items, func(candidate *PromoPlanBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanBundles(store PromoPlanBundleStore, query *PromoPlanBundleQuery) []*PromoPlanBundle {
	return query.Apply(store.List())
}

// PromoPlanBundleAdjuster is one step of the promo plan bundle calculation.
type PromoPlanBundleAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanBundle, value float64) float64
}

type PercentPromoPlanBundleAdjuster struct {
	Percent float64
}

var _ PromoPlanBundleAdjuster = (*PercentPromoPlanBundleAdjuster)(nil)

func (p *PercentPromoPlanBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanBundleAdjuster) Adjust(item *PromoPlanBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelPromoPlanBundleAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanBundleAdjuster = (*LabelPromoPlanBundleAdjuster)(nil)

func (l *LabelPromoPlanBundleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPromoPlanBundleAdjuster) Adjust(item *PromoPlanBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPromoPlanBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanBundleAdjuster = (*TieredPromoPlanBundleAdjuster)(nil)

func (tppba *TieredPromoPlanBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppba.Bounds))
}

func (tppba *TieredPromoPlanBundleAdjuster) Adjust(item *PromoPlanBundle, value float64) float64 {
	for index := range len(tppba.Bounds) {
		if value <= tppba.Bounds[index] && index < len(tppba.Rates) {
			return value * tppba.Rates[index]
		}
	}
	return value
}

// PromoPlanBundleEngine runs the promo plan bundle steps in order and keeps a trace of each.
type PromoPlanBundleEngine struct {
	Steps   []PromoPlanBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanBundleEngine) Compute(item *PromoPlanBundle) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanBundleEngine) EvaluateAll(items []*PromoPlanBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPromoPlanBundleEngine() *PromoPlanBundleEngine {
	return &PromoPlanBundleEngine{
		Steps: []PromoPlanBundleAdjuster{
			&PercentPromoPlanBundleAdjuster{Percent: 17.2},
			&LabelPromoPlanBundleAdjuster{
				Factors: map[string]float64{"north": 1.38, "west": 1.19, "central": 0.81},
			},
			&TieredPromoPlanBundleAdjuster{
				Bounds: []float64{4957.0, 6334.0, 8670.0},
				Rates:  []float64{1.02, 1.14, 1.0},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 9018.9,
	}
}

// PromoPlanBundleReport totals of promo plan bundles by label.
type PromoPlanBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanBundleReport(title string, items []*PromoPlanBundle, clockValue clock.Clock) *PromoPlanBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &PromoPlanBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PromoPlanBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePromoPlanBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
