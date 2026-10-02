package estimate

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalUpliftVarianceStatus where a regional uplift variance is in its life cycle.
type RegionalUpliftVarianceStatus string

const (
	RegionalUpliftVarianceStatusProposed  RegionalUpliftVarianceStatus = "proposed"
	RegionalUpliftVarianceStatusApproved  RegionalUpliftVarianceStatus = "approved"
	RegionalUpliftVarianceStatusRejected  RegionalUpliftVarianceStatus = "rejected"
	RegionalUpliftVarianceStatusWithdrawn RegionalUpliftVarianceStatus = "withdrawn"
)

// RegionalUpliftVariance is a regional uplift variance. Its code is unique within a tenant.
type RegionalUpliftVariance struct {
	Code       string
	Name       string
	Approved   bool
	Archived   bool
	FloorValue float64
	Cost       float64
	Status     RegionalUpliftVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalUpliftVariance) IsTerminal() bool {
	switch r.Status {
	case RegionalUpliftVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalUpliftVariance) CanMoveTo(next RegionalUpliftVarianceStatus) bool {
	switch r.Status {
	case RegionalUpliftVarianceStatusProposed:
		return next == RegionalUpliftVarianceStatusApproved
	case RegionalUpliftVarianceStatusApproved:
		return next == RegionalUpliftVarianceStatusRejected || next == RegionalUpliftVarianceStatusWithdrawn
	case RegionalUpliftVarianceStatusRejected:
		switch next {
		case RegionalUpliftVarianceStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalUpliftVariance) MoveTo(next RegionalUpliftVarianceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional uplift variance %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalUpliftVariance) Label() string {
	return fmt.Sprintf("%v %v", "regional uplift variance", r.Code)
}

func (r *RegionalUpliftVariance) AdjustedVolume() float64 {
	return math.Round(r.Cost*r.FloorValue*100) / 100
}

func (r *RegionalUpliftVariance) Copy() *RegionalUpliftVariance {
	return &RegionalUpliftVariance{
		Code:       r.Code,
		Name:       r.Name,
		Approved:   r.Approved,
		Archived:   r.Archived,
		FloorValue: r.FloorValue,
		Cost:       r.Cost,
		Status:     r.Status,
	}
}

func (r *RegionalUpliftVariance) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalUpliftVariance starts a regional uplift variance in status proposed.
func NewRegionalUpliftVariance(code string, name string) *RegionalUpliftVariance {
	return &RegionalUpliftVariance{
		Code:       code,
		Name:       name,
		Approved:   false,
		Archived:   false,
		FloorValue: 0.0,
		Cost:       0.0,
		Status:     RegionalUpliftVarianceStatusProposed,
	}
}

// RegionalUpliftVarianceStore keeps regional uplift variances by code.
type RegionalUpliftVarianceStore interface {
	Find(code string) (*RegionalUpliftVariance, bool)
	Save(item *RegionalUpliftVariance)
	Remove(code string) bool
	List() []*RegionalUpliftVariance
}

// MemoryRegionalUpliftVarianceStore keeps records in memory, in the order they were first saved.
type MemoryRegionalUpliftVarianceStore struct {
	Items map[string]*RegionalUpliftVariance
	Order []string
}

var _ RegionalUpliftVarianceStore = (*MemoryRegionalUpliftVarianceStore)(nil)

func (m *MemoryRegionalUpliftVarianceStore) Find(code string) (*RegionalUpliftVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalUpliftVarianceStore) Save(item *RegionalUpliftVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalUpliftVarianceStore) Remove(code string) bool {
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

func (m *MemoryRegionalUpliftVarianceStore) List() []*RegionalUpliftVariance {
	out := []*RegionalUpliftVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalUpliftVarianceStore() RegionalUpliftVarianceStore {
	return &MemoryRegionalUpliftVarianceStore{Items: map[string]*RegionalUpliftVariance{}, Order: []string{}}
}

// CachedRegionalUpliftVarianceStore serves reads from a short-lived cache in front of another store.
type CachedRegionalUpliftVarianceStore struct {
	Inner  RegionalUpliftVarianceStore
	Cache  *cache.TTLCache[*RegionalUpliftVariance]
	Hits   int
	Misses int
}

var _ RegionalUpliftVarianceStore = (*CachedRegionalUpliftVarianceStore)(nil)

func (c *CachedRegionalUpliftVarianceStore) Find(code string) (*RegionalUpliftVariance, bool) {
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

func (c *CachedRegionalUpliftVarianceStore) Save(item *RegionalUpliftVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalUpliftVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalUpliftVarianceStore) List() []*RegionalUpliftVariance {
	return c.Inner.List()
}

func NewCachedRegionalUpliftVarianceStore(inner RegionalUpliftVarianceStore, ttl int, clockValue clock.Clock) RegionalUpliftVarianceStore {
	return &CachedRegionalUpliftVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalUpliftVariance](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalUpliftVarianceQuery selects regional uplift variances. Empty fields match all.
type RegionalUpliftVarianceQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (r *RegionalUpliftVarianceQuery) Matches(item *RegionalUpliftVariance) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.FloorValue < r.MinFloorValue {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalUpliftVarianceQuery) Apply(items []*RegionalUpliftVariance) []*RegionalUpliftVariance {
	matched := collections.Filter(items, func(candidate *RegionalUpliftVariance) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalUpliftVariances(store RegionalUpliftVarianceStore, query *RegionalUpliftVarianceQuery) []*RegionalUpliftVariance {
	return query.Apply(store.List())
}

// RegionalUpliftVarianceStep is one step of the regional uplift variance calculation.
type RegionalUpliftVarianceStep interface {
	Describe() string
	Adjust(item *RegionalUpliftVariance, value float64) float64
}

type PercentRegionalUpliftVarianceAdjuster struct {
	Percent float64
}

var _ RegionalUpliftVarianceStep = (*PercentRegionalUpliftVarianceAdjuster)(nil)

func (p *PercentRegionalUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalUpliftVarianceAdjuster) Adjust(item *RegionalUpliftVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRegionalUpliftVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalUpliftVarianceStep = (*TieredRegionalUpliftVarianceAdjuster)(nil)

func (truva *TieredRegionalUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(truva.Bounds))
}

func (truva *TieredRegionalUpliftVarianceAdjuster) Adjust(item *RegionalUpliftVariance, value float64) float64 {
	for index := range len(truva.Bounds) {
		if value <= truva.Bounds[index] && index < len(truva.Rates) {
			return value * truva.Rates[index]
		}
	}
	return value
}

type RegionalUpliftVarianceCostOffsetAdjuster struct {
	Weight float64
}

var _ RegionalUpliftVarianceStep = (*RegionalUpliftVarianceCostOffsetAdjuster)(nil)

func (r *RegionalUpliftVarianceCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RegionalUpliftVarianceCostOffsetAdjuster) Adjust(item *RegionalUpliftVariance, value float64) float64 {
	return value + item.Cost*r.Weight
}

// RegionalUpliftVarianceEngine runs the regional uplift variance steps in order and keeps a trace of each.
type RegionalUpliftVarianceEngine struct {
	Steps   []RegionalUpliftVarianceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalUpliftVarianceEngine) Run(item *RegionalUpliftVariance) float64 {
	current := item.AdjustedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalUpliftVarianceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalUpliftVarianceEngine) EvaluateAll(items []*RegionalUpliftVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalUpliftVarianceEngine() *RegionalUpliftVarianceEngine {
	return &RegionalUpliftVarianceEngine{
		Steps: []RegionalUpliftVarianceStep{
			&PercentRegionalUpliftVarianceAdjuster{Percent: -9.5},
			&TieredRegionalUpliftVarianceAdjuster{
				Bounds: []float64{506.0, 980.0, 3816.0},
				Rates:  []float64{1.19, 1.08, 1.04},
			},
			&RegionalUpliftVarianceCostOffsetAdjuster{Weight: 1.58},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 22525.0,
	}
}

// ClassifyRegionalUpliftVariance names the band a regional uplift variance score falls in.
func ClassifyRegionalUpliftVariance(score float64) string {
	if score < 18.8 {
		return "critical"
	}
	if score < 26.9 {
		return "high"
	}
	return "ok"
}

func RegionalUpliftVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
