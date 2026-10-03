package review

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

// AllocationEstimateStatus where a allocation estimate is in its life cycle.
type AllocationEstimateStatus string

const (
	AllocationEstimateStatusDraft     AllocationEstimateStatus = "draft"
	AllocationEstimateStatusPending   AllocationEstimateStatus = "pending"
	AllocationEstimateStatusActive    AllocationEstimateStatus = "active"
	AllocationEstimateStatusSuspended AllocationEstimateStatus = "suspended"
	AllocationEstimateStatusClosed    AllocationEstimateStatus = "closed"
)

// AllocationEstimate is a allocation estimate. Its code is unique within a tenant.
type AllocationEstimate struct {
	Code       string
	Label      string
	Aisle      string
	Region     string
	Notes      string
	WindowDays int
	Sequence   int
	Brand      string
	Status     AllocationEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationEstimate) IsTerminal() bool {
	switch a.Status {
	case AllocationEstimateStatusClosed:
		return true
	}
	return false
}

func (a *AllocationEstimate) CanMoveTo(next AllocationEstimateStatus) bool {
	switch a.Status {
	case AllocationEstimateStatusDraft:
		return next == AllocationEstimateStatusSuspended
	case AllocationEstimateStatusPending:
		return next == AllocationEstimateStatusClosed
	case AllocationEstimateStatusActive:
		return next == AllocationEstimateStatusSuspended || next == AllocationEstimateStatusClosed
	case AllocationEstimateStatusSuspended:
		return next == AllocationEstimateStatusClosed
	}
	return false
}

func (a *AllocationEstimate) MoveTo(next AllocationEstimateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation estimate %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AllocationEstimate) EffectiveExposure() float64 {
	return math.Round((float64(a.WindowDays)+float64(a.Sequence))*100) / 100
}

func (a *AllocationEstimate) Copy() *AllocationEstimate {
	return &AllocationEstimate{
		Code:       a.Code,
		Label:      a.Label,
		Aisle:      a.Aisle,
		Region:     a.Region,
		Notes:      a.Notes,
		WindowDays: a.WindowDays,
		Sequence:   a.Sequence,
		Brand:      a.Brand,
		Status:     a.Status,
	}
}

func (a *AllocationEstimate) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAllocationEstimate starts a allocation estimate in status draft.
func NewAllocationEstimate(code string, label string) *AllocationEstimate {
	return &AllocationEstimate{
		Code:       code,
		Label:      label,
		Aisle:      "",
		Region:     "",
		Notes:      "",
		WindowDays: 0,
		Sequence:   0,
		Brand:      "",
		Status:     AllocationEstimateStatusDraft,
	}
}

// AllocationEstimateStore keeps allocation estimates by code.
type AllocationEstimateStore interface {
	Find(code string) (*AllocationEstimate, bool)
	Save(item *AllocationEstimate)
	Remove(code string) bool
	List() []*AllocationEstimate
}

// MemoryAllocationEstimateStore keeps records in memory, in the order they were first saved.
type MemoryAllocationEstimateStore struct {
	Items map[string]*AllocationEstimate
	Order []string
}

var _ AllocationEstimateStore = (*MemoryAllocationEstimateStore)(nil)

