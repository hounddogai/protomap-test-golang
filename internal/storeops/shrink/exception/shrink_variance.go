package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkVarianceStatus where a shrink variance is in its life cycle.
type ShrinkVarianceStatus string

const (
	ShrinkVarianceStatusNew     ShrinkVarianceStatus = "new"
	ShrinkVarianceStatusQueued  ShrinkVarianceStatus = "queued"
	ShrinkVarianceStatusRunning ShrinkVarianceStatus = "running"
	ShrinkVarianceStatusDone    ShrinkVarianceStatus = "done"
	ShrinkVarianceStatusFailed  ShrinkVarianceStatus = "failed"
)

// ShrinkVariance is a shrink variance. Its code is unique within a tenant.
type ShrinkVariance struct {
	Code       string
	Name       string
	Discount   float64
	MarginRate float64
	Quantity   int
	Status     ShrinkVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkVariance) IsTerminal() bool {
	switch s.Status {
	case ShrinkVarianceStatusFailed:
		return true
	}
	return false
}

func (s *ShrinkVariance) CanMoveTo(next ShrinkVarianceStatus) bool {
	switch s.Status {
	case ShrinkVarianceStatusNew:
		switch next {
		case ShrinkVarianceStatusDone:
			return true
		}
		return false
	case ShrinkVarianceStatusQueued:
		switch next {
		case ShrinkVarianceStatusFailed:
			return true
		}
		return false
	case ShrinkVarianceStatusRunning:
		return next == ShrinkVarianceStatusDone || next == ShrinkVarianceStatusFailed
	case ShrinkVarianceStatusDone:
		switch next {
		case ShrinkVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkVariance) MoveTo(next ShrinkVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkVariance) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShrinkVariance) EffectiveExposure() float64 {
	return math.Round((s.Discount-float64(s.Quantity))*100) / 100
}

func (s *ShrinkVariance) Copy() *ShrinkVariance {
	return &ShrinkVariance{
		Code:       s.Code,
		Name:       s.Name,
		Discount:   s.Discount,
		MarginRate: s.MarginRate,
		Quantity:   s.Quantity,
		Status:     s.Status,
	}
}

func (s *ShrinkVariance) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkVariance starts a shrink variance in status new.
func NewShrinkVariance(code string, name string) *ShrinkVariance {
	return &ShrinkVariance{
		Code:       code,
		Name:       name,
		Discount:   0.0,
		MarginRate: 0.0,
		Quantity:   0,
		Status:     ShrinkVarianceStatusNew,
	}
}

// ShrinkVarianceStore keeps shrink variances by code.
type ShrinkVarianceStore interface {
	Find(code string) (*ShrinkVariance, bool)
	Save(item *ShrinkVariance)
	Remove(code string) bool
	List() []*ShrinkVariance
}

// MemoryShrinkVarianceStore keeps records in memory, in the order they were first saved.
type MemoryShrinkVarianceStore struct {
	Items map[string]*ShrinkVariance
	Order []string
}

var _ ShrinkVarianceStore = (*MemoryShrinkVarianceStore)(nil)

func (m *MemoryShrinkVarianceStore) Find(code string) (*ShrinkVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkVarianceStore) Save(item *ShrinkVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkVarianceStore) Remove(code string) bool {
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

func (m *MemoryShrinkVarianceStore) List() []*ShrinkVariance {
	out := []*ShrinkVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkVarianceStore() ShrinkVarianceStore {
	return &MemoryShrinkVarianceStore{Items: map[string]*ShrinkVariance{}, Order: []string{}}
}

// CachedShrinkVarianceStore serves reads from a short-lived cache in front of another store.
type CachedShrinkVarianceStore struct {
	Inner  ShrinkVarianceStore
	Cache  *cache.TTLCache[*ShrinkVariance]
	Hits   int
	Misses int
}

var _ ShrinkVarianceStore = (*CachedShrinkVarianceStore)(nil)

func (c *CachedShrinkVarianceStore) Find(code string) (*ShrinkVariance, bool) {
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

func (c *CachedShrinkVarianceStore) Save(item *ShrinkVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkVarianceStore) List() []*ShrinkVariance {
	return c.Inner.List()
}

func NewCachedShrinkVarianceStore(inner ShrinkVarianceStore, ttl int, clockValue clock.Clock) ShrinkVarianceStore {
	return &CachedShrinkVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkVarianceQuery selects shrink variances. Empty fields match all.
type ShrinkVarianceQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *ShrinkVarianceQuery) Matches(item *ShrinkVariance) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkVarianceQuery) Apply(items []*ShrinkVariance) []*ShrinkVariance {
	matched := collections.Filter(items, func(candidate *ShrinkVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkVariances(store ShrinkVarianceStore, query *ShrinkVarianceQuery) []*ShrinkVariance {
	return query.Apply(store.List())
}

// ShrinkVarianceAdjuster is one step of the shrink variance calculation.
type ShrinkVarianceAdjuster interface {
	Describe() string
	Adjust(item *ShrinkVariance, value float64) float64
}

type FlaggedShrinkVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkVarianceAdjuster = (*FlaggedShrinkVarianceAdjuster)(nil)

func (f *FlaggedShrinkVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkVarianceAdjuster) Adjust(item *ShrinkVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapShrinkVarianceAdjuster struct {
	Cap float64
}

var _ ShrinkVarianceAdjuster = (*CapShrinkVarianceAdjuster)(nil)

func (c *CapShrinkVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkVarianceAdjuster) Adjust(item *ShrinkVariance, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingShrinkVarianceAdjuster struct {
	Step float64
}

var _ ShrinkVarianceAdjuster = (*RoundingShrinkVarianceAdjuster)(nil)

func (r *RoundingShrinkVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkVarianceAdjuster) Adjust(item *ShrinkVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShrinkVarianceQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkVarianceAdjuster = (*ShrinkVarianceQuantityOffsetAdjuster)(nil)

func (s *ShrinkVarianceQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", s.Weight)
}

func (s *ShrinkVarianceQuantityOffsetAdjuster) Adjust(item *ShrinkVariance, value float64) float64 {
	return value + float64(item.Quantity)*s.Weight
}

type TieredShrinkVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkVarianceAdjuster = (*TieredShrinkVarianceAdjuster)(nil)

func (tsva *TieredShrinkVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsva.Bounds))
}

func (tsva *TieredShrinkVarianceAdjuster) Adjust(item *ShrinkVariance, value float64) float64 {
	for index := range len(tsva.Bounds) {
		if value <= tsva.Bounds[index] && index < len(tsva.Rates) {
			return value * tsva.Rates[index]
		}
	}
	return value
}

// ShrinkVarianceEngine runs the shrink variance steps in order and keeps a trace of each.
type ShrinkVarianceEngine struct {
	Steps   []ShrinkVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkVarianceEngine) Compute(item *ShrinkVariance) float64 {
	current := item.EffectiveExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShrinkVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkVarianceEngine) EvaluateAll(items []*ShrinkVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShrinkVarianceEngine(flagsValue *flags.Registry) *ShrinkVarianceEngine {
	return &ShrinkVarianceEngine{
		Steps: []ShrinkVarianceAdjuster{
			&FlaggedShrinkVarianceAdjuster{Flags: flagsValue, Flag: "shrink-variance-default", Percent: -9.2},
			&CapShrinkVarianceAdjuster{Cap: 35454.0},
			&RoundingShrinkVarianceAdjuster{Step: 1.0},
			&ShrinkVarianceQuantityOffsetAdjuster{Weight: 0.32},
			&TieredShrinkVarianceAdjuster{
				Bounds: []float64{406.0, 5565.0, 9376.0},
				Rates:  []float64{0.83, 1.11, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 26131.2,
	}
}

func MergeShrinkVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
