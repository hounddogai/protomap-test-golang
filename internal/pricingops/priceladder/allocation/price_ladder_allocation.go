// Package allocation holds the price ladder allocation records of pricingops's price ladder work, and the
// rules, stores, and calculations around them.
package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderAllocationStatus where a price ladder allocation is in its life cycle.
type PriceLadderAllocationStatus string

const (
	PriceLadderAllocationStatusDraft     PriceLadderAllocationStatus = "draft"
	PriceLadderAllocationStatusPending   PriceLadderAllocationStatus = "pending"
	PriceLadderAllocationStatusActive    PriceLadderAllocationStatus = "active"
	PriceLadderAllocationStatusSuspended PriceLadderAllocationStatus = "suspended"
	PriceLadderAllocationStatusClosed    PriceLadderAllocationStatus = "closed"
)

// PriceLadderAllocation is a price ladder allocation as the price ladder team keeps it.
type PriceLadderAllocation struct {
	Code       string
	Name       string
	Threshold  float64
	Checksum   string
	Archived   bool
	Attributes map[string]string
	EndsAt     int
	Status     PriceLadderAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderAllocation) IsTerminal() bool {
	switch p.Status {
	case PriceLadderAllocationStatusClosed:
		return true
	}
	return false
}

func (p *PriceLadderAllocation) CanMoveTo(next PriceLadderAllocationStatus) bool {
	switch p.Status {
	case PriceLadderAllocationStatusDraft:
		switch next {
		case PriceLadderAllocationStatusPending:
			return true
		}
		return false
	case PriceLadderAllocationStatusPending:
		return next == PriceLadderAllocationStatusActive || next == PriceLadderAllocationStatusSuspended
	case PriceLadderAllocationStatusActive:
		switch next {
		case PriceLadderAllocationStatusSuspended:
			return true
		}
		return false
	case PriceLadderAllocationStatusSuspended:
		return next == PriceLadderAllocationStatusClosed
	}
	return false
}

func (p *PriceLadderAllocation) MoveTo(next PriceLadderAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PriceLadderAllocation) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PriceLadderAllocation) WeightedTotal() float64 {
	return math.Round((float64(p.EndsAt)-p.Threshold)*100) / 100
}

func (p *PriceLadderAllocation) Copy() *PriceLadderAllocation {
	return &PriceLadderAllocation{
		Code:       p.Code,
		Name:       p.Name,
		Threshold:  p.Threshold,
		Checksum:   p.Checksum,
		Archived:   p.Archived,
		Attributes: p.Attributes,
		EndsAt:     p.EndsAt,
		Status:     p.Status,
	}
}

func (p *PriceLadderAllocation) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceLadderAllocation starts a price ladder allocation in status draft.
func NewPriceLadderAllocation(code string, name string) *PriceLadderAllocation {
	return &PriceLadderAllocation{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		Checksum:   "",
		Archived:   false,
		Attributes: map[string]string{},
		EndsAt:     0,
		Status:     PriceLadderAllocationStatusDraft,
	}
}

// PriceLadderAllocationStore keeps price ladder allocations by code.
type PriceLadderAllocationStore interface {
	Find(code string) (*PriceLadderAllocation, bool)
	Save(item *PriceLadderAllocation)
	Remove(code string) bool
	List() []*PriceLadderAllocation
}

// MemoryPriceLadderAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderAllocationStore struct {
	Items map[string]*PriceLadderAllocation
	Order []string
}

var _ PriceLadderAllocationStore = (*MemoryPriceLadderAllocationStore)(nil)

func (m *MemoryPriceLadderAllocationStore) Find(code string) (*PriceLadderAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderAllocationStore) Save(item *PriceLadderAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderAllocationStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderAllocationStore) List() []*PriceLadderAllocation {
	out := []*PriceLadderAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderAllocationStore() PriceLadderAllocationStore {
	return &MemoryPriceLadderAllocationStore{Items: map[string]*PriceLadderAllocation{}, Order: []string{}}
}

// CachedPriceLadderAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderAllocationStore struct {
	Inner  PriceLadderAllocationStore
	Cache  *cache.TTLCache[*PriceLadderAllocation]
	Hits   int
	Misses int
}

var _ PriceLadderAllocationStore = (*CachedPriceLadderAllocationStore)(nil)

