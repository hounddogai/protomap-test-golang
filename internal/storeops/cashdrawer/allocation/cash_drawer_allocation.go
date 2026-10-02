// Package allocation holds the cash drawer allocation records of storeops's cash drawer work, and the rules,
// stores, and calculations around them.
package allocation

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

// CashDrawerAllocationStatus where a cash drawer allocation is in its life cycle.
type CashDrawerAllocationStatus string

const (
	CashDrawerAllocationStatusPlanned    CashDrawerAllocationStatus = "planned"
	CashDrawerAllocationStatusScheduled  CashDrawerAllocationStatus = "scheduled"
	CashDrawerAllocationStatusInProgress CashDrawerAllocationStatus = "in_progress"
	CashDrawerAllocationStatusCompleted  CashDrawerAllocationStatus = "completed"
	CashDrawerAllocationStatusCancelled  CashDrawerAllocationStatus = "cancelled"
)

// CashDrawerAllocation is a cash drawer allocation. Its code is unique within a tenant.
type CashDrawerAllocation struct {
	Code     string
	Title    string
	Pinned   bool
	Approved bool
	Locale   string
	PackSize int
	Reviewer string
	Country  string
	OwnerID  string
	Summary  string
	Status   CashDrawerAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerAllocation) IsTerminal() bool {
	switch c.Status {
	case CashDrawerAllocationStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerAllocation) CanMoveTo(next CashDrawerAllocationStatus) bool {
	switch c.Status {
	case CashDrawerAllocationStatusPlanned:
		return next == CashDrawerAllocationStatusCancelled
	case CashDrawerAllocationStatusScheduled:
		switch next {
		case CashDrawerAllocationStatusCancelled:
			return true
		}
		return false
	case CashDrawerAllocationStatusInProgress:
		switch next {
		case CashDrawerAllocationStatusCompleted:
			return true
		}
		return false
	case CashDrawerAllocationStatusCompleted:
		switch next {
		case CashDrawerAllocationStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerAllocation) MoveTo(next CashDrawerAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CashDrawerAllocation) MeasuredValue() float64 {
	return float64(c.PackSize)
}

func (c *CashDrawerAllocation) Copy() *CashDrawerAllocation {
	return &CashDrawerAllocation{
		Code:     c.Code,
		Title:    c.Title,
		Pinned:   c.Pinned,
		Approved: c.Approved,
		Locale:   c.Locale,
		PackSize: c.PackSize,
		Reviewer: c.Reviewer,
		Country:  c.Country,
		OwnerID:  c.OwnerID,
		Summary:  c.Summary,
		Status:   c.Status,
	}
}

func (c *CashDrawerAllocation) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCashDrawerAllocation starts a cash drawer allocation in status planned.
func NewCashDrawerAllocation(code string, title string) *CashDrawerAllocation {
	return &CashDrawerAllocation{
		Code:     code,
		Title:    title,
		Pinned:   false,
		Approved: false,
		Locale:   "",
		PackSize: 0,
		Reviewer: "",
		Country:  "",
		OwnerID:  "",
		Summary:  "",
		Status:   CashDrawerAllocationStatusPlanned,
	}
}

// CashDrawerAllocationStore keeps cash drawer allocations by code.
type CashDrawerAllocationStore interface {
	Find(code string) (*CashDrawerAllocation, bool)
	Save(item *CashDrawerAllocation)
	Remove(code string) bool
	List() []*CashDrawerAllocation
}

// MemoryCashDrawerAllocationStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerAllocationStore struct {
	Items map[string]*CashDrawerAllocation
	Order []string
}

var _ CashDrawerAllocationStore = (*MemoryCashDrawerAllocationStore)(nil)

func (m *MemoryCashDrawerAllocationStore) Find(code string) (*CashDrawerAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerAllocationStore) Save(item *CashDrawerAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerAllocationStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerAllocationStore) List() []*CashDrawerAllocation {
	out := []*CashDrawerAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerAllocationStore() CashDrawerAllocationStore {
	return &MemoryCashDrawerAllocationStore{Items: map[string]*CashDrawerAllocation{}, Order: []string{}}
}

// CachedCashDrawerAllocationStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerAllocationStore struct {
	Inner  CashDrawerAllocationStore
	Cache  *cache.TTLCache[*CashDrawerAllocation]
	Hits   int
	Misses int
}

var _ CashDrawerAllocationStore = (*CachedCashDrawerAllocationStore)(nil)

func (c *CachedCashDrawerAllocationStore) Find(code string) (*CashDrawerAllocation, bool) {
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

func (c *CachedCashDrawerAllocationStore) Save(item *CashDrawerAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerAllocationStore) List() []*CashDrawerAllocation {
	return c.Inner.List()
}

func NewCachedCashDrawerAllocationStore(inner CashDrawerAllocationStore, ttl int, clockValue clock.Clock) CashDrawerAllocationStore {
	return &CachedCashDrawerAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerAllocationQuery selects cash drawer allocations. Empty fields match all.
type CashDrawerAllocationQuery struct {
	Locale      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (c *CashDrawerAllocationQuery) Matches(item *CashDrawerAllocation) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.PackSize < c.MinPackSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerAllocationQuery) Apply(items []*CashDrawerAllocation) []*CashDrawerAllocation {
	matched := collections.Filter(items, func(candidate *CashDrawerAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerAllocations(store CashDrawerAllocationStore, query *CashDrawerAllocationQuery) []*CashDrawerAllocation {
	return query.Apply(store.List())
}

// CashDrawerAllocationAdjuster is one step of the cash drawer allocation calculation.
type CashDrawerAllocationAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerAllocation, value float64) float64
}

type MinimumCashDrawerAllocationAdjuster struct {
	Minimum float64
}

var _ CashDrawerAllocationAdjuster = (*MinimumCashDrawerAllocationAdjuster)(nil)

func (m *MinimumCashDrawerAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerAllocationAdjuster) Adjust(item *CashDrawerAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCashDrawerAllocationAdjuster struct {
	Step float64
}

var _ CashDrawerAllocationAdjuster = (*RoundingCashDrawerAllocationAdjuster)(nil)

func (r *RoundingCashDrawerAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerAllocationAdjuster) Adjust(item *CashDrawerAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocaleCashDrawerAllocationAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerAllocationAdjuster = (*LocaleCashDrawerAllocationAdjuster)(nil)

func (l *LocaleCashDrawerAllocationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleCashDrawerAllocationAdjuster) Adjust(item *CashDrawerAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerAllocationAdjuster = (*TieredCashDrawerAllocationAdjuster)(nil)

func (tcdaa *TieredCashDrawerAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdaa.Bounds))
}

func (tcdaa *TieredCashDrawerAllocationAdjuster) Adjust(item *CashDrawerAllocation, value float64) float64 {
	for index := range len(tcdaa.Bounds) {
		if value <= tcdaa.Bounds[index] && index < len(tcdaa.Rates) {
			return value * tcdaa.Rates[index]
		}
	}
	return value
}

type CapCashDrawerAllocationAdjuster struct {
	Cap float64
}

var _ CashDrawerAllocationAdjuster = (*CapCashDrawerAllocationAdjuster)(nil)

func (c *CapCashDrawerAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerAllocationAdjuster) Adjust(item *CashDrawerAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// CashDrawerAllocationEngine runs the cash drawer allocation steps in order and keeps a trace of each.
type CashDrawerAllocationEngine struct {
	Steps   []CashDrawerAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerAllocationEngine) Evaluate(item *CashDrawerAllocation) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerAllocationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerAllocationEngine) EvaluateAll(items []*CashDrawerAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerAllocationEngine() *CashDrawerAllocationEngine {
	return &CashDrawerAllocationEngine{
		Steps: []CashDrawerAllocationAdjuster{
			&MinimumCashDrawerAllocationAdjuster{Minimum: 3.0},
			&RoundingCashDrawerAllocationAdjuster{Step: 0.25},
			&LocaleCashDrawerAllocationAdjuster{Factors: map[string]float64{"south": 1.27, "central": 0.81}},
			&TieredCashDrawerAllocationAdjuster{Bounds: []float64{5073.0, 7445.0}, Rates: []float64{1.14, 1.16}},
			&CapCashDrawerAllocationAdjuster{Cap: 39883.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 45935.7,
	}
}

// NormalizeCashDrawerAllocationCode puts a cash drawer allocation code in its canonical CDA- form.
func NormalizeCashDrawerAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDA-") {
		return clean
	}
	return fmt.Sprintf("CDA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeCashDrawerAllocation runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerAllocation() int {
	policy := retry.DefaultPolicy("cash-drawer-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CashDrawerAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
