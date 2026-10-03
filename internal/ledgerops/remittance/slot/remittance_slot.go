// Package slot holds the remittance slot records of ledgerops's remittance work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceSlotStatus where a remittance slot is in its life cycle.
type RemittanceSlotStatus string

const (
	RemittanceSlotStatusProposed  RemittanceSlotStatus = "proposed"
	RemittanceSlotStatusApproved  RemittanceSlotStatus = "approved"
	RemittanceSlotStatusRejected  RemittanceSlotStatus = "rejected"
	RemittanceSlotStatusWithdrawn RemittanceSlotStatus = "withdrawn"
)

// RemittanceSlot is a remittance slot as the remittance team keeps it.
type RemittanceSlot struct {
	Code         string
	Name         string
	Cost         float64
	ReorderPoint int
	Capacity     int
	Attributes   map[string]string
	Margin       float64
	Version      int
	TaxCode      string
	Reviewer     string
	Status       RemittanceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceSlot) IsTerminal() bool {
	switch r.Status {
	case RemittanceSlotStatusWithdrawn:
		return true
	}
	return false
}

func (r *RemittanceSlot) CanMoveTo(next RemittanceSlotStatus) bool {
	switch r.Status {
	case RemittanceSlotStatusProposed:
		switch next {
		case RemittanceSlotStatusRejected, RemittanceSlotStatusWithdrawn:
			return true
		}
		return false
	case RemittanceSlotStatusApproved:
		return next == RemittanceSlotStatusRejected || next == RemittanceSlotStatusWithdrawn
	case RemittanceSlotStatusRejected:
		switch next {
		case RemittanceSlotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceSlot) MoveTo(next RemittanceSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RemittanceSlot) Label() string {
	return fmt.Sprintf("%v %v", "remittance slot", r.Code)
}

func (r *RemittanceSlot) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RemittanceSlot) NetTotal() float64 {
	return math.Round((float64(r.Version)-r.Cost)*100) / 100
}

func (r *RemittanceSlot) Copy() *RemittanceSlot {
	return &RemittanceSlot{
		Code:         r.Code,
		Name:         r.Name,
		Cost:         r.Cost,
		ReorderPoint: r.ReorderPoint,
		Capacity:     r.Capacity,
		Attributes:   r.Attributes,
		Margin:       r.Margin,
		Version:      r.Version,
		TaxCode:      r.TaxCode,
		Reviewer:     r.Reviewer,
		Status:       r.Status,
	}
}

func (r *RemittanceSlot) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRemittanceSlot starts a remittance slot in status proposed.
func NewRemittanceSlot(code string, name string) *RemittanceSlot {
	return &RemittanceSlot{
		Code:         code,
		Name:         name,
		Cost:         0.0,
		ReorderPoint: 0,
		Capacity:     0,
		Attributes:   map[string]string{},
		Margin:       0.0,
		Version:      0,
		TaxCode:      "",
		Reviewer:     "",
		Status:       RemittanceSlotStatusProposed,
	}
}

// RemittanceSlotStore keeps remittance slots by code.
type RemittanceSlotStore interface {
	Find(code string) (*RemittanceSlot, bool)
	Save(item *RemittanceSlot)
	Remove(code string) bool
	List() []*RemittanceSlot
}

// MemoryRemittanceSlotStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceSlotStore struct {
	Items map[string]*RemittanceSlot
	Order []string
}

var _ RemittanceSlotStore = (*MemoryRemittanceSlotStore)(nil)

func (m *MemoryRemittanceSlotStore) Find(code string) (*RemittanceSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceSlotStore) Save(item *RemittanceSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceSlotStore) Remove(code string) bool {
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

func (m *MemoryRemittanceSlotStore) List() []*RemittanceSlot {
	out := []*RemittanceSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceSlotStore() RemittanceSlotStore {
	return &MemoryRemittanceSlotStore{Items: map[string]*RemittanceSlot{}, Order: []string{}}
}

// CachedRemittanceSlotStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceSlotStore struct {
	Inner  RemittanceSlotStore
	Cache  *cache.TTLCache[*RemittanceSlot]
	Hits   int
	Misses int
}

var _ RemittanceSlotStore = (*CachedRemittanceSlotStore)(nil)

func (c *CachedRemittanceSlotStore) Find(code string) (*RemittanceSlot, bool) {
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

func (c *CachedRemittanceSlotStore) Save(item *RemittanceSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceSlotStore) List() []*RemittanceSlot {
	return c.Inner.List()
}

func NewCachedRemittanceSlotStore(inner RemittanceSlotStore, ttl int, clockValue clock.Clock) RemittanceSlotStore {
	return &CachedRemittanceSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceSlotQuery selects remittance slots. Empty fields match all.
type RemittanceSlotQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RemittanceSlotQuery) Matches(item *RemittanceSlot) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceSlotQuery) Apply(items []*RemittanceSlot) []*RemittanceSlot {
	matched := collections.Filter(items, func(candidate *RemittanceSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceSlots(store RemittanceSlotStore, query *RemittanceSlotQuery) []*RemittanceSlot {
	return query.Apply(store.List())
}

// RemittanceSlotStep is one step of the remittance slot calculation.
type RemittanceSlotStep interface {
	Describe() string
	Adjust(item *RemittanceSlot, value float64) float64
}

type NameRemittanceSlotAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceSlotStep = (*NameRemittanceSlotAdjuster)(nil)

func (n *NameRemittanceSlotAdjuster) Describe() string {
	return "by name"
}

func (n *NameRemittanceSlotAdjuster) Adjust(item *RemittanceSlot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RemittanceSlotCostOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceSlotStep = (*RemittanceSlotCostOffsetAdjuster)(nil)

func (r *RemittanceSlotCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RemittanceSlotCostOffsetAdjuster) Adjust(item *RemittanceSlot, value float64) float64 {
	return value + item.Cost*r.Weight
}

type MinimumRemittanceSlotAdjuster struct {
	Minimum float64
}

var _ RemittanceSlotStep = (*MinimumRemittanceSlotAdjuster)(nil)

func (m *MinimumRemittanceSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceSlotAdjuster) Adjust(item *RemittanceSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RemittanceSlotEngine runs the remittance slot steps in order and keeps a trace of each.
type RemittanceSlotEngine struct {
	Steps   []RemittanceSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceSlotEngine) Price(item *RemittanceSlot) float64 {
	current := item.NetTotal()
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

func (r *RemittanceSlotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceSlotEngine) EvaluateAll(items []*RemittanceSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRemittanceSlotEngine() *RemittanceSlotEngine {
	return &RemittanceSlotEngine{
		Steps: []RemittanceSlotStep{
			&NameRemittanceSlotAdjuster{Factors: map[string]float64{"online": 0.81, "north": 1.05}},
			&RemittanceSlotCostOffsetAdjuster{Weight: 1.37},
			&MinimumRemittanceSlotAdjuster{Minimum: 36.7},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 84305.7,
	}
}

func RemittanceSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func MergeRemittanceSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
