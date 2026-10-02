// Package milestone holds the regional attribution milestone records of insights's attribution work, and the
// rules, stores, and calculations around them.
package milestone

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

// RegionalAttributionMilestoneStatus where a regional attribution milestone is in its life cycle.
type RegionalAttributionMilestoneStatus string

const (
	RegionalAttributionMilestoneStatusIdle     RegionalAttributionMilestoneStatus = "idle"
	RegionalAttributionMilestoneStatusWarming  RegionalAttributionMilestoneStatus = "warming"
	RegionalAttributionMilestoneStatusReady    RegionalAttributionMilestoneStatus = "ready"
	RegionalAttributionMilestoneStatusDraining RegionalAttributionMilestoneStatus = "draining"
	RegionalAttributionMilestoneStatusStopped  RegionalAttributionMilestoneStatus = "stopped"
)

// RegionalAttributionMilestone is a regional attribution milestone as the attribution team keeps it.
type RegionalAttributionMilestone struct {
	Code         string
	Label        string
	Brand        string
	ReorderPoint int
	SKU          string
	TaxCode      string
	Status       RegionalAttributionMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalAttributionMilestone) IsTerminal() bool {
	switch r.Status {
	case RegionalAttributionMilestoneStatusStopped:
		return true
	}
	return false
}

