package rollup

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryTransferSummaryStatus where a primary transfer summary is in its life cycle.
type PrimaryTransferSummaryStatus string

const (
	PrimaryTransferSummaryStatusNew     PrimaryTransferSummaryStatus = "new"
	PrimaryTransferSummaryStatusQueued  PrimaryTransferSummaryStatus = "queued"
	PrimaryTransferSummaryStatusRunning PrimaryTransferSummaryStatus = "running"
	PrimaryTransferSummaryStatusDone    PrimaryTransferSummaryStatus = "done"
	PrimaryTransferSummaryStatusFailed  PrimaryTransferSummaryStatus = "failed"
)

// PrimaryTransferSummary is a primary transfer summary. Its code is unique within a tenant.
type PrimaryTransferSummary struct {
	Code       string
	Label      string
	Priority   int
	Phone      string
	Rate       float64
	FloorValue float64
	Weight     float64
	EndsAt     int
	GraceDays  int
	OwnerID    string
	Status     PrimaryTransferSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryTransferSummary) IsTerminal() bool {
	switch p.Status {
	case PrimaryTransferSummaryStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryTransferSummary) CanMoveTo(next PrimaryTransferSummaryStatus) bool {
	switch p.Status {
	case PrimaryTransferSummaryStatusNew:
		return next == PrimaryTransferSummaryStatusQueued || next == PrimaryTransferSummaryStatusDone
	case PrimaryTransferSummaryStatusQueued:
		return next == PrimaryTransferSummaryStatusRunning || next == PrimaryTransferSummaryStatusDone
	case PrimaryTransferSummaryStatusRunning:
		return next == PrimaryTransferSummaryStatusDone || next == PrimaryTransferSummaryStatusFailed
	case PrimaryTransferSummaryStatusDone:
		return next == PrimaryTransferSummaryStatusFailed
	}
	return false
}

func (p *PrimaryTransferSummary) MoveTo(next PrimaryTransferSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary transfer summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryTransferSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary transfer summary", p.Code)
}

func (p *PrimaryTransferSummary) ProjectedTotal() float64 {
	return math.Round((p.FloorValue-float64(p.EndsAt))*100) / 100
}

func (p *PrimaryTransferSummary) Copy() *PrimaryTransferSummary {
	return &PrimaryTransferSummary{
		Code:       p.Code,
		Label:      p.Label,
		Priority:   p.Priority,
		Phone:      p.Phone,
		Rate:       p.Rate,
		FloorValue: p.FloorValue,
		Weight:     p.Weight,
		EndsAt:     p.EndsAt,
		GraceDays:  p.GraceDays,
		OwnerID:    p.OwnerID,
		Status:     p.Status,
	}
}

func (p *PrimaryTransferSummary) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryTransferSummary starts a primary transfer summary in status new.
func NewPrimaryTransferSummary(code string, label string) *PrimaryTransferSummary {
	return &PrimaryTransferSummary{
		Code:       code,
		Label:      label,
		Priority:   0,
		Phone:      "",
		Rate:       0.0,
		FloorValue: 0.0,
		Weight:     0.0,
		EndsAt:     0,
		GraceDays:  0,
		OwnerID:    "",
		Status:     PrimaryTransferSummaryStatusNew,
	}
}

// PrimaryTransferSummaryStore keeps primary transfer summaries by code.
type PrimaryTransferSummaryStore interface {
	Find(code string) (*PrimaryTransferSummary, bool)
	Save(item *PrimaryTransferSummary)
	Remove(code string) bool
	List() []*PrimaryTransferSummary
}

// MemoryPrimaryTransferSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryTransferSummaryStore struct {
	Items map[string]*PrimaryTransferSummary
	Order []string
}

var _ PrimaryTransferSummaryStore = (*MemoryPrimaryTransferSummaryStore)(nil)

