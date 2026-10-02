// Package segment holds the safety stock segment records of replenishment's safety stock work, and the rules,
// stores, and calculations around them.
package segment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockSegmentStatus where a safety stock segment is in its life cycle.
type SafetyStockSegmentStatus string

const (
	SafetyStockSegmentStatusPlanned    SafetyStockSegmentStatus = "planned"
	SafetyStockSegmentStatusScheduled  SafetyStockSegmentStatus = "scheduled"
	SafetyStockSegmentStatusInProgress SafetyStockSegmentStatus = "in_progress"
	SafetyStockSegmentStatusCompleted  SafetyStockSegmentStatus = "completed"
	SafetyStockSegmentStatusCancelled  SafetyStockSegmentStatus = "cancelled"
)

// SafetyStockSegment is a safety stock segment. Its code is unique within a tenant.
type SafetyStockSegment struct {
	Code        string
	Title       string
	Locale      string
	Description string
	Version     int
	Tags        []string
	BatchSize   int
	Status      SafetyStockSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockSegment) IsTerminal() bool {
	switch s.Status {
	case SafetyStockSegmentStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockSegment) CanMoveTo(next SafetyStockSegmentStatus) bool {
	switch s.Status {
	case SafetyStockSegmentStatusPlanned:
		return next == SafetyStockSegmentStatusCompleted
	case SafetyStockSegmentStatusScheduled:
		switch next {
		case SafetyStockSegmentStatusInProgress, SafetyStockSegmentStatusCancelled:
			return true
		}
		return false
	case SafetyStockSegmentStatusInProgress:
		switch next {
		case SafetyStockSegmentStatusCompleted:
			return true
		}
		return false
	case SafetyStockSegmentStatusCompleted:
		return next == SafetyStockSegmentStatusCancelled
	}
	return false
}

func (s *SafetyStockSegment) MoveTo(next SafetyStockSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *SafetyStockSegment) Label() string {
	return fmt.Sprintf("%v %v", "safety stock segment", s.Code)
}

func (s *SafetyStockSegment) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SafetyStockSegment) ProjectedValue() float64 {
	return math.Round((float64(s.BatchSize)-float64(s.Version))*100) / 100
}

func (s *SafetyStockSegment) Copy() *SafetyStockSegment {
	return &SafetyStockSegment{
		Code:        s.Code,
		Title:       s.Title,
		Locale:      s.Locale,
		Description: s.Description,
		Version:     s.Version,
		Tags:        s.Tags,
		BatchSize:   s.BatchSize,
		Status:      s.Status,
	}
}

func (s *SafetyStockSegment) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSafetyStockSegment starts a safety stock segment in status planned.
func NewSafetyStockSegment(code string, title string) *SafetyStockSegment {
	return &SafetyStockSegment{
		Code:        code,
		Title:       title,
		Locale:      "",
		Description: "",
		Version:     0,
		Tags:        []string{},
		BatchSize:   0,
		Status:      SafetyStockSegmentStatusPlanned,
	}
}

// SafetyStockSegmentStore keeps safety stock segments by code.
type SafetyStockSegmentStore interface {
	Find(code string) (*SafetyStockSegment, bool)
	Save(item *SafetyStockSegment)
	Remove(code string) bool
	List() []*SafetyStockSegment
}

// MemorySafetyStockSegmentStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockSegmentStore struct {
	Items map[string]*SafetyStockSegment
	Order []string
}

var _ SafetyStockSegmentStore = (*MemorySafetyStockSegmentStore)(nil)

