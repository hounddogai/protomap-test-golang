package metric

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackOutreachAdjustmentStatus where a fallback outreach adjustment is in its life cycle.
type FallbackOutreachAdjustmentStatus string

const (
	FallbackOutreachAdjustmentStatusCreated   FallbackOutreachAdjustmentStatus = "created"
	FallbackOutreachAdjustmentStatusValidated FallbackOutreachAdjustmentStatus = "validated"
	FallbackOutreachAdjustmentStatusPublished FallbackOutreachAdjustmentStatus = "published"
	FallbackOutreachAdjustmentStatusRetired   FallbackOutreachAdjustmentStatus = "retired"
)

// FallbackOutreachAdjustment is a fallback outreach adjustment as the outreach team keeps it.
type FallbackOutreachAdjustment struct {
	Code      string
	Name      string
	UpdatedAt int
	Pinned    bool
	OwnerID   string
	Ceiling   float64
	Visible   bool
	Minimum   float64
	ShelfCode string
	Status    FallbackOutreachAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackOutreachAdjustment) IsTerminal() bool {
	switch f.Status {
	case FallbackOutreachAdjustmentStatusRetired:
		return true
	}
	return false
}

func (f *FallbackOutreachAdjustment) CanMoveTo(next FallbackOutreachAdjustmentStatus) bool {
	switch f.Status {
	case FallbackOutreachAdjustmentStatusCreated:
		switch next {
		case FallbackOutreachAdjustmentStatusValidated:
			return true
		}
		return false
	case FallbackOutreachAdjustmentStatusValidated:
		switch next {
		case FallbackOutreachAdjustmentStatusPublished, FallbackOutreachAdjustmentStatusRetired:
			return true
		}
		return false
	case FallbackOutreachAdjustmentStatusPublished:
		switch next {
		case FallbackOutreachAdjustmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackOutreachAdjustment) MoveTo(next FallbackOutreachAdjustmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback outreach adjustment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackOutreachAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "fallback outreach adjustment", f.Code)
}

func (f *FallbackOutreachAdjustment) ProjectedTotal() float64 {
	return math.Round((f.Minimum+float64(f.UpdatedAt))*100) / 100
}

func (f *FallbackOutreachAdjustment) Copy() *FallbackOutreachAdjustment {
	return &FallbackOutreachAdjustment{
		Code:      f.Code,
		Name:      f.Name,
		UpdatedAt: f.UpdatedAt,
		Pinned:    f.Pinned,
		OwnerID:   f.OwnerID,
		Ceiling:   f.Ceiling,
		Visible:   f.Visible,
		Minimum:   f.Minimum,
		ShelfCode: f.ShelfCode,
		Status:    f.Status,
	}
}

func (f *FallbackOutreachAdjustment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackOutreachAdjustment starts a fallback outreach adjustment in status created.
func NewFallbackOutreachAdjustment(code string, name string) *FallbackOutreachAdjustment {
	return &FallbackOutreachAdjustment{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Pinned:    false,
		OwnerID:   "",
		Ceiling:   0.0,
		Visible:   false,
		Minimum:   0.0,
		ShelfCode: "",
		Status:    FallbackOutreachAdjustmentStatusCreated,
	}
}

// FallbackOutreachAdjustmentStore keeps fallback outreach adjustments by code.
type FallbackOutreachAdjustmentStore interface {
	Find(code string) (*FallbackOutreachAdjustment, bool)
	Save(item *FallbackOutreachAdjustment)
	Remove(code string) bool
	List() []*FallbackOutreachAdjustment
}

// MemoryFallbackOutreachAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryFallbackOutreachAdjustmentStore struct {
	Items map[string]*FallbackOutreachAdjustment
	Order []string
}

var _ FallbackOutreachAdjustmentStore = (*MemoryFallbackOutreachAdjustmentStore)(nil)

func (m *MemoryFallbackOutreachAdjustmentStore) Find(code string) (*FallbackOutreachAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackOutreachAdjustmentStore) Save(item *FallbackOutreachAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackOutreachAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryFallbackOutreachAdjustmentStore) List() []*FallbackOutreachAdjustment {
	out := []*FallbackOutreachAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackOutreachAdjustmentStore() FallbackOutreachAdjustmentStore {
	return &MemoryFallbackOutreachAdjustmentStore{
		Items: map[string]*FallbackOutreachAdjustment{},
		Order: []string{},
	}
}

// CachedFallbackOutreachAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedFallbackOutreachAdjustmentStore struct {
	Inner  FallbackOutreachAdjustmentStore
	Cache  *cache.TTLCache[*FallbackOutreachAdjustment]
	Hits   int
	Misses int
}

var _ FallbackOutreachAdjustmentStore = (*CachedFallbackOutreachAdjustmentStore)(nil)

func (c *CachedFallbackOutreachAdjustmentStore) Find(code string) (*FallbackOutreachAdjustment, bool) {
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

func (c *CachedFallbackOutreachAdjustmentStore) Save(item *FallbackOutreachAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackOutreachAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackOutreachAdjustmentStore) List() []*FallbackOutreachAdjustment {
	return c.Inner.List()
}

func NewCachedFallbackOutreachAdjustmentStore(inner FallbackOutreachAdjustmentStore, ttl int, clockValue clock.Clock) FallbackOutreachAdjustmentStore {
	return &CachedFallbackOutreachAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackOutreachAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackOutreachAdjustmentQuery selects fallback outreach adjustments. Empty fields match all.
type FallbackOutreachAdjustmentQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (f *FallbackOutreachAdjustmentQuery) Matches(item *FallbackOutreachAdjustment) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Ceiling < f.MinCeiling {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackOutreachAdjustmentQuery) Apply(items []*FallbackOutreachAdjustment) []*FallbackOutreachAdjustment {
	matched := collections.Filter(items, func(candidate *FallbackOutreachAdjustment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackOutreachAdjustments(store FallbackOutreachAdjustmentStore, query *FallbackOutreachAdjustmentQuery) []*FallbackOutreachAdjustment {
	return query.Apply(store.List())
}

// FallbackOutreachAdjustmentAdjuster is one step of the fallback outreach adjustment calculation.
type FallbackOutreachAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *FallbackOutreachAdjustment, value float64) float64
}

type TieredFallbackOutreachAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackOutreachAdjustmentAdjuster = (*TieredFallbackOutreachAdjustmentAdjuster)(nil)

func (tfoaa *TieredFallbackOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfoaa.Bounds))
}

func (tfoaa *TieredFallbackOutreachAdjustmentAdjuster) Adjust(item *FallbackOutreachAdjustment, value float64) float64 {
	for index := range len(tfoaa.Bounds) {
		if value <= tfoaa.Bounds[index] && index < len(tfoaa.Rates) {
			return value * tfoaa.Rates[index]
		}
	}
	return value
}

type FallbackOutreachAdjustmentUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ FallbackOutreachAdjustmentAdjuster = (*FallbackOutreachAdjustmentUpdatedAtOffsetAdjuster)(nil)

func (f *FallbackOutreachAdjustmentUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", f.Weight)
}

func (f *FallbackOutreachAdjustmentUpdatedAtOffsetAdjuster) Adjust(item *FallbackOutreachAdjustment, value float64) float64 {
	return value + float64(item.UpdatedAt)*f.Weight
}

type NameFallbackOutreachAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackOutreachAdjustmentAdjuster = (*NameFallbackOutreachAdjustmentAdjuster)(nil)

func (n *NameFallbackOutreachAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackOutreachAdjustmentAdjuster) Adjust(item *FallbackOutreachAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentFallbackOutreachAdjustmentAdjuster struct {
	Percent float64
}

var _ FallbackOutreachAdjustmentAdjuster = (*PercentFallbackOutreachAdjustmentAdjuster)(nil)

func (p *PercentFallbackOutreachAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackOutreachAdjustmentAdjuster) Adjust(item *FallbackOutreachAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackOutreachAdjustmentEngine runs the fallback outreach adjustment steps in order and keeps a trace of
// each.
type FallbackOutreachAdjustmentEngine struct {
	Steps   []FallbackOutreachAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackOutreachAdjustmentEngine) Compute(item *FallbackOutreachAdjustment) float64 {
	current := item.ProjectedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackOutreachAdjustmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackOutreachAdjustmentEngine) EvaluateAll(items []*FallbackOutreachAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackOutreachAdjustmentEngine() *FallbackOutreachAdjustmentEngine {
	return &FallbackOutreachAdjustmentEngine{
		Steps: []FallbackOutreachAdjustmentAdjuster{
			&TieredFallbackOutreachAdjustmentAdjuster{
				Bounds: []float64{4932.0, 8902.0},
				Rates:  []float64{1.18, 0.97},
			},
			&FallbackOutreachAdjustmentUpdatedAtOffsetAdjuster{Weight: 0.48},
			&NameFallbackOutreachAdjustmentAdjuster{
				Factors: map[string]float64{"south": 1.27, "central": 1.26, "east": 1.09},
			},
			&PercentFallbackOutreachAdjustmentAdjuster{Percent: 12.2},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 82853.8,
	}
}

// ProbeFallbackOutreachAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeFallbackOutreachAdjustment() int {
	policy := retry.DefaultPolicy("fallback-outreach-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackOutreachAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func FallbackOutreachAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFallbackOutreachAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