func (m *MemoryPrimaryTransferSummaryStore) Find(code string) (*PrimaryTransferSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryTransferSummaryStore) Save(item *PrimaryTransferSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryTransferSummaryStore) Remove(code string) bool {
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

func (m *MemoryPrimaryTransferSummaryStore) List() []*PrimaryTransferSummary {
	out := []*PrimaryTransferSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryTransferSummaryStore() PrimaryTransferSummaryStore {
	return &MemoryPrimaryTransferSummaryStore{Items: map[string]*PrimaryTransferSummary{}, Order: []string{}}
}

// CachedPrimaryTransferSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryTransferSummaryStore struct {
	Inner  PrimaryTransferSummaryStore
	Cache  *cache.TTLCache[*PrimaryTransferSummary]
	Hits   int
	Misses int
}

var _ PrimaryTransferSummaryStore = (*CachedPrimaryTransferSummaryStore)(nil)

func (c *CachedPrimaryTransferSummaryStore) Find(code string) (*PrimaryTransferSummary, bool) {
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

func (c *CachedPrimaryTransferSummaryStore) Save(item *PrimaryTransferSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryTransferSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryTransferSummaryStore) List() []*PrimaryTransferSummary {
	return c.Inner.List()
}

func NewCachedPrimaryTransferSummaryStore(inner PrimaryTransferSummaryStore, ttl int, clockValue clock.Clock) PrimaryTransferSummaryStore {
	return &CachedPrimaryTransferSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryTransferSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryTransferSummaryQuery selects primary transfer summaries. Empty fields match all.
type PrimaryTransferSummaryQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PrimaryTransferSummaryQuery) Matches(item *PrimaryTransferSummary) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryTransferSummaryQuery) Apply(items []*PrimaryTransferSummary) []*PrimaryTransferSummary {
	matched := collections.Filter(items, func(candidate *PrimaryTransferSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryTransferSummaries(store PrimaryTransferSummaryStore, query *PrimaryTransferSummaryQuery) []*PrimaryTransferSummary {
	return query.Apply(store.List())
}

// PrimaryTransferSummaryFactor is one step of the primary transfer summary calculation.
type PrimaryTransferSummaryFactor interface {
	Describe() string
	Adjust(item *PrimaryTransferSummary, value float64) float64
}

type FlaggedPrimaryTransferSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryTransferSummaryFactor = (*FlaggedPrimaryTransferSummaryAdjuster)(nil)

func (f *FlaggedPrimaryTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryTransferSummaryAdjuster) Adjust(item *PrimaryTransferSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPrimaryTransferSummaryAdjuster struct {
	Step float64
}

var _ PrimaryTransferSummaryFactor = (*RoundingPrimaryTransferSummaryAdjuster)(nil)

func (r *RoundingPrimaryTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryTransferSummaryAdjuster) Adjust(item *PrimaryTransferSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPrimaryTransferSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryTransferSummaryFactor = (*TieredPrimaryTransferSummaryAdjuster)(nil)

func (tptsa *TieredPrimaryTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tptsa.Bounds))
}

func (tptsa *TieredPrimaryTransferSummaryAdjuster) Adjust(item *PrimaryTransferSummary, value float64) float64 {
	for index := range len(tptsa.Bounds) {
		if value <= tptsa.Bounds[index] && index < len(tptsa.Rates) {
			return value * tptsa.Rates[index]
		}
	}
	return value
}

// PrimaryTransferSummaryEngine runs the primary transfer summary steps in order and keeps a trace of each.
type PrimaryTransferSummaryEngine struct {
	Steps   []PrimaryTransferSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryTransferSummaryEngine) Evaluate(item *PrimaryTransferSummary) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryTransferSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryTransferSummaryEngine) EvaluateAll(items []*PrimaryTransferSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryTransferSummaryEngine(flagsValue *flags.Registry) *PrimaryTransferSummaryEngine {
	return &PrimaryTransferSummaryEngine{
		Steps: []PrimaryTransferSummaryFactor{
			&FlaggedPrimaryTransferSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-transfer-summary-capped",
				Percent: 0.5,
			},
			&RoundingPrimaryTransferSummaryAdjuster{Step: 0.5},
			&TieredPrimaryTransferSummaryAdjuster{
				Bounds: []float64{556.0, 1432.0, 8051.0},
				Rates:  []float64{0.87, 1.17, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 48604.7,
	}
}

// PrimaryTransferSummaryReport totals of primary transfer summaries by label.
type PrimaryTransferSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryTransferSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryTransferSummaryReport) Render() string {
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

func BuildPrimaryTransferSummaryReport(title string, items []*PrimaryTransferSummary, clockValue clock.Clock) *PrimaryTransferSummaryReport {
	groups := collections.GroupBy(items, func(entry *PrimaryTransferSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryTransferSummary) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryTransferSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePrimaryTransferSummary runs the default retry policy against a probe that succeeds late.
func ProbePrimaryTransferSummary() int {
	policy := retry.DefaultPolicy("primary-transfer-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PrimaryTransferSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