func (m *MemorySafetyStockSegmentStore) Find(code string) (*SafetyStockSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockSegmentStore) Save(item *SafetyStockSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockSegmentStore) Remove(code string) bool {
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

func (m *MemorySafetyStockSegmentStore) List() []*SafetyStockSegment {
	out := []*SafetyStockSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockSegmentStore() SafetyStockSegmentStore {
	return &MemorySafetyStockSegmentStore{Items: map[string]*SafetyStockSegment{}, Order: []string{}}
}

// CachedSafetyStockSegmentStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockSegmentStore struct {
	Inner  SafetyStockSegmentStore
	Cache  *cache.TTLCache[*SafetyStockSegment]
	Hits   int
	Misses int
}

var _ SafetyStockSegmentStore = (*CachedSafetyStockSegmentStore)(nil)

func (c *CachedSafetyStockSegmentStore) Find(code string) (*SafetyStockSegment, bool) {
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

func (c *CachedSafetyStockSegmentStore) Save(item *SafetyStockSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockSegmentStore) List() []*SafetyStockSegment {
	return c.Inner.List()
}

func NewCachedSafetyStockSegmentStore(inner SafetyStockSegmentStore, ttl int, clockValue clock.Clock) SafetyStockSegmentStore {
	return &CachedSafetyStockSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockSegmentQuery selects safety stock segments. Empty fields match all.
type SafetyStockSegmentQuery struct {
	Locale     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *SafetyStockSegmentQuery) Matches(item *SafetyStockSegment) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockSegmentQuery) Apply(items []*SafetyStockSegment) []*SafetyStockSegment {
	matched := collections.Filter(items, func(candidate *SafetyStockSegment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockSegments(store SafetyStockSegmentStore, query *SafetyStockSegmentQuery) []*SafetyStockSegment {
	return query.Apply(store.List())
}

// SafetyStockSegmentStep is one step of the safety stock segment calculation.
type SafetyStockSegmentStep interface {
	Describe() string
	Adjust(item *SafetyStockSegment, value float64) float64
}

type SafetyStockSegmentVersionOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockSegmentStep = (*SafetyStockSegmentVersionOffsetAdjuster)(nil)

func (s *SafetyStockSegmentVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", s.Weight)
}

func (s *SafetyStockSegmentVersionOffsetAdjuster) Adjust(item *SafetyStockSegment, value float64) float64 {
	return value + float64(item.Version)*s.Weight
}

type TieredSafetyStockSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockSegmentStep = (*TieredSafetyStockSegmentAdjuster)(nil)

func (tsssa *TieredSafetyStockSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsssa.Bounds))
}

func (tsssa *TieredSafetyStockSegmentAdjuster) Adjust(item *SafetyStockSegment, value float64) float64 {
	for index := range len(tsssa.Bounds) {
		if value <= tsssa.Bounds[index] && index < len(tsssa.Rates) {
			return value * tsssa.Rates[index]
		}
	}
	return value
}

type LocaleSafetyStockSegmentAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockSegmentStep = (*LocaleSafetyStockSegmentAdjuster)(nil)

func (l *LocaleSafetyStockSegmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleSafetyStockSegmentAdjuster) Adjust(item *SafetyStockSegment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSafetyStockSegmentAdjuster struct {
	Minimum float64
}

var _ SafetyStockSegmentStep = (*MinimumSafetyStockSegmentAdjuster)(nil)

func (m *MinimumSafetyStockSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockSegmentAdjuster) Adjust(item *SafetyStockSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SafetyStockSegmentEngine runs the safety stock segment steps in order and keeps a trace of each.
type SafetyStockSegmentEngine struct {
	Steps   []SafetyStockSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockSegmentEngine) Compute(item *SafetyStockSegment) float64 {
	current := item.ProjectedValue()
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

func (s *SafetyStockSegmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockSegmentEngine) EvaluateAll(items []*SafetyStockSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSafetyStockSegmentEngine() *SafetyStockSegmentEngine {
	return &SafetyStockSegmentEngine{
		Steps: []SafetyStockSegmentStep{
			&SafetyStockSegmentVersionOffsetAdjuster{Weight: 0.69},
			&TieredSafetyStockSegmentAdjuster{Bounds: []float64{3222.0, 4965.0}, Rates: []float64{0.96, 1.13}},
			&LocaleSafetyStockSegmentAdjuster{Factors: map[string]float64{"central": 1.19}},
			&MinimumSafetyStockSegmentAdjuster{Minimum: 30.9},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 66021.0,
	}
}

func SafetyStockSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeSafetyStockSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SafetyStockSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeSafetyStockSegment runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockSegment() int {
	policy := retry.DefaultPolicy("safety-stock-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
