package shrinktarget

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

// ShrinkEstimateStatus where a shrink estimate is in its life cycle.
type ShrinkEstimateStatus string

const (
	ShrinkEstimateStatusProposed  ShrinkEstimateStatus = "proposed"
	ShrinkEstimateStatusApproved  ShrinkEstimateStatus = "approved"
	ShrinkEstimateStatusRejected  ShrinkEstimateStatus = "rejected"
	ShrinkEstimateStatusWithdrawn ShrinkEstimateStatus = "withdrawn"
)

// ShrinkEstimate is one shrink estimate, with what the planners need to act on it.
type ShrinkEstimate struct {
	Code         string
	Label        string
	LeadTimeDays int
	Region       string
	Brand        string
	DiscountRate float64
	Version      int
	Status       ShrinkEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkEstimate) IsTerminal() bool {
	switch s.Status {
	case ShrinkEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShrinkEstimate) CanMoveTo(next ShrinkEstimateStatus) bool {
	switch s.Status {
	case ShrinkEstimateStatusProposed:
		return next == ShrinkEstimateStatusApproved || next == ShrinkEstimateStatusRejected
	case ShrinkEstimateStatusApproved:
		switch next {
		case ShrinkEstimateStatusRejected, ShrinkEstimateStatusWithdrawn:
			return true
		}
		return false
	case ShrinkEstimateStatusRejected:
		return next == ShrinkEstimateStatusWithdrawn
	}
	return false
}

func (s *ShrinkEstimate) MoveTo(next ShrinkEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *ShrinkEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "shrink estimate", s.Code)
}

func (s *ShrinkEstimate) AdjustedLoad() float64 {
	return math.Round((float64(s.LeadTimeDays)+float64(s.Version))*100) / 100
}

func (s *ShrinkEstimate) Copy() *ShrinkEstimate {
	return &ShrinkEstimate{
		Code:         s.Code,
		Label:        s.Label,
		LeadTimeDays: s.LeadTimeDays,
		Region:       s.Region,
		Brand:        s.Brand,
		DiscountRate: s.DiscountRate,
		Version:      s.Version,
		Status:       s.Status,
	}
}

func (s *ShrinkEstimate) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewShrinkEstimate starts a shrink estimate in status proposed.
func NewShrinkEstimate(code string, label string) *ShrinkEstimate {
	return &ShrinkEstimate{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Region:       "",
		Brand:        "",
		DiscountRate: 0.0,
		Version:      0,
		Status:       ShrinkEstimateStatusProposed,
	}
}

// ShrinkEstimateStore keeps shrink estimates by code.
type ShrinkEstimateStore interface {
	Find(code string) (*ShrinkEstimate, bool)
	Save(item *ShrinkEstimate)
	Remove(code string) bool
	List() []*ShrinkEstimate
}

// MemoryShrinkEstimateStore keeps records in memory, in the order they were first saved.
type MemoryShrinkEstimateStore struct {
	Items map[string]*ShrinkEstimate
	Order []string
}

var _ ShrinkEstimateStore = (*MemoryShrinkEstimateStore)(nil)

func (m *MemoryShrinkEstimateStore) Find(code string) (*ShrinkEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkEstimateStore) Save(item *ShrinkEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkEstimateStore) Remove(code string) bool {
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

func (m *MemoryShrinkEstimateStore) List() []*ShrinkEstimate {
	out := []*ShrinkEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkEstimateStore() ShrinkEstimateStore {
	return &MemoryShrinkEstimateStore{Items: map[string]*ShrinkEstimate{}, Order: []string{}}
}

// CachedShrinkEstimateStore serves reads from a short-lived cache in front of another store.
type CachedShrinkEstimateStore struct {
	Inner  ShrinkEstimateStore
	Cache  *cache.TTLCache[*ShrinkEstimate]
	Hits   int
	Misses int
}

var _ ShrinkEstimateStore = (*CachedShrinkEstimateStore)(nil)

func (c *CachedShrinkEstimateStore) Find(code string) (*ShrinkEstimate, bool) {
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

func (c *CachedShrinkEstimateStore) Save(item *ShrinkEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkEstimateStore) List() []*ShrinkEstimate {
	return c.Inner.List()
}

func NewCachedShrinkEstimateStore(inner ShrinkEstimateStore, ttl int, clockValue clock.Clock) ShrinkEstimateStore {
	return &CachedShrinkEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkEstimateQuery selects shrink estimates. Empty fields match all.
type ShrinkEstimateQuery struct {
	Region     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *ShrinkEstimateQuery) Matches(item *ShrinkEstimate) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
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

func (s *ShrinkEstimateQuery) Apply(items []*ShrinkEstimate) []*ShrinkEstimate {
	matched := collections.Filter(items, func(candidate *ShrinkEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkEstimates(store ShrinkEstimateStore, query *ShrinkEstimateQuery) []*ShrinkEstimate {
	return query.Apply(store.List())
}

// ShrinkEstimateModifier is one step of the shrink estimate calculation.
type ShrinkEstimateModifier interface {
	Describe() string
	Adjust(item *ShrinkEstimate, value float64) float64
}

type PercentShrinkEstimateAdjuster struct {
	Percent float64
}

var _ ShrinkEstimateModifier = (*PercentShrinkEstimateAdjuster)(nil)

func (p *PercentShrinkEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkEstimateAdjuster) Adjust(item *ShrinkEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ShrinkEstimateDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkEstimateModifier = (*ShrinkEstimateDiscountRateOffsetAdjuster)(nil)

func (s *ShrinkEstimateDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", s.Weight)
}

func (s *ShrinkEstimateDiscountRateOffsetAdjuster) Adjust(item *ShrinkEstimate, value float64) float64 {
	return value + item.DiscountRate*s.Weight
}

type CapShrinkEstimateAdjuster struct {
	Cap float64
}

var _ ShrinkEstimateModifier = (*CapShrinkEstimateAdjuster)(nil)

func (c *CapShrinkEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkEstimateAdjuster) Adjust(item *ShrinkEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// ShrinkEstimateEngine runs the shrink estimate steps in order and keeps a trace of each.
type ShrinkEstimateEngine struct {
	Steps   []ShrinkEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkEstimateEngine) Evaluate(item *ShrinkEstimate) float64 {
	current := item.AdjustedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkEstimateEngine) EvaluateAll(items []*ShrinkEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkEstimateEngine() *ShrinkEstimateEngine {
	return &ShrinkEstimateEngine{
		Steps: []ShrinkEstimateModifier{
			&PercentShrinkEstimateAdjuster{Percent: -12.8},
			&ShrinkEstimateDiscountRateOffsetAdjuster{Weight: 1.59},
			&CapShrinkEstimateAdjuster{Cap: 9997.0},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 19598.9,
	}
}

// ShrinkEstimateBudgetFit counts how many amounts fit in a budget of 12269.0, in order.
func ShrinkEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12269.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeShrinkEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
