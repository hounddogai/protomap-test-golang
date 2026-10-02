package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortClaimStatus where a cohort claim is in its life cycle.
type CohortClaimStatus string

const (
	CohortClaimStatusNew     CohortClaimStatus = "new"
	CohortClaimStatusQueued  CohortClaimStatus = "queued"
	CohortClaimStatusRunning CohortClaimStatus = "running"
	CohortClaimStatusDone    CohortClaimStatus = "done"
	CohortClaimStatusFailed  CohortClaimStatus = "failed"
)

// CohortClaim is a cohort claim. Its code is unique within a tenant.
type CohortClaim struct {
	Code        string
	Label       string
	Brand       string
	Aisle       string
	Capacity    int
	Notes       string
	Active      bool
	ExternalRef string
	Status      CohortClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortClaim) IsTerminal() bool {
	switch c.Status {
	case CohortClaimStatusFailed:
		return true
	}
	return false
}

func (c *CohortClaim) CanMoveTo(next CohortClaimStatus) bool {
	switch c.Status {
	case CohortClaimStatusNew:
		return next == CohortClaimStatusQueued
	case CohortClaimStatusQueued:
		switch next {
		case CohortClaimStatusDone:
			return true
		}
		return false
	case CohortClaimStatusRunning:
		return next == CohortClaimStatusFailed
	case CohortClaimStatusDone:
		switch next {
		case CohortClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CohortClaim) MoveTo(next CohortClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortClaim) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CohortClaim) MeasuredValue() float64 {
	return float64(c.Capacity)
}

func (c *CohortClaim) Copy() *CohortClaim {
	return &CohortClaim{
		Code:        c.Code,
		Label:       c.Label,
		Brand:       c.Brand,
		Aisle:       c.Aisle,
		Capacity:    c.Capacity,
		Notes:       c.Notes,
		Active:      c.Active,
		ExternalRef: c.ExternalRef,
		Status:      c.Status,
	}
}

func (c *CohortClaim) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortClaim starts a cohort claim in status new.
func NewCohortClaim(code string, label string) *CohortClaim {
	return &CohortClaim{
		Code:        code,
		Label:       label,
		Brand:       "",
		Aisle:       "",
		Capacity:    0,
		Notes:       "",
		Active:      false,
		ExternalRef: "",
		Status:      CohortClaimStatusNew,
	}
}

// CohortClaimStore keeps cohort claims by code.
type CohortClaimStore interface {
	Find(code string) (*CohortClaim, bool)
	Save(item *CohortClaim)
	Remove(code string) bool
	List() []*CohortClaim
}

// MemoryCohortClaimStore keeps records in memory, in the order they were first saved.
type MemoryCohortClaimStore struct {
	Items map[string]*CohortClaim
	Order []string
}

var _ CohortClaimStore = (*MemoryCohortClaimStore)(nil)

func (m *MemoryCohortClaimStore) Find(code string) (*CohortClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortClaimStore) Save(item *CohortClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortClaimStore) Remove(code string) bool {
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

func (m *MemoryCohortClaimStore) List() []*CohortClaim {
	out := []*CohortClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortClaimStore() CohortClaimStore {
	return &MemoryCohortClaimStore{Items: map[string]*CohortClaim{}, Order: []string{}}
}

// CachedCohortClaimStore serves reads from a short-lived cache in front of another store.
type CachedCohortClaimStore struct {
	Inner  CohortClaimStore
	Cache  *cache.TTLCache[*CohortClaim]
	Hits   int
	Misses int
}

var _ CohortClaimStore = (*CachedCohortClaimStore)(nil)

func (c *CachedCohortClaimStore) Find(code string) (*CohortClaim, bool) {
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

func (c *CachedCohortClaimStore) Save(item *CohortClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortClaimStore) List() []*CohortClaim {
	return c.Inner.List()
}

func NewCachedCohortClaimStore(inner CohortClaimStore, ttl int, clockValue clock.Clock) CohortClaimStore {
	return &CachedCohortClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortClaimQuery selects cohort claims. Empty fields match all.
type CohortClaimQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CohortClaimQuery) Matches(item *CohortClaim) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortClaimQuery) Apply(items []*CohortClaim) []*CohortClaim {
	matched := collections.Filter(items, func(candidate *CohortClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortClaims(store CohortClaimStore, query *CohortClaimQuery) []*CohortClaim {
	return query.Apply(store.List())
}

// CohortClaimFactor is one step of the cohort claim calculation.
type CohortClaimFactor interface {
	Describe() string
	Adjust(item *CohortClaim, value float64) float64
}

type PercentCohortClaimAdjuster struct {
	Percent float64
}

var _ CohortClaimFactor = (*PercentCohortClaimAdjuster)(nil)

func (p *PercentCohortClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelCohortClaimAdjuster struct {
	Factors map[string]float64
}

var _ CohortClaimFactor = (*LabelCohortClaimAdjuster)(nil)

func (l *LabelCohortClaimAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCohortClaimAdjuster struct {
	Cap float64
}

var _ CohortClaimFactor = (*CapCohortClaimAdjuster)(nil)

func (c *CapCohortClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCohortClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortClaimFactor = (*TieredCohortClaimAdjuster)(nil)

func (tcca *TieredCohortClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

type FlaggedCohortClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortClaimFactor = (*FlaggedCohortClaimAdjuster)(nil)

func (f *FlaggedCohortClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCohortClaimAdjuster struct {
	Minimum float64
}

var _ CohortClaimFactor = (*MinimumCohortClaimAdjuster)(nil)

func (m *MinimumCohortClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortClaimAdjuster) Adjust(item *CohortClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CohortClaimEngine runs the cohort claim steps in order and keeps a trace of each.
type CohortClaimEngine struct {
	Steps   []CohortClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortClaimEngine) Evaluate(item *CohortClaim) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortClaimEngine) EvaluateAll(items []*CohortClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCohortClaimEngine(flagsValue *flags.Registry) *CohortClaimEngine {
	return &CohortClaimEngine{
		Steps: []CohortClaimFactor{
			&PercentCohortClaimAdjuster{Percent: -3.7},
			&LabelCohortClaimAdjuster{
				Factors: map[string]float64{"central": 1.26, "retail": 1.37, "east": 1.14},
			},
			&CapCohortClaimAdjuster{Cap: 38654.0},
			&TieredCohortClaimAdjuster{Bounds: []float64{1678.0, 2398.0}, Rates: []float64{0.82, 0.9}},
			&FlaggedCohortClaimAdjuster{Flags: flagsValue, Flag: "cohort-claim-fallback", Percent: 0.4},
			&MinimumCohortClaimAdjuster{Minimum: 11.5},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 23516.7,
	}
}

// CohortClaimReport totals of cohort claims by label.
type CohortClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortClaimReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortClaimReport(title string, items []*CohortClaim, clockValue clock.Clock) *CohortClaimReport {
	groups := collections.GroupBy(items, func(entry *CohortClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortClaim) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CohortClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeCohortClaim runs the default retry policy against a probe that succeeds late.
func ProbeCohortClaim() int {
	policy := retry.DefaultPolicy("cohort-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
