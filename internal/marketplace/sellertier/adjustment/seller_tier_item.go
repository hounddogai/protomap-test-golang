package adjustment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierItemStatus where a seller tier item is in its life cycle.
type SellerTierItemStatus string

const (
	SellerTierItemStatusDraft     SellerTierItemStatus = "draft"
	SellerTierItemStatusPending   SellerTierItemStatus = "pending"
	SellerTierItemStatusActive    SellerTierItemStatus = "active"
	SellerTierItemStatusSuspended SellerTierItemStatus = "suspended"
	SellerTierItemStatusClosed    SellerTierItemStatus = "closed"
)

// SellerTierItem is a seller tier item. Its code is unique within a tenant.
type SellerTierItem struct {
	Code         string
	Label        string
	DiscountRate float64
	Priority     int
	Cost         float64
	Amount       float64
	Brand        string
	Channel      string
	MarginRate   float64
	Status       SellerTierItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierItem) IsTerminal() bool {
	switch s.Status {
	case SellerTierItemStatusClosed:
		return true
	}
	return false
}

func (s *SellerTierItem) CanMoveTo(next SellerTierItemStatus) bool {
	switch s.Status {
	case SellerTierItemStatusDraft:
		return next == SellerTierItemStatusSuspended
	case SellerTierItemStatusPending:
		return next == SellerTierItemStatusActive || next == SellerTierItemStatusSuspended
	case SellerTierItemStatusActive:
		return next == SellerTierItemStatusSuspended || next == SellerTierItemStatusClosed
	case SellerTierItemStatusSuspended:
		switch next {
		case SellerTierItemStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierItem) MoveTo(next SellerTierItemStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier item %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierItem) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seller tier item", s.Code)
}

func (s *SellerTierItem) WeightedValue() float64 {
	return math.Round((s.MarginRate+s.Amount)*100) / 100
}

func (s *SellerTierItem) Copy() *SellerTierItem {
	return &SellerTierItem{
		Code:         s.Code,
		Label:        s.Label,
		DiscountRate: s.DiscountRate,
		Priority:     s.Priority,
		Cost:         s.Cost,
		Amount:       s.Amount,
		Brand:        s.Brand,
		Channel:      s.Channel,
		MarginRate:   s.MarginRate,
		Status:       s.Status,
	}
}

func (s *SellerTierItem) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewSellerTierItem starts a seller tier item in status draft.
func NewSellerTierItem(code string, label string) *SellerTierItem {
	return &SellerTierItem{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Priority:     0,
		Cost:         0.0,
		Amount:       0.0,
		Brand:        "",
		Channel:      "",
		MarginRate:   0.0,
		Status:       SellerTierItemStatusDraft,
	}
}

// SellerTierItemStore keeps seller tier items by code.
type SellerTierItemStore interface {
	Find(code string) (*SellerTierItem, bool)
	Save(item *SellerTierItem)
	Remove(code string) bool
	List() []*SellerTierItem
}

// MemorySellerTierItemStore keeps records in memory, in the order they were first saved.
type MemorySellerTierItemStore struct {
	Items map[string]*SellerTierItem
	Order []string
}

var _ SellerTierItemStore = (*MemorySellerTierItemStore)(nil)

func (m *MemorySellerTierItemStore) Find(code string) (*SellerTierItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierItemStore) Save(item *SellerTierItem) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierItemStore) Remove(code string) bool {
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

func (m *MemorySellerTierItemStore) List() []*SellerTierItem {
	out := []*SellerTierItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierItemStore() SellerTierItemStore {
	return &MemorySellerTierItemStore{Items: map[string]*SellerTierItem{}, Order: []string{}}
}

// CachedSellerTierItemStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierItemStore struct {
	Inner  SellerTierItemStore
	Cache  *cache.TTLCache[*SellerTierItem]
	Hits   int
	Misses int
}

var _ SellerTierItemStore = (*CachedSellerTierItemStore)(nil)

func (c *CachedSellerTierItemStore) Find(code string) (*SellerTierItem, bool) {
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

func (c *CachedSellerTierItemStore) Save(item *SellerTierItem) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierItemStore) List() []*SellerTierItem {
	return c.Inner.List()
}

func NewCachedSellerTierItemStore(inner SellerTierItemStore, ttl int, clockValue clock.Clock) SellerTierItemStore {
	return &CachedSellerTierItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierItem](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierItemQuery selects seller tier items. Empty fields match all.
type SellerTierItemQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *SellerTierItemQuery) Matches(item *SellerTierItem) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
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

func (s *SellerTierItemQuery) Apply(items []*SellerTierItem) []*SellerTierItem {
	matched := collections.Filter(items, func(candidate *SellerTierItem) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierItems(store SellerTierItemStore, query *SellerTierItemQuery) []*SellerTierItem {
	return query.Apply(store.List())
}

// SellerTierItemAdjuster is one step of the seller tier item calculation.
type SellerTierItemAdjuster interface {
	Describe() string
	Adjust(item *SellerTierItem, value float64) float64
}

type CapSellerTierItemAdjuster struct {
	Cap float64
}

var _ SellerTierItemAdjuster = (*CapSellerTierItemAdjuster)(nil)

func (c *CapSellerTierItemAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierItemAdjuster) Adjust(item *SellerTierItem, value float64) float64 {
	return min(value, c.Cap)
}

type ChannelSellerTierItemAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierItemAdjuster = (*ChannelSellerTierItemAdjuster)(nil)

func (c *ChannelSellerTierItemAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelSellerTierItemAdjuster) Adjust(item *SellerTierItem, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingSellerTierItemAdjuster struct {
	Step float64
}

var _ SellerTierItemAdjuster = (*RoundingSellerTierItemAdjuster)(nil)

func (r *RoundingSellerTierItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierItemAdjuster) Adjust(item *SellerTierItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredSellerTierItemAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierItemAdjuster = (*TieredSellerTierItemAdjuster)(nil)

func (tstia *TieredSellerTierItemAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstia.Bounds))
}

func (tstia *TieredSellerTierItemAdjuster) Adjust(item *SellerTierItem, value float64) float64 {
	for index := range len(tstia.Bounds) {
		if value <= tstia.Bounds[index] && index < len(tstia.Rates) {
			return value * tstia.Rates[index]
		}
	}
	return value
}

// SellerTierItemEngine runs the seller tier item steps in order and keeps a trace of each.
type SellerTierItemEngine struct {
	Steps   []SellerTierItemAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierItemEngine) Price(item *SellerTierItem) float64 {
	current := item.WeightedValue()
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

func (s *SellerTierItemEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierItemEngine) EvaluateAll(items []*SellerTierItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierItemEngine() *SellerTierItemEngine {
	return &SellerTierItemEngine{
		Steps: []SellerTierItemAdjuster{
			&CapSellerTierItemAdjuster{Cap: 43800.0},
			&ChannelSellerTierItemAdjuster{
				Factors: map[string]float64{"retail": 0.76, "central": 0.85, "east": 0.88},
			},
			&RoundingSellerTierItemAdjuster{Step: 0.25},
			&TieredSellerTierItemAdjuster{Bounds: []float64{1410.0, 4276.0}, Rates: []float64{1.19, 0.83}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 57973.5,
	}
}

// SellerTierItemReport totals of seller tier items by channel.
type SellerTierItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierItemReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierItemReport(title string, items []*SellerTierItem, clockValue clock.Clock) *SellerTierItemReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &SellerTierItemReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeSellerTierItem runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierItem() int {
	policy := retry.DefaultPolicy("seller-tier-item")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeSellerTierItemLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SellerTierItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
