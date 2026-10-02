package schedule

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

// CashDrawerAgreementStatus where a cash drawer agreement is in its life cycle.
type CashDrawerAgreementStatus string

const (
	CashDrawerAgreementStatusPlanned    CashDrawerAgreementStatus = "planned"
	CashDrawerAgreementStatusScheduled  CashDrawerAgreementStatus = "scheduled"
	CashDrawerAgreementStatusInProgress CashDrawerAgreementStatus = "in_progress"
	CashDrawerAgreementStatusCompleted  CashDrawerAgreementStatus = "completed"
	CashDrawerAgreementStatusCancelled  CashDrawerAgreementStatus = "cancelled"
)

// CashDrawerAgreement is one cash drawer agreement, with what the planners need to act on it.
type CashDrawerAgreement struct {
	Code      string
	Name      string
	Segment   string
	UnitPrice float64
	Discount  float64
	Status    CashDrawerAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerAgreement) IsTerminal() bool {
	switch c.Status {
	case CashDrawerAgreementStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerAgreement) CanMoveTo(next CashDrawerAgreementStatus) bool {
	switch c.Status {
	case CashDrawerAgreementStatusPlanned:
		return next == CashDrawerAgreementStatusInProgress
	case CashDrawerAgreementStatusScheduled:
		return next == CashDrawerAgreementStatusCancelled
	case CashDrawerAgreementStatusInProgress:
		return next == CashDrawerAgreementStatusCompleted || next == CashDrawerAgreementStatusCancelled
	case CashDrawerAgreementStatusCompleted:
		switch next {
		case CashDrawerAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerAgreement) MoveTo(next CashDrawerAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CashDrawerAgreement) WeightedValue() float64 {
	return math.Round((c.UnitPrice+c.Discount)*100) / 100
}

func (c *CashDrawerAgreement) Copy() *CashDrawerAgreement {
	return &CashDrawerAgreement{
		Code:      c.Code,
		Name:      c.Name,
		Segment:   c.Segment,
		UnitPrice: c.UnitPrice,
		Discount:  c.Discount,
		Status:    c.Status,
	}
}

func (c *CashDrawerAgreement) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCashDrawerAgreement starts a cash drawer agreement in status planned.
func NewCashDrawerAgreement(code string, name string) *CashDrawerAgreement {
	return &CashDrawerAgreement{
		Code:      code,
		Name:      name,
		Segment:   "",
		UnitPrice: 0.0,
		Discount:  0.0,
		Status:    CashDrawerAgreementStatusPlanned,
	}
}

// CashDrawerAgreementStore keeps cash drawer agreements by code.
type CashDrawerAgreementStore interface {
	Find(code string) (*CashDrawerAgreement, bool)
	Save(item *CashDrawerAgreement)
	Remove(code string) bool
	List() []*CashDrawerAgreement
}

// MemoryCashDrawerAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerAgreementStore struct {
	Items map[string]*CashDrawerAgreement
	Order []string
}

var _ CashDrawerAgreementStore = (*MemoryCashDrawerAgreementStore)(nil)

func (m *MemoryCashDrawerAgreementStore) Find(code string) (*CashDrawerAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerAgreementStore) Save(item *CashDrawerAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerAgreementStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerAgreementStore) List() []*CashDrawerAgreement {
	out := []*CashDrawerAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerAgreementStore() CashDrawerAgreementStore {
	return &MemoryCashDrawerAgreementStore{Items: map[string]*CashDrawerAgreement{}, Order: []string{}}
}

// CachedCashDrawerAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerAgreementStore struct {
	Inner  CashDrawerAgreementStore
	Cache  *cache.TTLCache[*CashDrawerAgreement]
	Hits   int
	Misses int
}

var _ CashDrawerAgreementStore = (*CachedCashDrawerAgreementStore)(nil)

func (c *CachedCashDrawerAgreementStore) Find(code string) (*CashDrawerAgreement, bool) {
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

func (c *CachedCashDrawerAgreementStore) Save(item *CashDrawerAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerAgreementStore) List() []*CashDrawerAgreement {
	return c.Inner.List()
}

func NewCachedCashDrawerAgreementStore(inner CashDrawerAgreementStore, ttl int, clockValue clock.Clock) CashDrawerAgreementStore {
	return &CachedCashDrawerAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerAgreementQuery selects cash drawer agreements. Empty fields match all.
type CashDrawerAgreementQuery struct {
	Segment      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CashDrawerAgreementQuery) Matches(item *CashDrawerAgreement) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerAgreementQuery) Apply(items []*CashDrawerAgreement) []*CashDrawerAgreement {
	matched := collections.Filter(items, func(candidate *CashDrawerAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerAgreements(store CashDrawerAgreementStore, query *CashDrawerAgreementQuery) []*CashDrawerAgreement {
	return query.Apply(store.List())
}

// CashDrawerAgreementModifier is one step of the cash drawer agreement calculation.
type CashDrawerAgreementModifier interface {
	Describe() string
	Adjust(item *CashDrawerAgreement, value float64) float64
}

type CapCashDrawerAgreementAdjuster struct {
	Cap float64
}

var _ CashDrawerAgreementModifier = (*CapCashDrawerAgreementAdjuster)(nil)

func (c *CapCashDrawerAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerAgreementAdjuster) Adjust(item *CashDrawerAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCashDrawerAgreementAdjuster struct {
	Minimum float64
}

var _ CashDrawerAgreementModifier = (*MinimumCashDrawerAgreementAdjuster)(nil)

func (m *MinimumCashDrawerAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerAgreementAdjuster) Adjust(item *CashDrawerAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CashDrawerAgreementUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerAgreementModifier = (*CashDrawerAgreementUnitPriceOffsetAdjuster)(nil)

func (c *CashDrawerAgreementUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", c.Weight)
}

func (c *CashDrawerAgreementUnitPriceOffsetAdjuster) Adjust(item *CashDrawerAgreement, value float64) float64 {
	return value + item.UnitPrice*c.Weight
}

type SegmentCashDrawerAgreementAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerAgreementModifier = (*SegmentCashDrawerAgreementAdjuster)(nil)

func (s *SegmentCashDrawerAgreementAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentCashDrawerAgreementAdjuster) Adjust(item *CashDrawerAgreement, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCashDrawerAgreementAdjuster struct {
	Percent float64
}

var _ CashDrawerAgreementModifier = (*PercentCashDrawerAgreementAdjuster)(nil)

func (p *PercentCashDrawerAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerAgreementAdjuster) Adjust(item *CashDrawerAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CashDrawerAgreementEngine runs the cash drawer agreement steps in order and keeps a trace of each.
type CashDrawerAgreementEngine struct {
	Steps   []CashDrawerAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerAgreementEngine) Price(item *CashDrawerAgreement) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerAgreementEngine) EvaluateAll(items []*CashDrawerAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCashDrawerAgreementEngine() *CashDrawerAgreementEngine {
	return &CashDrawerAgreementEngine{
		Steps: []CashDrawerAgreementModifier{
			&CapCashDrawerAgreementAdjuster{Cap: 3288.0},
			&MinimumCashDrawerAgreementAdjuster{Minimum: 34.4},
			&CashDrawerAgreementUnitPriceOffsetAdjuster{Weight: 1.99},
			&SegmentCashDrawerAgreementAdjuster{Factors: map[string]float64{"south": 1.29, "west": 1.0}},
			&PercentCashDrawerAgreementAdjuster{Percent: 6.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 47300.4,
	}
}

func CashDrawerAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CashDrawerAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func CashDrawerAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.85
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CashDrawerAgreementBudgetFit counts how many amounts fit in a budget of 30923.0, in order.
func CashDrawerAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30923.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