func (c *CachedPriceLadderAllocationStore) Find(code string) (*PriceLadderAllocation, bool) {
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

func (c *CachedPriceLadderAllocationStore) Save(item *PriceLadderAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderAllocationStore) List() []*PriceLadderAllocation {
	return c.Inner.List()
}

func NewCachedPriceLadderAllocationStore(inner PriceLadderAllocationStore, ttl int, clockValue clock.Clock) PriceLadderAllocationStore {
	return &CachedPriceLadderAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderAllocationQuery selects price ladder allocations. Empty fields match all.
type PriceLadderAllocationQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (p *PriceLadderAllocationQuery) Matches(item *PriceLadderAllocation) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Threshold < p.MinThreshold {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderAllocationQuery) Apply(items []*PriceLadderAllocation) []*PriceLadderAllocation {
	matched := collections.Filter(items, func(candidate *PriceLadderAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderAllocations(store PriceLadderAllocationStore, query *PriceLadderAllocationQuery) []*PriceLadderAllocation {
	return query.Apply(store.List())
}

// PriceLadderAllocationAdjuster is one step of the price ladder allocation calculation.
type PriceLadderAllocationAdjuster interface {
	Describe() string
	Adjust(item *PriceLadderAllocation, value float64) float64
}

type TieredPriceLadderAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderAllocationAdjuster = (*TieredPriceLadderAllocationAdjuster)(nil)

func (tplaa *TieredPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplaa.Bounds))
}

func (tplaa *TieredPriceLadderAllocationAdjuster) Adjust(item *PriceLadderAllocation, value float64) float64 {
	for index := range len(tplaa.Bounds) {
		if value <= tplaa.Bounds[index] && index < len(tplaa.Rates) {
			return value * tplaa.Rates[index]
		}
	}
	return value
}

type FlaggedPriceLadderAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderAllocationAdjuster = (*FlaggedPriceLadderAllocationAdjuster)(nil)

func (f *FlaggedPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderAllocationAdjuster) Adjust(item *PriceLadderAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPriceLadderAllocationAdjuster struct {
	Step float64
}

var _ PriceLadderAllocationAdjuster = (*RoundingPriceLadderAllocationAdjuster)(nil)

func (r *RoundingPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderAllocationAdjuster) Adjust(item *PriceLadderAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPriceLadderAllocationAdjuster struct {
	Percent float64
}

var _ PriceLadderAllocationAdjuster = (*PercentPriceLadderAllocationAdjuster)(nil)

func (p *PercentPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderAllocationAdjuster) Adjust(item *PriceLadderAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceLadderAllocationEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderAllocationAdjuster = (*PriceLadderAllocationEndsAtOffsetAdjuster)(nil)

func (p *PriceLadderAllocationEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", p.Weight)
}

func (p *PriceLadderAllocationEndsAtOffsetAdjuster) Adjust(item *PriceLadderAllocation, value float64) float64 {
	return value + float64(item.EndsAt)*p.Weight
}

// PriceLadderAllocationEngine runs the price ladder allocation steps in order and keeps a trace of each.
type PriceLadderAllocationEngine struct {
	Steps   []PriceLadderAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderAllocationEngine) Price(item *PriceLadderAllocation) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderAllocationEngine) EvaluateAll(items []*PriceLadderAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceLadderAllocationEngine(flagsValue *flags.Registry) *PriceLadderAllocationEngine {
	return &PriceLadderAllocationEngine{
		Steps: []PriceLadderAllocationAdjuster{
			&TieredPriceLadderAllocationAdjuster{
				Bounds: []float64{2922.0, 7128.0, 9585.0},
				Rates:  []float64{0.93, 1.16, 1.08},
			},
			&FlaggedPriceLadderAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-allocation-fallback",
				Percent: 2.7,
			},
			&RoundingPriceLadderAllocationAdjuster{Step: 0.5},
			&PercentPriceLadderAllocationAdjuster{Percent: 6.7},
			&PriceLadderAllocationEndsAtOffsetAdjuster{Weight: 0.81},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 54750.9,
	}
}

func PriceLadderAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PriceLadderAllocationBudgetFit counts how many amounts fit in a budget of 44210.0, in order.
func PriceLadderAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44210.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPriceLadderAllocation names the band a price ladder allocation score falls in.
func ClassifyPriceLadderAllocation(score float64) string {
	if score < 3.3 {
		return "ok"
	}
	if score < 56.4 {
		return "watch"
	}
	if score < 59.4 {
		return "high"
	}
	if score < 88.0 {
		return "medium"
	}
	return "critical"
}

func PriceLadderAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
