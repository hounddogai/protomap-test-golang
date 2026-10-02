// Package score holds the promo plan score records of pricingops's promo plan work, and the rules, stores,
// and calculations around them.
package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanScoreStatus where a promo plan score is in its life cycle.
type PromoPlanScoreStatus string

const (
	PromoPlanScoreStatusCreated   PromoPlanScoreStatus = "created"
	PromoPlanScoreStatusValidated PromoPlanScoreStatus = "validated"
	PromoPlanScoreStatusPublished PromoPlanScoreStatus = "published"
	PromoPlanScoreStatusRetired   PromoPlanScoreStatus = "retired"
)

// PromoPlanScore is one promo plan score, with what the planners need to act on it.
type PromoPlanScore struct {
	Code       string
	Label      string
	Notes      string
	Ceiling    float64
	PromoCode  string
	Brand      string
	BasketSize int
	Status     PromoPlanScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanScore) IsTerminal() bool {
	switch p.Status {
	case PromoPlanScoreStatusRetired:
		return true
	}
	return false
}

func (p *PromoPlanScore) CanMoveTo(next PromoPlanScoreStatus) bool {
	switch p.Status {
	case PromoPlanScoreStatusCreated:
		return next == PromoPlanScoreStatusPublished
	case PromoPlanScoreStatusValidated:
		return next == PromoPlanScoreStatusPublished || next == PromoPlanScoreStatusRetired
	case PromoPlanScoreStatusPublished:
		return next == PromoPlanScoreStatusRetired
	}
	return false
}

func (p *PromoPlanScore) MoveTo(next PromoPlanScoreStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan score %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan score", p.Code)
}

func (p *PromoPlanScore) EffectiveLoad() float64 {
	return math.Round((float64(p.BasketSize)-p.Ceiling)*100) / 100
}

func (p *PromoPlanScore) Copy() *PromoPlanScore {
	return &PromoPlanScore{
		Code:       p.Code,
		Label:      p.Label,
		Notes:      p.Notes,
		Ceiling:    p.Ceiling,
		PromoCode:  p.PromoCode,
		Brand:      p.Brand,
		BasketSize: p.BasketSize,
		Status:     p.Status,
	}
}

func (p *PromoPlanScore) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPromoPlanScore starts a promo plan score in status created.
func NewPromoPlanScore(code string, label string) *PromoPlanScore {
	return &PromoPlanScore{
		Code:       code,
		Label:      label,
		Notes:      "",
		Ceiling:    0.0,
		PromoCode:  "",
		Brand:      "",
		BasketSize: 0,
		Status:     PromoPlanScoreStatusCreated,
	}
}

// PromoPlanScoreStore keeps promo plan scores by code.
type PromoPlanScoreStore interface {
	Find(code string) (*PromoPlanScore, bool)
	Save(item *PromoPlanScore)
	Remove(code string) bool
	List() []*PromoPlanScore
}

// MemoryPromoPlanScoreStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanScoreStore struct {
	Items map[string]*PromoPlanScore
	Order []string
}

var _ PromoPlanScoreStore = (*MemoryPromoPlanScoreStore)(nil)

func (m *MemoryPromoPlanScoreStore) Find(code string) (*PromoPlanScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanScoreStore) Save(item *PromoPlanScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanScoreStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanScoreStore) List() []*PromoPlanScore {
	out := []*PromoPlanScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanScoreStore() PromoPlanScoreStore {
	return &MemoryPromoPlanScoreStore{Items: map[string]*PromoPlanScore{}, Order: []string{}}
}

// CachedPromoPlanScoreStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanScoreStore struct {
	Inner  PromoPlanScoreStore
	Cache  *cache.TTLCache[*PromoPlanScore]
	Hits   int
	Misses int
}

var _ PromoPlanScoreStore = (*CachedPromoPlanScoreStore)(nil)

