// Package mapping holds the rolling outreach mapping records of clienteling's outreach work, and the rules,
// stores, and calculations around them.
package mapping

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

// RollingOutreachMappingStatus where a rolling outreach mapping is in its life cycle.
type RollingOutreachMappingStatus string

const (
	RollingOutreachMappingStatusPlanned    RollingOutreachMappingStatus = "planned"
	RollingOutreachMappingStatusScheduled  RollingOutreachMappingStatus = "scheduled"
	RollingOutreachMappingStatusInProgress RollingOutreachMappingStatus = "in_progress"
	RollingOutreachMappingStatusCompleted  RollingOutreachMappingStatus = "completed"
	RollingOutreachMappingStatusCancelled  RollingOutreachMappingStatus = "cancelled"
)

// RollingOutreachMapping is a rolling outreach mapping as the outreach team keeps it.
type RollingOutreachMapping struct {
	Code      string
	Name      string
	Approved  bool
	ShelfCode string
	EndsAt    int
	Quantity  int
	SKU       string
	Score     float64
	Status    RollingOutreachMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingOutreachMapping) IsTerminal() bool {
	switch r.Status {
	case RollingOutreachMappingStatusCancelled:
		return true
	}
	return false
}

func (r *RollingOutreachMapping) CanMoveTo(next RollingOutreachMappingStatus) bool {
	switch r.Status {
	case RollingOutreachMappingStatusPlanned:
		switch next {
		case RollingOutreachMappingStatusCompleted, RollingOutreachMappingStatusCancelled:
			return true
		}
		return false
	case RollingOutreachMappingStatusScheduled:
		switch next {
		case RollingOutreachMappingStatusInProgress, RollingOutreachMappingStatusCancelled:
			return true
		}
		return false
	case RollingOutreachMappingStatusInProgress:
		switch next {
		case RollingOutreachMappingStatusCompleted:
			return true
		}
		return false
	case RollingOutreachMappingStatusCompleted:
		return next == RollingOutreachMappingStatusCancelled
	}
	return false
}

func (r *RollingOutreachMapping) MoveTo(next RollingOutreachMappingStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling outreach mapping %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RollingOutreachMapping) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingOutreachMapping) NetLoad() float64 {
	return math.Round((float64(r.Quantity)+r.Score)*100) / 100
}

func (r *RollingOutreachMapping) Copy() *RollingOutreachMapping {
	return &RollingOutreachMapping{
		Code:      r.Code,
		Name:      r.Name,
		Approved:  r.Approved,
		ShelfCode: r.ShelfCode,
		EndsAt:    r.EndsAt,
		Quantity:  r.Quantity,
		SKU:       r.SKU,
		Score:     r.Score,
		Status:    r.Status,
	}
}

func (r *RollingOutreachMapping) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingOutreachMapping starts a rolling outreach mapping in status planned.
func NewRollingOutreachMapping(code string, name string) *RollingOutreachMapping {
	return &RollingOutreachMapping{
		Code:      code,
		Name:      name,
		Approved:  false,
		ShelfCode: "",
		EndsAt:    0,
		Quantity:  0,
		SKU:       "",
		Score:     0.0,
		Status:    RollingOutreachMappingStatusPlanned,
	}
}

// RollingOutreachMappingStore keeps rolling outreach mappings by code.
type RollingOutreachMappingStore interface {
	Find(code string) (*RollingOutreachMapping, bool)
	Save(item *RollingOutreachMapping)
	Remove(code string) bool
	List() []*RollingOutreachMapping
}

// MemoryRollingOutreachMappingStore keeps records in memory, in the order they were first saved.
type MemoryRollingOutreachMappingStore struct {
	Items map[string]*RollingOutreachMapping
	Order []string
}

var _ RollingOutreachMappingStore = (*MemoryRollingOutreachMappingStore)(nil)

