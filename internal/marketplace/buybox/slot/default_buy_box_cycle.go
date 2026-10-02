package slot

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

// DefaultBuyBoxCycleStatus where a default buy box cycle is in its life cycle.
type DefaultBuyBoxCycleStatus string

const (
	DefaultBuyBoxCycleStatusProposed  DefaultBuyBoxCycleStatus = "proposed"
	DefaultBuyBoxCycleStatusApproved  DefaultBuyBoxCycleStatus = "approved"
	DefaultBuyBoxCycleStatusRejected  DefaultBuyBoxCycleStatus = "rejected"
	DefaultBuyBoxCycleStatusWithdrawn DefaultBuyBoxCycleStatus = "withdrawn"
)

// DefaultBuyBoxCycle is the record of a default buy box cycle and its current status.
type DefaultBuyBoxCycle struct {
	Code       string
	Label      string
	ExpiresAt  int
	Maximum    float64
	ListPrice  float64
	Unit       string
	Quantity   int
	Timezone   string
	Brand      string
	Ceiling    float64
	FloorValue float64
	Status     DefaultBuyBoxCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultBuyBoxCycle) IsTerminal() bool {
	switch d.Status {
	case DefaultBuyBoxCycleStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultBuyBoxCycle) CanMoveTo(next DefaultBuyBoxCycleStatus) bool {
	switch d.Status {
	case DefaultBuyBoxCycleStatusProposed:
		switch next {
		case DefaultBuyBoxCycleStatusApproved:
			return true
		}
		return false
	case DefaultBuyBoxCycleStatusApproved:
		return next == DefaultBuyBoxCycleStatusRejected
	case DefaultBuyBoxCycleStatusRejected:
		switch next {
		case DefaultBuyBoxCycleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultBuyBoxCycle) MoveTo(next DefaultBuyBoxCycleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default buy box cycle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultBuyBoxCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultBuyBoxCycle) NetTotal() float64 {
	return math.Round(d.FloorValue*d.ListPrice*100) / 100
}

func (d *DefaultBuyBoxCycle) Copy() *DefaultBuyBoxCycle {
	return &DefaultBuyBoxCycle{
		Code:       d.Code,
		Label:      d.Label,
		ExpiresAt:  d.ExpiresAt,
		Maximum:    d.Maximum,
		ListPrice:  d.ListPrice,
		Unit:       d.Unit,
		Quantity:   d.Quantity,
		Timezone:   d.Timezone,
		Brand:      d.Brand,
		Ceiling:    d.Ceiling,
		FloorValue: d.FloorValue,
		Status:     d.Status,
	}
}

func (d *DefaultBuyBoxCycle) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultBuyBoxCycle starts a default buy box cycle in status proposed.
func NewDefaultBuyBoxCycle(code string, label string) *DefaultBuyBoxCycle {
	return &DefaultBuyBoxCycle{
		Code:       code,
		Label:      label,
		ExpiresAt:  0,
		Maximum:    0.0,
		ListPrice:  0.0,
		Unit:       "",
		Quantity:   0,
		Timezone:   "",
		Brand:      "",
		Ceiling:    0.0,
		FloorValue: 0.0,
		Status:     DefaultBuyBoxCycleStatusProposed,
	}
}

// DefaultBuyBoxCycleStore keeps default buy box cycles by code.
type DefaultBuyBoxCycleStore interface {
	Find(code string) (*DefaultBuyBoxCycle, bool)
	Save(item *DefaultBuyBoxCycle)
	Remove(code string) bool
	List() []*DefaultBuyBoxCycle
}

// MemoryDefaultBuyBoxCycleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultBuyBoxCycleStore struct {
	Items map[string]*DefaultBuyBoxCycle
	Order []string
}

var _ DefaultBuyBoxCycleStore = (*MemoryDefaultBuyBoxCycleStore)(nil)

func (m *MemoryDefaultBuyBoxCycleStore) Find(code string) (*DefaultBuyBoxCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultBuyBoxCycleStore) Save(item *DefaultBuyBoxCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultBuyBoxCycleStore) Remove(code string) bool {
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

func (m *MemoryDefaultBuyBoxCycleStore) List() []*DefaultBuyBoxCycle {
	out := []*DefaultBuyBoxCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultBuyBoxCycleStore() DefaultBuyBoxCycleStore {
	return &MemoryDefaultBuyBoxCycleStore{Items: map[string]*DefaultBuyBoxCycle{}, Order: []string{}}
}

// CachedDefaultBuyBoxCycleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultBuyBoxCycleStore struct {
	Inner  DefaultBuyBoxCycleStore
	Cache  *cache.TTLCache[*DefaultBuyBoxCycle]
	Hits   int
	Misses int
}

var _ DefaultBuyBoxCycleStore = (*CachedDefaultBuyBoxCycleStore)(nil)

func (c *CachedDefaultBuyBoxCycleStore) Find(code string) (*DefaultBuyBoxCycle, bool) {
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

func (c *CachedDefaultBuyBoxCycleStore) Save(item *DefaultBuyBoxCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultBuyBoxCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultBuyBoxCycleStore) List() []*DefaultBuyBoxCycle {
	return c.Inner.List()
}

func NewCachedDefaultBuyBoxCycleStore(inner DefaultBuyBoxCycleStore, ttl int, clockValue clock.Clock) DefaultBuyBoxCycleStore {
	return &CachedDefaultBuyBoxCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultBuyBoxCycle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultBuyBoxCycleQuery selects default buy box cycles. Empty fields match all.
type DefaultBuyBoxCycleQuery struct {
	Unit       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (d *DefaultBuyBoxCycleQuery) Matches(item *DefaultBuyBoxCycle) bool {
	if d.Unit != "" && text.Normalize(item.Unit) != text.Normalize(d.Unit) {
		return false
	}
	if item.Ceiling < d.MinCeiling {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultBuyBoxCycleQuery) Apply(items []*DefaultBuyBoxCycle) []*DefaultBuyBoxCycle {
	matched := collections.Filter(items, func(candidate *DefaultBuyBoxCycle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultBuyBoxCycles(store DefaultBuyBoxCycleStore, query *DefaultBuyBoxCycleQuery) []*DefaultBuyBoxCycle {
	return query.Apply(store.List())
}

// DefaultBuyBoxCycleAdjuster is one step of the default buy box cycle calculation.
type DefaultBuyBoxCycleAdjuster interface {
	Describe() string
	Adjust(item *DefaultBuyBoxCycle, value float64) float64
}

type CapDefaultBuyBoxCycleAdjuster struct {
	Cap float64
}

var _ DefaultBuyBoxCycleAdjuster = (*CapDefaultBuyBoxCycleAdjuster)(nil)

func (c *CapDefaultBuyBoxCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultBuyBoxCycleAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDefaultBuyBoxCycleAdjuster struct {
	Minimum float64
}

var _ DefaultBuyBoxCycleAdjuster = (*MinimumDefaultBuyBoxCycleAdjuster)(nil)

func (m *MinimumDefaultBuyBoxCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultBuyBoxCycleAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedDefaultBuyBoxCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultBuyBoxCycleAdjuster = (*FlaggedDefaultBuyBoxCycleAdjuster)(nil)

func (f *FlaggedDefaultBuyBoxCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultBuyBoxCycleAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type UnitDefaultBuyBoxCycleAdjuster struct {
	Factors map[string]float64
}

var _ DefaultBuyBoxCycleAdjuster = (*UnitDefaultBuyBoxCycleAdjuster)(nil)

func (u *UnitDefaultBuyBoxCycleAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitDefaultBuyBoxCycleAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDefaultBuyBoxCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultBuyBoxCycleAdjuster = (*TieredDefaultBuyBoxCycleAdjuster)(nil)

func (tdbbca *TieredDefaultBuyBoxCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdbbca.Bounds))
}

func (tdbbca *TieredDefaultBuyBoxCycleAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	for index := range len(tdbbca.Bounds) {
		if value <= tdbbca.Bounds[index] && index < len(tdbbca.Rates) {
			return value * tdbbca.Rates[index]
		}
	}
	return value
}

type DefaultBuyBoxCycleCeilingOffsetAdjuster struct {
	Weight float64
}

var _ DefaultBuyBoxCycleAdjuster = (*DefaultBuyBoxCycleCeilingOffsetAdjuster)(nil)

func (d *DefaultBuyBoxCycleCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", d.Weight)
}

func (d *DefaultBuyBoxCycleCeilingOffsetAdjuster) Adjust(item *DefaultBuyBoxCycle, value float64) float64 {
	return value + item.Ceiling*d.Weight
}

// DefaultBuyBoxCycleEngine runs the default buy box cycle steps in order and keeps a trace of each.
type DefaultBuyBoxCycleEngine struct {
	Steps   []DefaultBuyBoxCycleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultBuyBoxCycleEngine) Run(item *DefaultBuyBoxCycle) float64 {
	current := item.NetTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultBuyBoxCycleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultBuyBoxCycleEngine) EvaluateAll(items []*DefaultBuyBoxCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultBuyBoxCycleEngine(flagsValue *flags.Registry) *DefaultBuyBoxCycleEngine {
	return &DefaultBuyBoxCycleEngine{
		Steps: []DefaultBuyBoxCycleAdjuster{
			&CapDefaultBuyBoxCycleAdjuster{Cap: 44359.0},
			&MinimumDefaultBuyBoxCycleAdjuster{Minimum: 23.4},
			&FlaggedDefaultBuyBoxCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "default-buy-box-cycle-seasonal",
				Percent: -2.9,
			},
			&UnitDefaultBuyBoxCycleAdjuster{
				Factors: map[string]float64{"central": 0.78, "east": 1.05, "online": 0.97},
			},
			&TieredDefaultBuyBoxCycleAdjuster{Bounds: []float64{6591.0, 7454.0}, Rates: []float64{0.88, 1.19}},
			&DefaultBuyBoxCycleCeilingOffsetAdjuster{Weight: 0.11},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 20065.3,
	}
}

func DefaultBuyBoxCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func DefaultBuyBoxCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
