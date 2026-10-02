package entry

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedRebateReservationStatus where a capped rebate reservation is in its life cycle.
type CappedRebateReservationStatus string

const (
	CappedRebateReservationStatusPlanned    CappedRebateReservationStatus = "planned"
	CappedRebateReservationStatusScheduled  CappedRebateReservationStatus = "scheduled"
	CappedRebateReservationStatusInProgress CappedRebateReservationStatus = "in_progress"
	CappedRebateReservationStatusCompleted  CappedRebateReservationStatus = "completed"
	CappedRebateReservationStatusCancelled  CappedRebateReservationStatus = "cancelled"
)

// CappedRebateReservation is a capped rebate reservation. Its code is unique within a tenant.
type CappedRebateReservation struct {
	Code         string
	Name         string
	FloorValue   float64
	ExpiresAt    int
	BasketSize   int
	Capacity     int
	Approved     bool
	PromoCode    string
	EndsAt       int
	ContactEmail string
	Status       CappedRebateReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedRebateReservation) IsTerminal() bool {
	switch c.Status {
	case CappedRebateReservationStatusCancelled:
		return true
	}
	return false
}

func (c *CappedRebateReservation) CanMoveTo(next CappedRebateReservationStatus) bool {
	switch c.Status {
	case CappedRebateReservationStatusPlanned:
		switch next {
		case CappedRebateReservationStatusCancelled:
			return true
		}
		return false
	case CappedRebateReservationStatusScheduled:
		return next == CappedRebateReservationStatusInProgress
	case CappedRebateReservationStatusInProgress:
		return next == CappedRebateReservationStatusCancelled
	case CappedRebateReservationStatusCompleted:
		switch next {
		case CappedRebateReservationStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedRebateReservation) MoveTo(next CappedRebateReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped rebate reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CappedRebateReservation) Label() string {
	return fmt.Sprintf("%v %v", "capped rebate reservation", c.Code)
}

func (c *CappedRebateReservation) EffectiveValue() float64 {
	return math.Round(float64(c.ExpiresAt)*float64(c.EndsAt)*100) / 100
}

func (c *CappedRebateReservation) Copy() *CappedRebateReservation {
	return &CappedRebateReservation{
		Code:         c.Code,
		Name:         c.Name,
		FloorValue:   c.FloorValue,
		ExpiresAt:    c.ExpiresAt,
		BasketSize:   c.BasketSize,
		Capacity:     c.Capacity,
		Approved:     c.Approved,
		PromoCode:    c.PromoCode,
		EndsAt:       c.EndsAt,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *CappedRebateReservation) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedRebateReservation starts a capped rebate reservation in status planned.
func NewCappedRebateReservation(code string, name string) *CappedRebateReservation {
	return &CappedRebateReservation{
		Code:         code,
		Name:         name,
		FloorValue:   0.0,
		ExpiresAt:    0,
		BasketSize:   0,
		Capacity:     0,
		Approved:     false,
		PromoCode:    "",
		EndsAt:       0,
		ContactEmail: "",
		Status:       CappedRebateReservationStatusPlanned,
	}
}

// CappedRebateReservationStore keeps capped rebate reservations by code.
type CappedRebateReservationStore interface {
	Find(code string) (*CappedRebateReservation, bool)
	Save(item *CappedRebateReservation)
	Remove(code string) bool
	List() []*CappedRebateReservation
}

// MemoryCappedRebateReservationStore keeps records in memory, in the order they were first saved.
type MemoryCappedRebateReservationStore struct {
	Items map[string]*CappedRebateReservation
	Order []string
}

var _ CappedRebateReservationStore = (*MemoryCappedRebateReservationStore)(nil)

func (m *MemoryCappedRebateReservationStore) Find(code string) (*CappedRebateReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedRebateReservationStore) Save(item *CappedRebateReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedRebateReservationStore) Remove(code string) bool {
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

func (m *MemoryCappedRebateReservationStore) List() []*CappedRebateReservation {
	out := []*CappedRebateReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedRebateReservationStore() CappedRebateReservationStore {
	return &MemoryCappedRebateReservationStore{Items: map[string]*CappedRebateReservation{}, Order: []string{}}
}

// CachedCappedRebateReservationStore serves reads from a short-lived cache in front of another store.
type CachedCappedRebateReservationStore struct {
	Inner  CappedRebateReservationStore
	Cache  *cache.TTLCache[*CappedRebateReservation]
	Hits   int
	Misses int
}

var _ CappedRebateReservationStore = (*CachedCappedRebateReservationStore)(nil)

func (c *CachedCappedRebateReservationStore) Find(code string) (*CappedRebateReservation, bool) {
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

func (c *CachedCappedRebateReservationStore) Save(item *CappedRebateReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedRebateReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedRebateReservationStore) List() []*CappedRebateReservation {
	return c.Inner.List()
}

func NewCachedCappedRebateReservationStore(inner CappedRebateReservationStore, ttl int, clockValue clock.Clock) CappedRebateReservationStore {
	return &CachedCappedRebateReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedRebateReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedRebateReservationQuery selects capped rebate reservations. Empty fields match all.
type CappedRebateReservationQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CappedRebateReservationQuery) Matches(item *CappedRebateReservation) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedRebateReservationQuery) Apply(items []*CappedRebateReservation) []*CappedRebateReservation {
	matched := collections.Filter(items, func(candidate *CappedRebateReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedRebateReservations(store CappedRebateReservationStore, query *CappedRebateReservationQuery) []*CappedRebateReservation {
	return query.Apply(store.List())
}

// CappedRebateReservationStep is one step of the capped rebate reservation calculation.
type CappedRebateReservationStep interface {
	Describe() string
	Adjust(item *CappedRebateReservation, value float64) float64
}

type MinimumCappedRebateReservationAdjuster struct {
	Minimum float64
}

var _ CappedRebateReservationStep = (*MinimumCappedRebateReservationAdjuster)(nil)

func (m *MinimumCappedRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedRebateReservationAdjuster) Adjust(item *CappedRebateReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCappedRebateReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedRebateReservationStep = (*TieredCappedRebateReservationAdjuster)(nil)

func (tcrra *TieredCappedRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrra.Bounds))
}

func (tcrra *TieredCappedRebateReservationAdjuster) Adjust(item *CappedRebateReservation, value float64) float64 {
	for index := range len(tcrra.Bounds) {
		if value <= tcrra.Bounds[index] && index < len(tcrra.Rates) {
			return value * tcrra.Rates[index]
		}
	}
	return value
}

type CappedRebateReservationExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ CappedRebateReservationStep = (*CappedRebateReservationExpiresAtOffsetAdjuster)(nil)

func (c *CappedRebateReservationExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", c.Weight)
}

func (c *CappedRebateReservationExpiresAtOffsetAdjuster) Adjust(item *CappedRebateReservation, value float64) float64 {
	return value + float64(item.ExpiresAt)*c.Weight
}

// CappedRebateReservationEngine runs the capped rebate reservation steps in order and keeps a trace of each.
type CappedRebateReservationEngine struct {
	Steps   []CappedRebateReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedRebateReservationEngine) Evaluate(item *CappedRebateReservation) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedRebateReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedRebateReservationEngine) EvaluateAll(items []*CappedRebateReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedRebateReservationEngine() *CappedRebateReservationEngine {
	return &CappedRebateReservationEngine{
		Steps: []CappedRebateReservationStep{
			&MinimumCappedRebateReservationAdjuster{Minimum: 42.3},
			&TieredCappedRebateReservationAdjuster{
				Bounds: []float64{2057.0, 6706.0, 8306.0, 8806.0},
				Rates:  []float64{1.05, 1.02, 1.2, 1.02},
			},
			&CappedRebateReservationExpiresAtOffsetAdjuster{Weight: 0.68},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 90476.0,
	}
}

// CappedRebateReservationReport totals of capped rebate reservations by name.
type CappedRebateReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedRebateReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedRebateReservationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedRebateReservationReport(title string, items []*CappedRebateReservation, clockValue clock.Clock) *CappedRebateReservationReport {
	groups := collections.GroupBy(items, func(entryValue *CappedRebateReservation) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *CappedRebateReservation) float64 { return entryValue.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedRebateReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedRebateReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyCappedRebateReservation names the band a capped rebate reservation score falls in.
func ClassifyCappedRebateReservation(score float64) string {
	if score < 3.5 {
		return "minimal"
	}
	if score < 10.8 {
		return "elevated"
	}
	if score < 91.6 {
		return "critical"
	}
	return "watch"
}

// CappedRebateReservationBudgetFit counts how many amounts fit in a budget of 71198.0, in order.
func CappedRebateReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71198.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedRebateReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