func (c *CachedPromoPlanScoreStore) Find(code string) (*PromoPlanScore, bool) {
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

func (c *CachedPromoPlanScoreStore) Save(item *PromoPlanScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanScoreStore) List() []*PromoPlanScore {
	return c.Inner.List()
}

func NewCachedPromoPlanScoreStore(inner PromoPlanScoreStore, ttl int, clockValue clock.Clock) PromoPlanScoreStore {
	return &CachedPromoPlanScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanScoreQuery selects promo plan scores. Empty fields match all.
type PromoPlanScoreQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PromoPlanScoreQuery) Matches(item *PromoPlanScore) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanScoreQuery) Apply(items []*PromoPlanScore) []*PromoPlanScore {
	matched := collections.Filter(items, func(candidate *PromoPlanScore) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanScores(store PromoPlanScoreStore, query *PromoPlanScoreQuery) []*PromoPlanScore {
	return query.Apply(store.List())
}

// PromoPlanScoreAdjuster is one step of the promo plan score calculation.
type PromoPlanScoreAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanScore, value float64) float64
}

type RoundingPromoPlanScoreAdjuster struct {
	Step float64
}

var _ PromoPlanScoreAdjuster = (*RoundingPromoPlanScoreAdjuster)(nil)

func (r *RoundingPromoPlanScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanScoreAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PromoPlanScoreBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanScoreAdjuster = (*PromoPlanScoreBasketSizeOffsetAdjuster)(nil)

func (p *PromoPlanScoreBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", p.Weight)
}

func (p *PromoPlanScoreBasketSizeOffsetAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	return value + float64(item.BasketSize)*p.Weight
}

type LabelPromoPlanScoreAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanScoreAdjuster = (*LabelPromoPlanScoreAdjuster)(nil)

func (l *LabelPromoPlanScoreAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPromoPlanScoreAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPromoPlanScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanScoreAdjuster = (*FlaggedPromoPlanScoreAdjuster)(nil)

func (f *FlaggedPromoPlanScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanScoreAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPromoPlanScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanScoreAdjuster = (*TieredPromoPlanScoreAdjuster)(nil)

func (tppsa *TieredPromoPlanScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppsa.Bounds))
}

func (tppsa *TieredPromoPlanScoreAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	for index := range len(tppsa.Bounds) {
		if value <= tppsa.Bounds[index] && index < len(tppsa.Rates) {
			return value * tppsa.Rates[index]
		}
	}
	return value
}

type CapPromoPlanScoreAdjuster struct {
	Cap float64
}

var _ PromoPlanScoreAdjuster = (*CapPromoPlanScoreAdjuster)(nil)

func (c *CapPromoPlanScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPromoPlanScoreAdjuster) Adjust(item *PromoPlanScore, value float64) float64 {
	return min(value, c.Cap)
}

// PromoPlanScoreEngine runs the promo plan score steps in order and keeps a trace of each.
type PromoPlanScoreEngine struct {
	Steps   []PromoPlanScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanScoreEngine) Evaluate(item *PromoPlanScore) float64 {
	current := item.EffectiveLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanScoreEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanScoreEngine) EvaluateAll(items []*PromoPlanScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPromoPlanScoreEngine(flagsValue *flags.Registry) *PromoPlanScoreEngine {
	return &PromoPlanScoreEngine{
		Steps: []PromoPlanScoreAdjuster{
			&RoundingPromoPlanScoreAdjuster{Step: 1.0},
			&PromoPlanScoreBasketSizeOffsetAdjuster{Weight: 0.47},
			&LabelPromoPlanScoreAdjuster{Factors: map[string]float64{"south": 1.29, "online": 1.26}},
			&FlaggedPromoPlanScoreAdjuster{Flags: flagsValue, Flag: "promo-plan-score-batched", Percent: -0.4},
			&TieredPromoPlanScoreAdjuster{Bounds: []float64{8466.0, 9473.0}, Rates: []float64{1.07, 0.83}},
			&CapPromoPlanScoreAdjuster{Cap: 44569.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 40286.3,
	}
}

// PromoPlanScoreReport totals of promo plan scores by label.
type PromoPlanScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanScoreReport) Render() string {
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

func BuildPromoPlanScoreReport(title string, items []*PromoPlanScore, clockValue clock.Clock) *PromoPlanScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &PromoPlanScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanScoreBudgetFit counts how many amounts fit in a budget of 65640.0, in order.
func PromoPlanScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65640.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePromoPlanScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PromoPlanScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
