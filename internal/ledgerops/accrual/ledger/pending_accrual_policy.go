package ledger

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

// PendingAccrualPolicyStore keeps pending accrual policies by code.
type PendingAccrualPolicyStore interface {
	Find(code string) (*PendingAccrualPolicy, bool)
	Save(item *PendingAccrualPolicy)
	Remove(code string) bool
	List() []*PendingAccrualPolicy
}

// MemoryPendingAccrualPolicyStore keeps records in memory, in the order they were first saved.
type MemoryPendingAccrualPolicyStore struct {
	Items map[string]*PendingAccrualPolicy
	Order []string
}

var _ PendingAccrualPolicyStore = (*MemoryPendingAccrualPolicyStore)(nil)

func (m *MemoryPendingAccrualPolicyStore) Find(code string) (*PendingAccrualPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingAccrualPolicyStore) Save(item *PendingAccrualPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingAccrualPolicyStore) Remove(code string) bool {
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

func (m *MemoryPendingAccrualPolicyStore) List() []*PendingAccrualPolicy {
	out := []*PendingAccrualPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingAccrualPolicyStore() PendingAccrualPolicyStore {
	return &MemoryPendingAccrualPolicyStore{Items: map[string]*PendingAccrualPolicy{}, Order: []string{}}
}

// CachedPendingAccrualPolicyStore serves reads from a short-lived cache in front of another store.
type CachedPendingAccrualPolicyStore struct {
	Inner  PendingAccrualPolicyStore
	Cache  *cache.TTLCache[*PendingAccrualPolicy]
	Hits   int
	Misses int
}

var _ PendingAccrualPolicyStore = (*CachedPendingAccrualPolicyStore)(nil)

func (c *CachedPendingAccrualPolicyStore) Find(code string) (*PendingAccrualPolicy, bool) {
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

func (c *CachedPendingAccrualPolicyStore) Save(item *PendingAccrualPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingAccrualPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingAccrualPolicyStore) List() []*PendingAccrualPolicy {
	return c.Inner.List()
}

func NewCachedPendingAccrualPolicyStore(inner PendingAccrualPolicyStore, ttl int, clockValue clock.Clock) PendingAccrualPolicyStore {
	return &CachedPendingAccrualPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingAccrualPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingAccrualPolicyQuery selects pending accrual policies. Empty fields match all.
type PendingAccrualPolicyQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PendingAccrualPolicyQuery) Matches(item *PendingAccrualPolicy) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingAccrualPolicyQuery) Apply(items []*PendingAccrualPolicy) []*PendingAccrualPolicy {
	matched := collections.Filter(items, func(candidate *PendingAccrualPolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingAccrualPolicies(store PendingAccrualPolicyStore, query *PendingAccrualPolicyQuery) []*PendingAccrualPolicy {
	return query.Apply(store.List())
}

// PendingAccrualPolicyStep is one step of the pending accrual policy calculation.
type PendingAccrualPolicyStep interface {
	Describe() string
	Adjust(item *PendingAccrualPolicy, value float64) float64
}

type RoundingPendingAccrualPolicyAdjuster struct {
	Step float64
}

var _ PendingAccrualPolicyStep = (*RoundingPendingAccrualPolicyAdjuster)(nil)

func (r *RoundingPendingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingAccrualPolicyAdjuster) Adjust(item *PendingAccrualPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPendingAccrualPolicyAdjuster struct {
	Cap float64
}

var _ PendingAccrualPolicyStep = (*CapPendingAccrualPolicyAdjuster)(nil)

func (c *CapPendingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingAccrualPolicyAdjuster) Adjust(item *PendingAccrualPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type LabelPendingAccrualPolicyAdjuster struct {
	Factors map[string]float64
}

var _ PendingAccrualPolicyStep = (*LabelPendingAccrualPolicyAdjuster)(nil)

func (l *LabelPendingAccrualPolicyAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingAccrualPolicyAdjuster) Adjust(item *PendingAccrualPolicy, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PendingAccrualPolicyRatioOffsetAdjuster struct {
	Weight float64
}

var _ PendingAccrualPolicyStep = (*PendingAccrualPolicyRatioOffsetAdjuster)(nil)

func (p *PendingAccrualPolicyRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", p.Weight)
}

func (p *PendingAccrualPolicyRatioOffsetAdjuster) Adjust(item *PendingAccrualPolicy, value float64) float64 {
	return value + item.Ratio*p.Weight
}

type MinimumPendingAccrualPolicyAdjuster struct {
	Minimum float64
}

var _ PendingAccrualPolicyStep = (*MinimumPendingAccrualPolicyAdjuster)(nil)

func (m *MinimumPendingAccrualPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingAccrualPolicyAdjuster) Adjust(item *PendingAccrualPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingAccrualPolicyEngine runs the pending accrual policy steps in order and keeps a trace of each.
type PendingAccrualPolicyEngine struct {
	Steps   []PendingAccrualPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingAccrualPolicyEngine) Compute(item *PendingAccrualPolicy) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingAccrualPolicyEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingAccrualPolicyEngine) EvaluateAll(items []*PendingAccrualPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingAccrualPolicyEngine() *PendingAccrualPolicyEngine {
	return &PendingAccrualPolicyEngine{
		Steps: []PendingAccrualPolicyStep{
			&RoundingPendingAccrualPolicyAdjuster{Step: 1.0},
			&CapPendingAccrualPolicyAdjuster{Cap: 2269.0},
			&LabelPendingAccrualPolicyAdjuster{Factors: map[string]float64{"west": 0.91, "online": 0.85}},
			&PendingAccrualPolicyRatioOffsetAdjuster{Weight: 1.14},
			&MinimumPendingAccrualPolicyAdjuster{Minimum: 24.7},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 93184.6,
	}
}

// PendingAccrualPolicyReport totals of pending accrual policies by label.
type PendingAccrualPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingAccrualPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingAccrualPolicyReport) Render() string {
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

func BuildPendingAccrualPolicyReport(title string, items []*PendingAccrualPolicy, clockValue clock.Clock) *PendingAccrualPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PendingAccrualPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePendingAccrualPolicy runs the default retry policy against a probe that succeeds late.
func ProbePendingAccrualPolicy() int {
	policy := retry.DefaultPolicy("pending-accrual-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PendingAccrualPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingAccrualPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyPendingAccrualPolicy names the band a pending accrual policy score falls in.
func ClassifyPendingAccrualPolicy(score float64) string {
	if score < 19.1 {
		return "minimal"
	}
	if score < 23.5 {
		return "elevated"
	}
	if score < 49.9 {
		return "critical"
	}
	if score < 72.4 {
		return "low"
	}
	return "watch"
}
