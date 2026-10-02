package group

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

// OrderProposalSegmentStatus where a order proposal segment is in its life cycle.
type OrderProposalSegmentStatus string

const (
	OrderProposalSegmentStatusOpen     OrderProposalSegmentStatus = "open"
	OrderProposalSegmentStatusInReview OrderProposalSegmentStatus = "in_review"
	OrderProposalSegmentStatusResolved OrderProposalSegmentStatus = "resolved"
	OrderProposalSegmentStatusReopened OrderProposalSegmentStatus = "reopened"
	OrderProposalSegmentStatusArchived OrderProposalSegmentStatus = "archived"
)

// OrderProposalSegment is one order proposal segment, with what the planners need to act on it.
type OrderProposalSegment struct {
	Code            string
	Name            string
	ShelfCode       string
	BasketSize      int
	DurationMinutes int
	TaxCode         string
	Pinned          bool
	Amount          float64
	Status          OrderProposalSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalSegment) IsTerminal() bool {
	switch o.Status {
	case OrderProposalSegmentStatusArchived:
		return true
	}
	return false
}

func (o *OrderProposalSegment) CanMoveTo(next OrderProposalSegmentStatus) bool {
	switch o.Status {
	case OrderProposalSegmentStatusOpen:
		return next == OrderProposalSegmentStatusArchived
	case OrderProposalSegmentStatusInReview:
		return next == OrderProposalSegmentStatusReopened
	case OrderProposalSegmentStatusResolved:
		return next == OrderProposalSegmentStatusReopened
	case OrderProposalSegmentStatusReopened:
		switch next {
		case OrderProposalSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalSegment) MoveTo(next OrderProposalSegmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal segment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalSegment) Label() string {
	return fmt.Sprintf("%v %v", "order proposal segment", o.Code)
}

func (o *OrderProposalSegment) WeightedTotal() float64 {
	return math.Round((o.Amount-float64(o.BasketSize))*100) / 100
}

func (o *OrderProposalSegment) Copy() *OrderProposalSegment {
	return &OrderProposalSegment{
		Code:            o.Code,
		Name:            o.Name,
		ShelfCode:       o.ShelfCode,
		BasketSize:      o.BasketSize,
		DurationMinutes: o.DurationMinutes,
		TaxCode:         o.TaxCode,
		Pinned:          o.Pinned,
		Amount:          o.Amount,
		Status:          o.Status,
	}
}

func (o *OrderProposalSegment) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalSegment starts a order proposal segment in status open.
func NewOrderProposalSegment(code string, name string) *OrderProposalSegment {
	return &OrderProposalSegment{
		Code:            code,
		Name:            name,
		ShelfCode:       "",
		BasketSize:      0,
		DurationMinutes: 0,
		TaxCode:         "",
		Pinned:          false,
		Amount:          0.0,
		Status:          OrderProposalSegmentStatusOpen,
	}
}

// OrderProposalSegmentStore keeps order proposal segments by code.
type OrderProposalSegmentStore interface {
	Find(code string) (*OrderProposalSegment, bool)
	Save(item *OrderProposalSegment)
	Remove(code string) bool
	List() []*OrderProposalSegment
}

// MemoryOrderProposalSegmentStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalSegmentStore struct {
	Items map[string]*OrderProposalSegment
	Order []string
}

var _ OrderProposalSegmentStore = (*MemoryOrderProposalSegmentStore)(nil)

func (m *MemoryOrderProposalSegmentStore) Find(code string) (*OrderProposalSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalSegmentStore) Save(item *OrderProposalSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalSegmentStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalSegmentStore) List() []*OrderProposalSegment {
	out := []*OrderProposalSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalSegmentStore() OrderProposalSegmentStore {
	return &MemoryOrderProposalSegmentStore{Items: map[string]*OrderProposalSegment{}, Order: []string{}}
}

// CachedOrderProposalSegmentStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalSegmentStore struct {
	Inner  OrderProposalSegmentStore
	Cache  *cache.TTLCache[*OrderProposalSegment]
	Hits   int
	Misses int
}

var _ OrderProposalSegmentStore = (*CachedOrderProposalSegmentStore)(nil)

func (c *CachedOrderProposalSegmentStore) Find(code string) (*OrderProposalSegment, bool) {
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

func (c *CachedOrderProposalSegmentStore) Save(item *OrderProposalSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalSegmentStore) List() []*OrderProposalSegment {
	return c.Inner.List()
}

func NewCachedOrderProposalSegmentStore(inner OrderProposalSegmentStore, ttl int, clockValue clock.Clock) OrderProposalSegmentStore {
	return &CachedOrderProposalSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalSegmentQuery selects order proposal segments. Empty fields match all.
type OrderProposalSegmentQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (o *OrderProposalSegmentQuery) Matches(item *OrderProposalSegment) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.BasketSize < o.MinBasketSize {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalSegmentQuery) Apply(items []*OrderProposalSegment) []*OrderProposalSegment {
	matched := collections.Filter(items, func(candidate *OrderProposalSegment) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalSegments(store OrderProposalSegmentStore, query *OrderProposalSegmentQuery) []*OrderProposalSegment {
	return query.Apply(store.List())
}

// OrderProposalSegmentStep is one step of the order proposal segment calculation.
type OrderProposalSegmentStep interface {
	Describe() string
	Adjust(item *OrderProposalSegment, value float64) float64
}

type PercentOrderProposalSegmentAdjuster struct {
	Percent float64
}

var _ OrderProposalSegmentStep = (*PercentOrderProposalSegmentAdjuster)(nil)

func (p *PercentOrderProposalSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalSegmentAdjuster) Adjust(item *OrderProposalSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameOrderProposalSegmentAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalSegmentStep = (*NameOrderProposalSegmentAdjuster)(nil)

func (n *NameOrderProposalSegmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameOrderProposalSegmentAdjuster) Adjust(item *OrderProposalSegment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedOrderProposalSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OrderProposalSegmentStep = (*FlaggedOrderProposalSegmentAdjuster)(nil)

func (f *FlaggedOrderProposalSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOrderProposalSegmentAdjuster) Adjust(item *OrderProposalSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOrderProposalSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalSegmentStep = (*TieredOrderProposalSegmentAdjuster)(nil)

func (topsa *TieredOrderProposalSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topsa.Bounds))
}

func (topsa *TieredOrderProposalSegmentAdjuster) Adjust(item *OrderProposalSegment, value float64) float64 {
	for index := range len(topsa.Bounds) {
		if value <= topsa.Bounds[index] && index < len(topsa.Rates) {
			return value * topsa.Rates[index]
		}
	}
	return value
}

// OrderProposalSegmentEngine runs the order proposal segment steps in order and keeps a trace of each.
type OrderProposalSegmentEngine struct {
	Steps   []OrderProposalSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalSegmentEngine) Run(item *OrderProposalSegment) float64 {
	current := item.WeightedTotal()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalSegmentEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalSegmentEngine) EvaluateAll(items []*OrderProposalSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOrderProposalSegmentEngine(flagsValue *flags.Registry) *OrderProposalSegmentEngine {
	return &OrderProposalSegmentEngine{
		Steps: []OrderProposalSegmentStep{
			&PercentOrderProposalSegmentAdjuster{Percent: -23.4},
			&NameOrderProposalSegmentAdjuster{
				Factors: map[string]float64{"online": 1.22, "west": 0.87, "central": 0.98},
			},
			&FlaggedOrderProposalSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "order-proposal-segment-lenient",
				Percent: 1.7,
			},
			&TieredOrderProposalSegmentAdjuster{
				Bounds: []float64{721.0, 1072.0, 7159.0},
				Rates:  []float64{0.97, 1.04, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 95506.3,
	}
}

// NormalizeOrderProposalSegmentCode puts a order proposal segment code in its canonical OPS- form.
func NormalizeOrderProposalSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPS-") {
		return clean
	}
	return fmt.Sprintf("OPS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// OrderProposalSegmentBudgetFit counts how many amounts fit in a budget of 8179.0, in order.
func OrderProposalSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8179.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
