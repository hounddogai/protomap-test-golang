// Package segment holds the listing segment records of assortment's listing work, and the rules, stores, and
// calculations around them.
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

// ListingSegmentStatus where a listing segment is in its life cycle.
type ListingSegmentStatus string

const (
	ListingSegmentStatusCreated   ListingSegmentStatus = "created"
	ListingSegmentStatusValidated ListingSegmentStatus = "validated"
	ListingSegmentStatusPublished ListingSegmentStatus = "published"
	ListingSegmentStatusRetired   ListingSegmentStatus = "retired"
)

// ListingSegment is a listing segment as the listing team keeps it.
type ListingSegment struct {
	Code      string
	Name      string
	Locale    string
	ListPrice float64
	GraceDays int
	Active    bool
	Segment   string
	Minimum   float64
	Aisle     string
	Status    ListingSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingSegment) IsTerminal() bool {
	switch l.Status {
	case ListingSegmentStatusRetired:
		return true
	}
	return false
}

func (l *ListingSegment) CanMoveTo(next ListingSegmentStatus) bool {
	switch l.Status {
	case ListingSegmentStatusCreated:
		return next == ListingSegmentStatusPublished
	case ListingSegmentStatusValidated:
		switch next {
		case ListingSegmentStatusRetired:
			return true
		}
		return false
	case ListingSegmentStatusPublished:
		switch next {
		case ListingSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *ListingSegment) MoveTo(next ListingSegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingSegment) Label() string {
	return fmt.Sprintf("%v %v", "listing segment", l.Code)
}

func (l *ListingSegment) NetValue() float64 {
	return math.Round((l.ListPrice-float64(l.GraceDays))*100) / 100
}

func (l *ListingSegment) Copy() *ListingSegment {
	return &ListingSegment{
		Code:      l.Code,
		Name:      l.Name,
		Locale:    l.Locale,
		ListPrice: l.ListPrice,
		GraceDays: l.GraceDays,
		Active:    l.Active,
		Segment:   l.Segment,
		Minimum:   l.Minimum,
		Aisle:     l.Aisle,
		Status:    l.Status,
	}
}

func (l *ListingSegment) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingSegment starts a listing segment in status created.
func NewListingSegment(code string, name string) *ListingSegment {
	return &ListingSegment{
		Code:      code,
		Name:      name,
		Locale:    "",
		ListPrice: 0.0,
		GraceDays: 0,
		Active:    false,
		Segment:   "",
		Minimum:   0.0,
		Aisle:     "",
		Status:    ListingSegmentStatusCreated,
	}
}

// ListingSegmentStore keeps listing segments by code.
type ListingSegmentStore interface {
	Find(code string) (*ListingSegment, bool)
	Save(item *ListingSegment)
	Remove(code string) bool
	List() []*ListingSegment
}

// MemoryListingSegmentStore keeps records in memory, in the order they were first saved.
type MemoryListingSegmentStore struct {
	Items map[string]*ListingSegment
	Order []string
}

var _ ListingSegmentStore = (*MemoryListingSegmentStore)(nil)

func (m *MemoryListingSegmentStore) Find(code string) (*ListingSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingSegmentStore) Save(item *ListingSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingSegmentStore) Remove(code string) bool {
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

func (m *MemoryListingSegmentStore) List() []*ListingSegment {
	out := []*ListingSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingSegmentStore() ListingSegmentStore {
	return &MemoryListingSegmentStore{Items: map[string]*ListingSegment{}, Order: []string{}}
}

// CachedListingSegmentStore serves reads from a short-lived cache in front of another store.
type CachedListingSegmentStore struct {
	Inner  ListingSegmentStore
	Cache  *cache.TTLCache[*ListingSegment]
	Hits   int
	Misses int
}

var _ ListingSegmentStore = (*CachedListingSegmentStore)(nil)

func (c *CachedListingSegmentStore) Find(code string) (*ListingSegment, bool) {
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

func (c *CachedListingSegmentStore) Save(item *ListingSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingSegmentStore) List() []*ListingSegment {
	return c.Inner.List()
}

func NewCachedListingSegmentStore(inner ListingSegmentStore, ttl int, clockValue clock.Clock) ListingSegmentStore {
	return &CachedListingSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingSegmentQuery selects listing segments. Empty fields match all.
type ListingSegmentQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *ListingSegmentQuery) Matches(item *ListingSegment) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingSegmentQuery) Apply(items []*ListingSegment) []*ListingSegment {
	matched := collections.Filter(items, func(candidate *ListingSegment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingSegments(store ListingSegmentStore, query *ListingSegmentQuery) []*ListingSegment {
	return query.Apply(store.List())
}

// ListingSegmentAdjuster is one step of the listing segment calculation.
type ListingSegmentAdjuster interface {
	Describe() string
	Adjust(item *ListingSegment, value float64) float64
}

type MinimumListingSegmentAdjuster struct {
	Minimum float64
}

var _ ListingSegmentAdjuster = (*MinimumListingSegmentAdjuster)(nil)

func (m *MinimumListingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingSegmentAdjuster) Adjust(item *ListingSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingSegmentAdjuster struct {
	Percent float64
}

var _ ListingSegmentAdjuster = (*PercentListingSegmentAdjuster)(nil)

func (p *PercentListingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingSegmentAdjuster) Adjust(item *ListingSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleListingSegmentAdjuster struct {
	Factors map[string]float64
}

var _ ListingSegmentAdjuster = (*LocaleListingSegmentAdjuster)(nil)

func (l *LocaleListingSegmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleListingSegmentAdjuster) Adjust(item *ListingSegment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredListingSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingSegmentAdjuster = (*TieredListingSegmentAdjuster)(nil)

func (tlsa *TieredListingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlsa.Bounds))
}

func (tlsa *TieredListingSegmentAdjuster) Adjust(item *ListingSegment, value float64) float64 {
	for index := range len(tlsa.Bounds) {
		if value <= tlsa.Bounds[index] && index < len(tlsa.Rates) {
			return value * tlsa.Rates[index]
		}
	}
	return value
}

type RoundingListingSegmentAdjuster struct {
	Step float64
}

var _ ListingSegmentAdjuster = (*RoundingListingSegmentAdjuster)(nil)

func (r *RoundingListingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingSegmentAdjuster) Adjust(item *ListingSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ListingSegmentEngine runs the listing segment steps in order and keeps a trace of each.
type ListingSegmentEngine struct {
	Steps   []ListingSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingSegmentEngine) Compute(item *ListingSegment) float64 {
	current := item.NetValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingSegmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingSegmentEngine) EvaluateAll(items []*ListingSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingSegmentEngine() *ListingSegmentEngine {
	return &ListingSegmentEngine{
		Steps: []ListingSegmentAdjuster{
			&MinimumListingSegmentAdjuster{Minimum: 36.2},
			&PercentListingSegmentAdjuster{Percent: 5.4},
			&LocaleListingSegmentAdjuster{
				Factors: map[string]float64{"south": 0.83, "online": 1.13, "east": 1.0},
			},
			&TieredListingSegmentAdjuster{
				Bounds: []float64{1711.0, 2576.0, 7782.0, 9232.0},
				Rates:  []float64{1.09, 1.08, 0.98, 0.89},
			},
			&RoundingListingSegmentAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 23803.9,
	}
}

// ProbeListingSegment runs the default retry policy against a probe that succeeds late.
func ProbeListingSegment() int {
	policy := retry.DefaultPolicy("listing-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ListingSegmentBudgetFit counts how many amounts fit in a budget of 54754.0, in order.
func ListingSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54754.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyListingSegment names the band a listing segment score falls in.
func ClassifyListingSegment(score float64) string {
	if score < 15.6 {
		return "critical"
	}
	if score < 15.9 {
		return "minimal"
	}
	if score < 23.3 {
		return "elevated"
	}
	if score < 78.3 {
		return "ok"
	}
	return "high"
}
