package budget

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

// PrimaryPickupSlotSegmentStatus where a primary pickup slot segment is in its life cycle.
type PrimaryPickupSlotSegmentStatus string

const (
	PrimaryPickupSlotSegmentStatusOpen     PrimaryPickupSlotSegmentStatus = "open"
	PrimaryPickupSlotSegmentStatusInReview PrimaryPickupSlotSegmentStatus = "in_review"
	PrimaryPickupSlotSegmentStatusResolved PrimaryPickupSlotSegmentStatus = "resolved"
	PrimaryPickupSlotSegmentStatusReopened PrimaryPickupSlotSegmentStatus = "reopened"
	PrimaryPickupSlotSegmentStatusArchived PrimaryPickupSlotSegmentStatus = "archived"
)

// PrimaryPickupSlotSegment is a primary pickup slot segment. Its code is unique within a tenant.
type PrimaryPickupSlotSegment struct {
	Code     string
	Label    string
	Limit    int
	Discount float64
	Cost     float64
	Status   PrimaryPickupSlotSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPickupSlotSegment) IsTerminal() bool {
	switch p.Status {
	case PrimaryPickupSlotSegmentStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryPickupSlotSegment) CanMoveTo(next PrimaryPickupSlotSegmentStatus) bool {
	switch p.Status {
	case PrimaryPickupSlotSegmentStatusOpen:
		return next == PrimaryPickupSlotSegmentStatusInReview || next == PrimaryPickupSlotSegmentStatusReopened
	case PrimaryPickupSlotSegmentStatusInReview:
		switch next {
		case PrimaryPickupSlotSegmentStatusResolved, PrimaryPickupSlotSegmentStatusReopened:
			return true
		}
		return false
	case PrimaryPickupSlotSegmentStatusResolved:
		switch next {
		case PrimaryPickupSlotSegmentStatusReopened, PrimaryPickupSlotSegmentStatusArchived:
			return true
		}
		return false
	case PrimaryPickupSlotSegmentStatusReopened:
		switch next {
		case PrimaryPickupSlotSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryPickupSlotSegment) MoveTo(next PrimaryPickupSlotSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary pickup slot segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryPickupSlotSegment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PrimaryPickupSlotSegment) EffectiveTotal() float64 {
	return math.Round(p.Discount*float64(p.Limit)*100) / 100
}

func (p *PrimaryPickupSlotSegment) Copy() *PrimaryPickupSlotSegment {
	return &PrimaryPickupSlotSegment{
		Code:     p.Code,
		Label:    p.Label,
		Limit:    p.Limit,
		Discount: p.Discount,
		Cost:     p.Cost,
		Status:   p.Status,
	}
}

func (p *PrimaryPickupSlotSegment) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryPickupSlotSegment starts a primary pickup slot segment in status open.
func NewPrimaryPickupSlotSegment(code string, label string) *PrimaryPickupSlotSegment {
	return &PrimaryPickupSlotSegment{
		Code:     code,
		Label:    label,
		Limit:    0,
		Discount: 0.0,
		Cost:     0.0,
		Status:   PrimaryPickupSlotSegmentStatusOpen,
	}
}

// PrimaryPickupSlotSegmentStore keeps primary pickup slot segments by code.
type PrimaryPickupSlotSegmentStore interface {
	Find(code string) (*PrimaryPickupSlotSegment, bool)
	Save(item *PrimaryPickupSlotSegment)
	Remove(code string) bool
	List() []*PrimaryPickupSlotSegment
}

// MemoryPrimaryPickupSlotSegmentStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPickupSlotSegmentStore struct {
	Items map[string]*PrimaryPickupSlotSegment
	Order []string
}

var _ PrimaryPickupSlotSegmentStore = (*MemoryPrimaryPickupSlotSegmentStore)(nil)

func (m *MemoryPrimaryPickupSlotSegmentStore) Find(code string) (*PrimaryPickupSlotSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPickupSlotSegmentStore) Save(item *PrimaryPickupSlotSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPickupSlotSegmentStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPickupSlotSegmentStore) List() []*PrimaryPickupSlotSegment {
	out := []*PrimaryPickupSlotSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPickupSlotSegmentStore() PrimaryPickupSlotSegmentStore {
	return &MemoryPrimaryPickupSlotSegmentStore{
		Items: map[string]*PrimaryPickupSlotSegment{},
		Order: []string{},
	}
}

// CachedPrimaryPickupSlotSegmentStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPickupSlotSegmentStore struct {
	Inner  PrimaryPickupSlotSegmentStore
	Cache  *cache.TTLCache[*PrimaryPickupSlotSegment]
	Hits   int
	Misses int
}

var _ PrimaryPickupSlotSegmentStore = (*CachedPrimaryPickupSlotSegmentStore)(nil)

func (c *CachedPrimaryPickupSlotSegmentStore) Find(code string) (*PrimaryPickupSlotSegment, bool) {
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

func (c *CachedPrimaryPickupSlotSegmentStore) Save(item *PrimaryPickupSlotSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPickupSlotSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPickupSlotSegmentStore) List() []*PrimaryPickupSlotSegment {
	return c.Inner.List()
}

func NewCachedPrimaryPickupSlotSegmentStore(inner PrimaryPickupSlotSegmentStore, ttl int, clockValue clock.Clock) PrimaryPickupSlotSegmentStore {
	return &CachedPrimaryPickupSlotSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPickupSlotSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPickupSlotSegmentQuery selects primary pickup slot segments. Empty fields match all.
type PrimaryPickupSlotSegmentQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (p *PrimaryPickupSlotSegmentQuery) Matches(item *PrimaryPickupSlotSegment) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Limit < p.MinLimit {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPickupSlotSegmentQuery) Apply(items []*PrimaryPickupSlotSegment) []*PrimaryPickupSlotSegment {
	matched := collections.Filter(items, func(candidate *PrimaryPickupSlotSegment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPickupSlotSegments(store PrimaryPickupSlotSegmentStore, query *PrimaryPickupSlotSegmentQuery) []*PrimaryPickupSlotSegment {
	return query.Apply(store.List())
}

// PrimaryPickupSlotSegmentAdjuster is one step of the primary pickup slot segment calculation.
type PrimaryPickupSlotSegmentAdjuster interface {
	Describe() string
	Adjust(item *PrimaryPickupSlotSegment, value float64) float64
}

type MinimumPrimaryPickupSlotSegmentAdjuster struct {
	Minimum float64
}

var _ PrimaryPickupSlotSegmentAdjuster = (*MinimumPrimaryPickupSlotSegmentAdjuster)(nil)

func (m *MinimumPrimaryPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryPickupSlotSegmentAdjuster) Adjust(item *PrimaryPickupSlotSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPrimaryPickupSlotSegmentAdjuster struct {
	Percent float64
}

var _ PrimaryPickupSlotSegmentAdjuster = (*PercentPrimaryPickupSlotSegmentAdjuster)(nil)

func (p *PercentPrimaryPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPickupSlotSegmentAdjuster) Adjust(item *PrimaryPickupSlotSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPrimaryPickupSlotSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryPickupSlotSegmentAdjuster = (*TieredPrimaryPickupSlotSegmentAdjuster)(nil)

func (tppssa *TieredPrimaryPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppssa.Bounds))
}

func (tppssa *TieredPrimaryPickupSlotSegmentAdjuster) Adjust(item *PrimaryPickupSlotSegment, value float64) float64 {
	for index := range len(tppssa.Bounds) {
		if value <= tppssa.Bounds[index] && index < len(tppssa.Rates) {
			return value * tppssa.Rates[index]
		}
	}
	return value
}

type RoundingPrimaryPickupSlotSegmentAdjuster struct {
	Step float64
}

var _ PrimaryPickupSlotSegmentAdjuster = (*RoundingPrimaryPickupSlotSegmentAdjuster)(nil)

func (r *RoundingPrimaryPickupSlotSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryPickupSlotSegmentAdjuster) Adjust(item *PrimaryPickupSlotSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PrimaryPickupSlotSegmentEngine runs the primary pickup slot segment steps in order and keeps a trace of
// each.
type PrimaryPickupSlotSegmentEngine struct {
	Steps   []PrimaryPickupSlotSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPickupSlotSegmentEngine) Compute(item *PrimaryPickupSlotSegment) float64 {
	current := item.EffectiveTotal()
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

func (p *PrimaryPickupSlotSegmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPickupSlotSegmentEngine) EvaluateAll(items []*PrimaryPickupSlotSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryPickupSlotSegmentEngine() *PrimaryPickupSlotSegmentEngine {
	return &PrimaryPickupSlotSegmentEngine{
		Steps: []PrimaryPickupSlotSegmentAdjuster{
			&MinimumPrimaryPickupSlotSegmentAdjuster{Minimum: 20.3},
			&PercentPrimaryPickupSlotSegmentAdjuster{Percent: -22.9},
			&TieredPrimaryPickupSlotSegmentAdjuster{
				Bounds: []float64{5183.0, 8796.0},
				Rates:  []float64{1.16, 1.07},
			},
			&RoundingPrimaryPickupSlotSegmentAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 23105.9,
	}
}

// PrimaryPickupSlotSegmentReport totals of primary pickup slot segments by label.
type PrimaryPickupSlotSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryPickupSlotSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryPickupSlotSegmentReport) Render() string {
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

func BuildPrimaryPickupSlotSegmentReport(title string, items []*PrimaryPickupSlotSegment, clockValue clock.Clock) *PrimaryPickupSlotSegmentReport {
	groups := collections.GroupBy(items, func(entry *PrimaryPickupSlotSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryPickupSlotSegment) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryPickupSlotSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryPickupSlotSegmentBudgetFit counts how many amounts fit in a budget of 9880.0, in order.
func PrimaryPickupSlotSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9880.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePrimaryPickupSlotSegmentCode puts a primary pickup slot segment code in its canonical PPSS- form.
func NormalizePrimaryPickupSlotSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPSS-") {
		return clean
	}
	return fmt.Sprintf("PPSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPrimaryPickupSlotSegment names the band a primary pickup slot segment score falls in.
func ClassifyPrimaryPickupSlotSegment(score float64) string {
	if score < 22.8 {
		return "elevated"
	}
	if score < 32.2 {
		return "ok"
	}
	if score < 54.6 {
		return "minimal"
	}
	if score < 74.4 {
		return "low"
	}
	return "watch"
}