func (m *MemoryAllocationEstimateStore) Find(code string) (*AllocationEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationEstimateStore) Save(item *AllocationEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationEstimateStore) Remove(code string) bool {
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

func (m *MemoryAllocationEstimateStore) List() []*AllocationEstimate {
	out := []*AllocationEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationEstimateStore() AllocationEstimateStore {
	return &MemoryAllocationEstimateStore{Items: map[string]*AllocationEstimate{}, Order: []string{}}
}

// CachedAllocationEstimateStore serves reads from a short-lived cache in front of another store.
type CachedAllocationEstimateStore struct {
	Inner  AllocationEstimateStore
	Cache  *cache.TTLCache[*AllocationEstimate]
	Hits   int
	Misses int
}

var _ AllocationEstimateStore = (*CachedAllocationEstimateStore)(nil)

func (c *CachedAllocationEstimateStore) Find(code string) (*AllocationEstimate, bool) {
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

func (c *CachedAllocationEstimateStore) Save(item *AllocationEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationEstimateStore) List() []*AllocationEstimate {
	return c.Inner.List()
}

func NewCachedAllocationEstimateStore(inner AllocationEstimateStore, ttl int, clockValue clock.Clock) AllocationEstimateStore {
	return &CachedAllocationEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationEstimateQuery selects allocation estimates. Empty fields match all.
type AllocationEstimateQuery struct {
	Region      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AllocationEstimateQuery) Matches(item *AllocationEstimate) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.Sequence < a.MinSequence {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationEstimateQuery) Apply(items []*AllocationEstimate) []*AllocationEstimate {
	matched := collections.Filter(items, func(candidate *AllocationEstimate) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationEstimates(store AllocationEstimateStore, query *AllocationEstimateQuery) []*AllocationEstimate {
	return query.Apply(store.List())
}

// AllocationEstimateStep is one step of the allocation estimate calculation.
type AllocationEstimateStep interface {
	Describe() string
	Adjust(item *AllocationEstimate, value float64) float64
}

type CapAllocationEstimateAdjuster struct {
	Cap float64
}

var _ AllocationEstimateStep = (*CapAllocationEstimateAdjuster)(nil)

func (c *CapAllocationEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAllocationEstimateAdjuster struct {
	Percent float64
}

var _ AllocationEstimateStep = (*PercentAllocationEstimateAdjuster)(nil)

func (p *PercentAllocationEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAllocationEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationEstimateStep = (*TieredAllocationEstimateAdjuster)(nil)

func (taea *TieredAllocationEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taea.Bounds))
}

func (taea *TieredAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	for index := range len(taea.Bounds) {
		if value <= taea.Bounds[index] && index < len(taea.Rates) {
			return value * taea.Rates[index]
		}
	}
	return value
}

type MinimumAllocationEstimateAdjuster struct {
	Minimum float64
}

var _ AllocationEstimateStep = (*MinimumAllocationEstimateAdjuster)(nil)

func (m *MinimumAllocationEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAllocationEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationEstimateStep = (*FlaggedAllocationEstimateAdjuster)(nil)

func (f *FlaggedAllocationEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionAllocationEstimateAdjuster struct {
	Factors map[string]float64
}

var _ AllocationEstimateStep = (*RegionAllocationEstimateAdjuster)(nil)

func (r *RegionAllocationEstimateAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAllocationEstimateAdjuster) Adjust(item *AllocationEstimate, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationEstimateEngine runs the allocation estimate steps in order and keeps a trace of each.
type AllocationEstimateEngine struct {
	Steps   []AllocationEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationEstimateEngine) Price(item *AllocationEstimate) float64 {
	current := item.EffectiveExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationEstimateEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationEstimateEngine) EvaluateAll(items []*AllocationEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationEstimateEngine(flagsValue *flags.Registry) *AllocationEstimateEngine {
	return &AllocationEstimateEngine{
		Steps: []AllocationEstimateStep{
			&CapAllocationEstimateAdjuster{Cap: 33615.0},
			&PercentAllocationEstimateAdjuster{Percent: -19.5},
			&TieredAllocationEstimateAdjuster{Bounds: []float64{8546.0, 8591.0}, Rates: []float64{1.12, 0.97}},
			&MinimumAllocationEstimateAdjuster{Minimum: 43.8},
			&FlaggedAllocationEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-estimate-weighted",
				Percent: -8.3,
			},
			&RegionAllocationEstimateAdjuster{Factors: map[string]float64{"online": 0.96, "retail": 0.76}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 26021.6,
	}
}

// AllocationEstimateReport totals of allocation estimates by region.
type AllocationEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationEstimateReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationEstimateReport(title string, items []*AllocationEstimate, clockValue clock.Clock) *AllocationEstimateReport {
	groups := collections.GroupBy(items, func(entry *AllocationEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AllocationEstimate) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AllocationEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AllocationEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeAllocationEstimate runs the default retry policy against a probe that succeeds late.
func ProbeAllocationEstimate() int {
	policy := retry.DefaultPolicy("allocation-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
