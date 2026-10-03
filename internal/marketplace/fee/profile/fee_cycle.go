package profile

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

// FeeCycleStatus where a fee cycle is in its life cycle.
type FeeCycleStatus string

const (
	FeeCycleStatusCreated   FeeCycleStatus = "created"
	FeeCycleStatusValidated FeeCycleStatus = "validated"
	FeeCycleStatusPublished FeeCycleStatus = "published"
	FeeCycleStatusRetired   FeeCycleStatus = "retired"
)

// FeeCycle is the record of a fee cycle and its current status.
type FeeCycle struct {
	Code      string
	Label     string
	Region    string
	UpdatedAt int
	Segment   string
	Capacity  int
	Currency  string
	Status    FeeCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeCycle) IsTerminal() bool {
	switch f.Status {
	case FeeCycleStatusRetired:
		return true
	}
	return false
}

func (f *FeeCycle) CanMoveTo(next FeeCycleStatus) bool {
	switch f.Status {
	case FeeCycleStatusCreated:
		return next == FeeCycleStatusPublished
	case FeeCycleStatusValidated:
		switch next {
		case FeeCycleStatusPublished, FeeCycleStatusRetired:
			return true
		}
		return false
	case FeeCycleStatusPublished:
		return next == FeeCycleStatusRetired
	}
	return false
}

func (f *FeeCycle) MoveTo(next FeeCycleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee cycle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FeeCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FeeCycle) NetValue() float64 {
	return math.Round(float64(f.UpdatedAt)*float64(f.Capacity)*100) / 100
}

func (f *FeeCycle) Copy() *FeeCycle {
	return &FeeCycle{
		Code:      f.Code,
		Label:     f.Label,
		Region:    f.Region,
		UpdatedAt: f.UpdatedAt,
		Segment:   f.Segment,
		Capacity:  f.Capacity,
		Currency:  f.Currency,
		Status:    f.Status,
	}
}

func (f *FeeCycle) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFeeCycle starts a fee cycle in status created.
func NewFeeCycle(code string, label string) *FeeCycle {
	return &FeeCycle{
		Code:      code,
		Label:     label,
		Region:    "",
		UpdatedAt: 0,
		Segment:   "",
		Capacity:  0,
		Currency:  "",
		Status:    FeeCycleStatusCreated,
	}
}

// FeeCycleStore keeps fee cycles by code.
type FeeCycleStore interface {
	Find(code string) (*FeeCycle, bool)
	Save(item *FeeCycle)
	Remove(code string) bool
	List() []*FeeCycle
}

// MemoryFeeCycleStore keeps records in memory, in the order they were first saved.
type MemoryFeeCycleStore struct {
	Items map[string]*FeeCycle
	Order []string
}

var _ FeeCycleStore = (*MemoryFeeCycleStore)(nil)

func (m *MemoryFeeCycleStore) Find(code string) (*FeeCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeCycleStore) Save(item *FeeCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeCycleStore) Remove(code string) bool {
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

func (m *MemoryFeeCycleStore) List() []*FeeCycle {
	out := []*FeeCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeCycleStore() FeeCycleStore {
	return &MemoryFeeCycleStore{Items: map[string]*FeeCycle{}, Order: []string{}}
}

// CachedFeeCycleStore serves reads from a short-lived cache in front of another store.
type CachedFeeCycleStore struct {
	Inner  FeeCycleStore
	Cache  *cache.TTLCache[*FeeCycle]
	Hits   int
	Misses int
}

var _ FeeCycleStore = (*CachedFeeCycleStore)(nil)

func (c *CachedFeeCycleStore) Find(code string) (*FeeCycle, bool) {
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

func (c *CachedFeeCycleStore) Save(item *FeeCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeCycleStore) List() []*FeeCycle {
	return c.Inner.List()
}

func NewCachedFeeCycleStore(inner FeeCycleStore, ttl int, clockValue clock.Clock) FeeCycleStore {
	return &CachedFeeCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeCycleQuery selects fee cycles. Empty fields match all.
type FeeCycleQuery struct {
	Region       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (f *FeeCycleQuery) Matches(item *FeeCycle) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.UpdatedAt < f.MinUpdatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeCycleQuery) Apply(items []*FeeCycle) []*FeeCycle {
	matched := collections.Filter(items, func(candidate *FeeCycle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeCycles(store FeeCycleStore, query *FeeCycleQuery) []*FeeCycle {
	return query.Apply(store.List())
}

// FeeCycleModifier is one step of the fee cycle calculation.
type FeeCycleModifier interface {
	Describe() string
	Adjust(item *FeeCycle, value float64) float64
}

type FeeCycleUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ FeeCycleModifier = (*FeeCycleUpdatedAtOffsetAdjuster)(nil)

func (f *FeeCycleUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", f.Weight)
}

func (f *FeeCycleUpdatedAtOffsetAdjuster) Adjust(item *FeeCycle, value float64) float64 {
	return value + float64(item.UpdatedAt)*f.Weight
}

type CapFeeCycleAdjuster struct {
	Cap float64
}

var _ FeeCycleModifier = (*CapFeeCycleAdjuster)(nil)

func (c *CapFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeCycleAdjuster) Adjust(item *FeeCycle, value float64) float64 {
	return min(value, c.Cap)
}

type RegionFeeCycleAdjuster struct {
	Factors map[string]float64
}

var _ FeeCycleModifier = (*RegionFeeCycleAdjuster)(nil)

func (r *RegionFeeCycleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionFeeCycleAdjuster) Adjust(item *FeeCycle, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFeeCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeCycleModifier = (*FlaggedFeeCycleAdjuster)(nil)

func (f *FlaggedFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeCycleAdjuster) Adjust(item *FeeCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFeeCycleAdjuster struct {
	Step float64
}

var _ FeeCycleModifier = (*RoundingFeeCycleAdjuster)(nil)

func (r *RoundingFeeCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeCycleAdjuster) Adjust(item *FeeCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FeeCycleEngine runs the fee cycle steps in order and keeps a trace of each.
type FeeCycleEngine struct {
	Steps   []FeeCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeCycleEngine) Evaluate(item *FeeCycle) float64 {
	current := item.NetValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeCycleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeCycleEngine) EvaluateAll(items []*FeeCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeCycleEngine(flagsValue *flags.Registry) *FeeCycleEngine {
	return &FeeCycleEngine{
		Steps: []FeeCycleModifier{
			&FeeCycleUpdatedAtOffsetAdjuster{Weight: 1.09},
			&CapFeeCycleAdjuster{Cap: 1770.0},
			&RegionFeeCycleAdjuster{Factors: map[string]float64{"south": 1.36, "retail": 1.35}},
			&FlaggedFeeCycleAdjuster{Flags: flagsValue, Flag: "fee-cycle-manual", Percent: 3.7},
			&RoundingFeeCycleAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 58050.8,
	}
}

func FeeCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFeeCycle names the band a fee cycle score falls in.
func ClassifyFeeCycle(score float64) string {
	if score < 15.8 {
		return "medium"
	}
	if score < 80.6 {
		return "minimal"
	}
	if score < 91.8 {
		return "watch"
	}
	return "elevated"
}

// FeeCycleBudgetFit counts how many amounts fit in a budget of 21030.0, in order.
func FeeCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21030.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