func (r *RegionalAttributionMilestone) CanMoveTo(next RegionalAttributionMilestoneStatus) bool {
	switch r.Status {
	case RegionalAttributionMilestoneStatusIdle:
		switch next {
		case RegionalAttributionMilestoneStatusDraining:
			return true
		}
		return false
	case RegionalAttributionMilestoneStatusWarming:
		switch next {
		case RegionalAttributionMilestoneStatusReady, RegionalAttributionMilestoneStatusDraining:
			return true
		}
		return false
	case RegionalAttributionMilestoneStatusReady:
		return next == RegionalAttributionMilestoneStatusDraining || next == RegionalAttributionMilestoneStatusStopped
	case RegionalAttributionMilestoneStatusDraining:
		switch next {
		case RegionalAttributionMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalAttributionMilestone) MoveTo(next RegionalAttributionMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional attribution milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalAttributionMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RegionalAttributionMilestone) MeasuredValue() float64 {
	return float64(r.ReorderPoint)
}

func (r *RegionalAttributionMilestone) Copy() *RegionalAttributionMilestone {
	return &RegionalAttributionMilestone{
		Code:         r.Code,
		Label:        r.Label,
		Brand:        r.Brand,
		ReorderPoint: r.ReorderPoint,
		SKU:          r.SKU,
		TaxCode:      r.TaxCode,
		Status:       r.Status,
	}
}

func (r *RegionalAttributionMilestone) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalAttributionMilestone starts a regional attribution milestone in status idle.
func NewRegionalAttributionMilestone(code string, label string) *RegionalAttributionMilestone {
	return &RegionalAttributionMilestone{
		Code:         code,
		Label:        label,
		Brand:        "",
		ReorderPoint: 0,
		SKU:          "",
		TaxCode:      "",
		Status:       RegionalAttributionMilestoneStatusIdle,
	}
}

// RegionalAttributionMilestoneStore keeps regional attribution milestones by code.
type RegionalAttributionMilestoneStore interface {
	Find(code string) (*RegionalAttributionMilestone, bool)
	Save(item *RegionalAttributionMilestone)
	Remove(code string) bool
	List() []*RegionalAttributionMilestone
}

// MemoryRegionalAttributionMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRegionalAttributionMilestoneStore struct {
	Items map[string]*RegionalAttributionMilestone
	Order []string
}

var _ RegionalAttributionMilestoneStore = (*MemoryRegionalAttributionMilestoneStore)(nil)

func (m *MemoryRegionalAttributionMilestoneStore) Find(code string) (*RegionalAttributionMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalAttributionMilestoneStore) Save(item *RegionalAttributionMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalAttributionMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRegionalAttributionMilestoneStore) List() []*RegionalAttributionMilestone {
	out := []*RegionalAttributionMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalAttributionMilestoneStore() RegionalAttributionMilestoneStore {
	return &MemoryRegionalAttributionMilestoneStore{
		Items: map[string]*RegionalAttributionMilestone{},
		Order: []string{},
	}
}

// CachedRegionalAttributionMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRegionalAttributionMilestoneStore struct {
	Inner  RegionalAttributionMilestoneStore
	Cache  *cache.TTLCache[*RegionalAttributionMilestone]
	Hits   int
	Misses int
}

var _ RegionalAttributionMilestoneStore = (*CachedRegionalAttributionMilestoneStore)(nil)

func (c *CachedRegionalAttributionMilestoneStore) Find(code string) (*RegionalAttributionMilestone, bool) {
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

func (c *CachedRegionalAttributionMilestoneStore) Save(item *RegionalAttributionMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalAttributionMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalAttributionMilestoneStore) List() []*RegionalAttributionMilestone {
	return c.Inner.List()
}

func NewCachedRegionalAttributionMilestoneStore(inner RegionalAttributionMilestoneStore, ttl int, clockValue clock.Clock) RegionalAttributionMilestoneStore {
	return &CachedRegionalAttributionMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalAttributionMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalAttributionMilestoneQuery selects regional attribution milestones. Empty fields match all.
type RegionalAttributionMilestoneQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *RegionalAttributionMilestoneQuery) Matches(item *RegionalAttributionMilestone) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalAttributionMilestoneQuery) Apply(items []*RegionalAttributionMilestone) []*RegionalAttributionMilestone {
	matched := collections.Filter(items, func(candidate *RegionalAttributionMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalAttributionMilestones(store RegionalAttributionMilestoneStore, query *RegionalAttributionMilestoneQuery) []*RegionalAttributionMilestone {
	return query.Apply(store.List())
}

// RegionalAttributionMilestoneStep is one step of the regional attribution milestone calculation.
type RegionalAttributionMilestoneStep interface {
	Describe() string
	Adjust(item *RegionalAttributionMilestone, value float64) float64
}

type RegionalAttributionMilestoneReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ RegionalAttributionMilestoneStep = (*RegionalAttributionMilestoneReorderPointOffsetAdjuster)(nil)

func (r *RegionalAttributionMilestoneReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", r.Weight)
}

func (r *RegionalAttributionMilestoneReorderPointOffsetAdjuster) Adjust(item *RegionalAttributionMilestone, value float64) float64 {
	return value + float64(item.ReorderPoint)*r.Weight
}

type TieredRegionalAttributionMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalAttributionMilestoneStep = (*TieredRegionalAttributionMilestoneAdjuster)(nil)

func (trama *TieredRegionalAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trama.Bounds))
}

func (trama *TieredRegionalAttributionMilestoneAdjuster) Adjust(item *RegionalAttributionMilestone, value float64) float64 {
	for index := range len(trama.Bounds) {
		if value <= trama.Bounds[index] && index < len(trama.Rates) {
			return value * trama.Rates[index]
		}
	}
	return value
}

type LabelRegionalAttributionMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ RegionalAttributionMilestoneStep = (*LabelRegionalAttributionMilestoneAdjuster)(nil)

func (l *LabelRegionalAttributionMilestoneAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRegionalAttributionMilestoneAdjuster) Adjust(item *RegionalAttributionMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RegionalAttributionMilestoneEngine runs the regional attribution milestone steps in order and keeps a trace
// of each.
type RegionalAttributionMilestoneEngine struct {
	Steps   []RegionalAttributionMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalAttributionMilestoneEngine) Run(item *RegionalAttributionMilestone) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalAttributionMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalAttributionMilestoneEngine) EvaluateAll(items []*RegionalAttributionMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalAttributionMilestoneEngine() *RegionalAttributionMilestoneEngine {
	return &RegionalAttributionMilestoneEngine{
		Steps: []RegionalAttributionMilestoneStep{
			&RegionalAttributionMilestoneReorderPointOffsetAdjuster{Weight: 1.14},
			&TieredRegionalAttributionMilestoneAdjuster{
				Bounds: []float64{2503.0, 4557.0, 6700.0, 8378.0},
				Rates:  []float64{0.92, 1.03, 0.95, 0.84},
			},
			&LabelRegionalAttributionMilestoneAdjuster{
				Factors: map[string]float64{"south": 0.8, "central": 1.01},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 24750.8,
	}
}

func RegionalAttributionMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// RegionalAttributionMilestoneBudgetFit counts how many amounts fit in a budget of 7142.0, in order.
func RegionalAttributionMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7142.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
