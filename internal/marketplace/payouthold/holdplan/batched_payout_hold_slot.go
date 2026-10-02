package holdplan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedPayoutHoldSlotStatus where a batched payout hold slot is in its life cycle.
type BatchedPayoutHoldSlotStatus string

const (
	BatchedPayoutHoldSlotStatusPlanned    BatchedPayoutHoldSlotStatus = "planned"
	BatchedPayoutHoldSlotStatusScheduled  BatchedPayoutHoldSlotStatus = "scheduled"
	BatchedPayoutHoldSlotStatusInProgress BatchedPayoutHoldSlotStatus = "in_progress"
	BatchedPayoutHoldSlotStatusCompleted  BatchedPayoutHoldSlotStatus = "completed"
	BatchedPayoutHoldSlotStatusCancelled  BatchedPayoutHoldSlotStatus = "cancelled"
)

// BatchedPayoutHoldSlot is one batched payout hold slot, with what the planners need to act on it.
type BatchedPayoutHoldSlot struct {
	Code            string
	Title           string
	DurationMinutes int
	BatchSize       int
	ContactEmail    string
	Cost            float64
	Amount          float64
	Visible         bool
	EndsAt          int
	Priority        int
	Status          BatchedPayoutHoldSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPayoutHoldSlot) IsTerminal() bool {
	switch b.Status {
	case BatchedPayoutHoldSlotStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedPayoutHoldSlot) CanMoveTo(next BatchedPayoutHoldSlotStatus) bool {
	switch b.Status {
	case BatchedPayoutHoldSlotStatusPlanned:
		switch next {
		case BatchedPayoutHoldSlotStatusInProgress:
			return true
		}
		return false
	case BatchedPayoutHoldSlotStatusScheduled:
		switch next {
		case BatchedPayoutHoldSlotStatusCancelled:
			return true
		}
		return false
	case BatchedPayoutHoldSlotStatusInProgress:
		switch next {
		case BatchedPayoutHoldSlotStatusCancelled:
			return true
		}
		return false
	case BatchedPayoutHoldSlotStatusCompleted:
		switch next {
		case BatchedPayoutHoldSlotStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedPayoutHoldSlot) MoveTo(next BatchedPayoutHoldSlotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched payout hold slot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedPayoutHoldSlot) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Title)
}

func (b *BatchedPayoutHoldSlot) WeightedVolume() float64 {
	return math.Round((float64(b.EndsAt)-b.Cost)*100) / 100
}

func (b *BatchedPayoutHoldSlot) Copy() *BatchedPayoutHoldSlot {
	return &BatchedPayoutHoldSlot{
		Code:            b.Code,
		Title:           b.Title,
		DurationMinutes: b.DurationMinutes,
		BatchSize:       b.BatchSize,
		ContactEmail:    b.ContactEmail,
		Cost:            b.Cost,
		Amount:          b.Amount,
		Visible:         b.Visible,
		EndsAt:          b.EndsAt,
		Priority:        b.Priority,
		Status:          b.Status,
	}
}

func (b *BatchedPayoutHoldSlot) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedPayoutHoldSlot starts a batched payout hold slot in status planned.
func NewBatchedPayoutHoldSlot(code string, title string) *BatchedPayoutHoldSlot {
	return &BatchedPayoutHoldSlot{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		BatchSize:       0,
		ContactEmail:    "",
		Cost:            0.0,
		Amount:          0.0,
		Visible:         false,
		EndsAt:          0,
		Priority:        0,
		Status:          BatchedPayoutHoldSlotStatusPlanned,
	}
}

// BatchedPayoutHoldSlotStore keeps batched payout hold slots by code.
type BatchedPayoutHoldSlotStore interface {
	Find(code string) (*BatchedPayoutHoldSlot, bool)
	Save(item *BatchedPayoutHoldSlot)
	Remove(code string) bool
	List() []*BatchedPayoutHoldSlot
}

// MemoryBatchedPayoutHoldSlotStore keeps records in memory, in the order they were first saved.
type MemoryBatchedPayoutHoldSlotStore struct {
	Items map[string]*BatchedPayoutHoldSlot
	Order []string
}

var _ BatchedPayoutHoldSlotStore = (*MemoryBatchedPayoutHoldSlotStore)(nil)

func (m *MemoryBatchedPayoutHoldSlotStore) Find(code string) (*BatchedPayoutHoldSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedPayoutHoldSlotStore) Save(item *BatchedPayoutHoldSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedPayoutHoldSlotStore) Remove(code string) bool {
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

func (m *MemoryBatchedPayoutHoldSlotStore) List() []*BatchedPayoutHoldSlot {
	out := []*BatchedPayoutHoldSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedPayoutHoldSlotStore() BatchedPayoutHoldSlotStore {
	return &MemoryBatchedPayoutHoldSlotStore{Items: map[string]*BatchedPayoutHoldSlot{}, Order: []string{}}
}

// CachedBatchedPayoutHoldSlotStore serves reads from a short-lived cache in front of another store.
type CachedBatchedPayoutHoldSlotStore struct {
	Inner  BatchedPayoutHoldSlotStore
	Cache  *cache.TTLCache[*BatchedPayoutHoldSlot]
	Hits   int
	Misses int
}

var _ BatchedPayoutHoldSlotStore = (*CachedBatchedPayoutHoldSlotStore)(nil)

func (c *CachedBatchedPayoutHoldSlotStore) Find(code string) (*BatchedPayoutHoldSlot, bool) {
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

func (c *CachedBatchedPayoutHoldSlotStore) Save(item *BatchedPayoutHoldSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedPayoutHoldSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedPayoutHoldSlotStore) List() []*BatchedPayoutHoldSlot {
	return c.Inner.List()
}

func NewCachedBatchedPayoutHoldSlotStore(inner BatchedPayoutHoldSlotStore, ttl int, clockValue clock.Clock) BatchedPayoutHoldSlotStore {
	return &CachedBatchedPayoutHoldSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedPayoutHoldSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedPayoutHoldSlotQuery selects batched payout hold slots. Empty fields match all.
type BatchedPayoutHoldSlotQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (b *BatchedPayoutHoldSlotQuery) Matches(item *BatchedPayoutHoldSlot) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.BatchSize < b.MinBatchSize {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedPayoutHoldSlotQuery) Apply(items []*BatchedPayoutHoldSlot) []*BatchedPayoutHoldSlot {
	matched := collections.Filter(items, func(candidate *BatchedPayoutHoldSlot) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedPayoutHoldSlots(store BatchedPayoutHoldSlotStore, query *BatchedPayoutHoldSlotQuery) []*BatchedPayoutHoldSlot {
	return query.Apply(store.List())
}

// BatchedPayoutHoldSlotModifier is one step of the batched payout hold slot calculation.
type BatchedPayoutHoldSlotModifier interface {
	Describe() string
	Adjust(item *BatchedPayoutHoldSlot, value float64) float64
}

type TieredBatchedPayoutHoldSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedPayoutHoldSlotModifier = (*TieredBatchedPayoutHoldSlotAdjuster)(nil)

func (tbphsa *TieredBatchedPayoutHoldSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbphsa.Bounds))
}

func (tbphsa *TieredBatchedPayoutHoldSlotAdjuster) Adjust(item *BatchedPayoutHoldSlot, value float64) float64 {
	for index := range len(tbphsa.Bounds) {
		if value <= tbphsa.Bounds[index] && index < len(tbphsa.Rates) {
			return value * tbphsa.Rates[index]
		}
	}
	return value
}

type MinimumBatchedPayoutHoldSlotAdjuster struct {
	Minimum float64
}

var _ BatchedPayoutHoldSlotModifier = (*MinimumBatchedPayoutHoldSlotAdjuster)(nil)

func (m *MinimumBatchedPayoutHoldSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedPayoutHoldSlotAdjuster) Adjust(item *BatchedPayoutHoldSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type BatchedPayoutHoldSlotEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ BatchedPayoutHoldSlotModifier = (*BatchedPayoutHoldSlotEndsAtOffsetAdjuster)(nil)

func (b *BatchedPayoutHoldSlotEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", b.Weight)
}

func (b *BatchedPayoutHoldSlotEndsAtOffsetAdjuster) Adjust(item *BatchedPayoutHoldSlot, value float64) float64 {
	return value + float64(item.EndsAt)*b.Weight
}

// BatchedPayoutHoldSlotEngine runs the batched payout hold slot steps in order and keeps a trace of each.
type BatchedPayoutHoldSlotEngine struct {
	Steps   []BatchedPayoutHoldSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedPayoutHoldSlotEngine) Price(item *BatchedPayoutHoldSlot) float64 {
	current := item.WeightedVolume()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedPayoutHoldSlotEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedPayoutHoldSlotEngine) EvaluateAll(items []*BatchedPayoutHoldSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBatchedPayoutHoldSlotEngine() *BatchedPayoutHoldSlotEngine {
	return &BatchedPayoutHoldSlotEngine{
		Steps: []BatchedPayoutHoldSlotModifier{
			&TieredBatchedPayoutHoldSlotAdjuster{
				Bounds: []float64{5144.0, 5215.0, 8358.0, 8645.0},
				Rates:  []float64{1.05, 0.95, 0.87, 1.0},
			},
			&MinimumBatchedPayoutHoldSlotAdjuster{Minimum: 46.0},
			&BatchedPayoutHoldSlotEndsAtOffsetAdjuster{Weight: 1.81},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 12770.6,
	}
}

func BatchedPayoutHoldSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// BatchedPayoutHoldSlotBudgetFit counts how many amounts fit in a budget of 2230.0, in order.
func BatchedPayoutHoldSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2230.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeBatchedPayoutHoldSlotCode puts a batched payout hold slot code in its canonical BPHS- form.
func NormalizeBatchedPayoutHoldSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BPHS-") {
		return clean
	}
	return fmt.Sprintf("BPHS-%v", strings.ReplaceAll(clean, " ", "-"))
}
