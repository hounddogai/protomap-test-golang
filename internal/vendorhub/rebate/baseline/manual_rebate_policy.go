package baseline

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

// ManualRebatePolicyStore keeps manual rebate policies by code.
type ManualRebatePolicyStore interface {
	Find(code string) (*ManualRebatePolicy, bool)
	Save(item *ManualRebatePolicy)
	Remove(code string) bool
	List() []*ManualRebatePolicy
}

// MemoryManualRebatePolicyStore keeps records in memory, in the order they were first saved.
type MemoryManualRebatePolicyStore struct {
	Items map[string]*ManualRebatePolicy
	Order []string
}

var _ ManualRebatePolicyStore = (*MemoryManualRebatePolicyStore)(nil)

func (m *MemoryManualRebatePolicyStore) Find(code string) (*ManualRebatePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualRebatePolicyStore) Save(item *ManualRebatePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualRebatePolicyStore) Remove(code string) bool {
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

func (m *MemoryManualRebatePolicyStore) List() []*ManualRebatePolicy {
	out := []*ManualRebatePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualRebatePolicyStore() ManualRebatePolicyStore {
	return &MemoryManualRebatePolicyStore{Items: map[string]*ManualRebatePolicy{}, Order: []string{}}
}

// CachedManualRebatePolicyStore serves reads from a short-lived cache in front of another store.
type CachedManualRebatePolicyStore struct {
	Inner  ManualRebatePolicyStore
	Cache  *cache.TTLCache[*ManualRebatePolicy]
	Hits   int
	Misses int
}

var _ ManualRebatePolicyStore = (*CachedManualRebatePolicyStore)(nil)

func (c *CachedManualRebatePolicyStore) Find(code string) (*ManualRebatePolicy, bool) {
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

func (c *CachedManualRebatePolicyStore) Save(item *ManualRebatePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualRebatePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualRebatePolicyStore) List() []*ManualRebatePolicy {
	return c.Inner.List()
}

func NewCachedManualRebatePolicyStore(inner ManualRebatePolicyStore, ttl int, clockValue clock.Clock) ManualRebatePolicyStore {
	return &CachedManualRebatePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualRebatePolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualRebatePolicyQuery selects manual rebate policies. Empty fields match all.
type ManualRebatePolicyQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (m *ManualRebatePolicyQuery) Matches(item *ManualRebatePolicy) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.Retries < m.MinRetries {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualRebatePolicyQuery) Apply(items []*ManualRebatePolicy) []*ManualRebatePolicy {
	matched := collections.Filter(items, func(candidate *ManualRebatePolicy) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualRebatePolicies(store ManualRebatePolicyStore, query *ManualRebatePolicyQuery) []*ManualRebatePolicy {
	return query.Apply(store.List())
}

// ManualRebatePolicyStep is one step of the manual rebate policy calculation.
type ManualRebatePolicyStep interface {
	Describe() string
	Adjust(item *ManualRebatePolicy, value float64) float64
}

type MinimumManualRebatePolicyAdjuster struct {
	Minimum float64
}

var _ ManualRebatePolicyStep = (*MinimumManualRebatePolicyAdjuster)(nil)

func (m *MinimumManualRebatePolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualRebatePolicyAdjuster) Adjust(item *ManualRebatePolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentManualRebatePolicyAdjuster struct {
	Percent float64
}

var _ ManualRebatePolicyStep = (*PercentManualRebatePolicyAdjuster)(nil)

func (p *PercentManualRebatePolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualRebatePolicyAdjuster) Adjust(item *ManualRebatePolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredManualRebatePolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualRebatePolicyStep = (*TieredManualRebatePolicyAdjuster)(nil)

func (tmrpa *TieredManualRebatePolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmrpa.Bounds))
}

func (tmrpa *TieredManualRebatePolicyAdjuster) Adjust(item *ManualRebatePolicy, value float64) float64 {
	for index := range len(tmrpa.Bounds) {
		if value <= tmrpa.Bounds[index] && index < len(tmrpa.Rates) {
			return value * tmrpa.Rates[index]
		}
	}
	return value
}

type ManualRebatePolicyFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ManualRebatePolicyStep = (*ManualRebatePolicyFloorValueOffsetAdjuster)(nil)

func (m *ManualRebatePolicyFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", m.Weight)
}

func (m *ManualRebatePolicyFloorValueOffsetAdjuster) Adjust(item *ManualRebatePolicy, value float64) float64 {
	return value + item.FloorValue*m.Weight
}

// ManualRebatePolicyEngine runs the manual rebate policy steps in order and keeps a trace of each.
type ManualRebatePolicyEngine struct {
	Steps   []ManualRebatePolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualRebatePolicyEngine) Evaluate(item *ManualRebatePolicy) float64 {
	current := item.AdjustedValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualRebatePolicyEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualRebatePolicyEngine) EvaluateAll(items []*ManualRebatePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualRebatePolicyEngine() *ManualRebatePolicyEngine {
	return &ManualRebatePolicyEngine{
		Steps: []ManualRebatePolicyStep{
			&MinimumManualRebatePolicyAdjuster{Minimum: 26.5},
			&PercentManualRebatePolicyAdjuster{Percent: 3.2},
			&TieredManualRebatePolicyAdjuster{
				Bounds: []float64{1849.0, 2414.0, 2512.0, 3035.0},
				Rates:  []float64{0.9, 0.9, 1.11, 1.04},
			},
			&ManualRebatePolicyFloorValueOffsetAdjuster{Weight: 0.9},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 62475.8,
	}
}

// ManualRebatePolicyReport totals of manual rebate policies by title.
type ManualRebatePolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualRebatePolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualRebatePolicyReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualRebatePolicyReport(title string, items []*ManualRebatePolicy, clockValue clock.Clock) *ManualRebatePolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ManualRebatePolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeManualRebatePolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ManualRebatePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeManualRebatePolicy runs the default retry policy against a probe that succeeds late.
func ProbeManualRebatePolicy() int {
	policy := retry.DefaultPolicy("manual-rebate-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeManualRebatePolicyCode puts a manual rebate policy code in its canonical MRP- form.
func NormalizeManualRebatePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MRP-") {
		return clean
	}
	return fmt.Sprintf("MRP-%v", strings.ReplaceAll(clean, " ", "-"))
}