func (m *MemoryRollingOutreachMappingStore) Find(code string) (*RollingOutreachMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingOutreachMappingStore) Save(item *RollingOutreachMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingOutreachMappingStore) Remove(code string) bool {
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

func (m *MemoryRollingOutreachMappingStore) List() []*RollingOutreachMapping {
	out := []*RollingOutreachMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingOutreachMappingStore() RollingOutreachMappingStore {
	return &MemoryRollingOutreachMappingStore{Items: map[string]*RollingOutreachMapping{}, Order: []string{}}
}

// CachedRollingOutreachMappingStore serves reads from a short-lived cache in front of another store.
type CachedRollingOutreachMappingStore struct {
	Inner  RollingOutreachMappingStore
	Cache  *cache.TTLCache[*RollingOutreachMapping]
	Hits   int
	Misses int
}

var _ RollingOutreachMappingStore = (*CachedRollingOutreachMappingStore)(nil)

func (c *CachedRollingOutreachMappingStore) Find(code string) (*RollingOutreachMapping, bool) {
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

func (c *CachedRollingOutreachMappingStore) Save(item *RollingOutreachMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingOutreachMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingOutreachMappingStore) List() []*RollingOutreachMapping {
	return c.Inner.List()
}

func NewCachedRollingOutreachMappingStore(inner RollingOutreachMappingStore, ttl int, clockValue clock.Clock) RollingOutreachMappingStore {
	return &CachedRollingOutreachMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingOutreachMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingOutreachMappingQuery selects rolling outreach mappings. Empty fields match all.
type RollingOutreachMappingQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (r *RollingOutreachMappingQuery) Matches(item *RollingOutreachMapping) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.EndsAt < r.MinEndsAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingOutreachMappingQuery) Apply(items []*RollingOutreachMapping) []*RollingOutreachMapping {
	matched := collections.Filter(items, func(candidate *RollingOutreachMapping) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingOutreachMappings(store RollingOutreachMappingStore, query *RollingOutreachMappingQuery) []*RollingOutreachMapping {
	return query.Apply(store.List())
}

// RollingOutreachMappingAdjuster is one step of the rolling outreach mapping calculation.
type RollingOutreachMappingAdjuster interface {
	Describe() string
	Adjust(item *RollingOutreachMapping, value float64) float64
}

type MinimumRollingOutreachMappingAdjuster struct {
	Minimum float64
}

var _ RollingOutreachMappingAdjuster = (*MinimumRollingOutreachMappingAdjuster)(nil)

func (m *MinimumRollingOutreachMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingOutreachMappingAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingRollingOutreachMappingAdjuster struct {
	Step float64
}

var _ RollingOutreachMappingAdjuster = (*RoundingRollingOutreachMappingAdjuster)(nil)

func (r *RoundingRollingOutreachMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingOutreachMappingAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRollingOutreachMappingAdjuster struct {
	Percent float64
}

var _ RollingOutreachMappingAdjuster = (*PercentRollingOutreachMappingAdjuster)(nil)

func (p *PercentRollingOutreachMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingOutreachMappingAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RollingOutreachMappingScoreOffsetAdjuster struct {
	Weight float64
}

var _ RollingOutreachMappingAdjuster = (*RollingOutreachMappingScoreOffsetAdjuster)(nil)

func (r *RollingOutreachMappingScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", r.Weight)
}

func (r *RollingOutreachMappingScoreOffsetAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	return value + item.Score*r.Weight
}

type CapRollingOutreachMappingAdjuster struct {
	Cap float64
}

var _ RollingOutreachMappingAdjuster = (*CapRollingOutreachMappingAdjuster)(nil)

func (c *CapRollingOutreachMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingOutreachMappingAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRollingOutreachMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingOutreachMappingAdjuster = (*TieredRollingOutreachMappingAdjuster)(nil)

func (troma *TieredRollingOutreachMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(troma.Bounds))
}

func (troma *TieredRollingOutreachMappingAdjuster) Adjust(item *RollingOutreachMapping, value float64) float64 {
	for index := range len(troma.Bounds) {
		if value <= troma.Bounds[index] && index < len(troma.Rates) {
			return value * troma.Rates[index]
		}
	}
	return value
}

// RollingOutreachMappingEngine runs the rolling outreach mapping steps in order and keeps a trace of each.
type RollingOutreachMappingEngine struct {
	Steps   []RollingOutreachMappingAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingOutreachMappingEngine) Compute(item *RollingOutreachMapping) float64 {
	current := item.NetLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingOutreachMappingEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingOutreachMappingEngine) EvaluateAll(items []*RollingOutreachMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingOutreachMappingEngine() *RollingOutreachMappingEngine {
	return &RollingOutreachMappingEngine{
		Steps: []RollingOutreachMappingAdjuster{
			&MinimumRollingOutreachMappingAdjuster{Minimum: 7.0},
			&RoundingRollingOutreachMappingAdjuster{Step: 1.0},
			&PercentRollingOutreachMappingAdjuster{Percent: -8.0},
			&RollingOutreachMappingScoreOffsetAdjuster{Weight: 0.69},
			&CapRollingOutreachMappingAdjuster{Cap: 21988.0},
			&TieredRollingOutreachMappingAdjuster{
				Bounds: []float64{768.0, 4196.0, 6185.0, 6418.0},
				Rates:  []float64{1.18, 1.11, 0.94, 1.06},
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 50975.0,
	}
}

func MergeRollingOutreachMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRollingOutreachMappingCode puts a rolling outreach mapping code in its canonical ROM- form.
func NormalizeRollingOutreachMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ROM-") {
		return clean
	}
	return fmt.Sprintf("ROM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RollingOutreachMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
