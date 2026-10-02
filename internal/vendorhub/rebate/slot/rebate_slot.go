// Package slot holds the rebate slot records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package slot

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

// RebateSlotStatus where a rebate slot is in its life cycle.
type RebateSlotStatus string

const (
	RebateSlotStatusProposed  RebateSlotStatus = "proposed"
	RebateSlotStatusApproved  RebateSlotStatus = "approved"
	RebateSlotStatusRejected  RebateSlotStatus = "rejected"
	RebateSlotStatusWithdrawn RebateSlotStatus = "withdrawn"
)

// RebateSlot is a rebate slot. Its code is unique within a tenant.
type RebateSlot struct {
	Code         string
	Title        string
	Threshold    float64
	BasketSize   int
	LeadTimeDays int
	Description  string
	PromoCode    string
	Status       RebateSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateSlot) IsTerminal() bool {
	switch r.Status {
	case RebateSlotStatusWithdrawn:
		return true
	}
	return false
}

func (r *RebateSlot) CanMoveTo(next RebateSlotStatus) bool {
	switch r.Status {
	case RebateSlotStatusProposed:
		return next == RebateSlotStatusApproved || next == RebateSlotStatusWithdrawn
	case RebateSlotStatusApproved:
		return next == RebateSlotStatusRejected || next == RebateSlotStatusWithdrawn
	case RebateSlotStatusRejected:
		return next == RebateSlotStatusWithdrawn
	}
	return false
}

func (r *RebateSlot) MoveTo(next RebateSlotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate slot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateSlot) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RebateSlot) NetExposure() float64 {
	return math.Round(float64(r.BasketSize)*float64(r.LeadTimeDays)*100) / 100
}

func (r *RebateSlot) Copy() *RebateSlot {
	return &RebateSlot{
		Code:         r.Code,
		Title:        r.Title,
		Threshold:    r.Threshold,
		BasketSize:   r.BasketSize,
		LeadTimeDays: r.LeadTimeDays,
		Description:  r.Description,
		PromoCode:    r.PromoCode,
		Status:       r.Status,
	}
}

func (r *RebateSlot) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateSlot starts a rebate slot in status proposed.
func NewRebateSlot(code string, title string) *RebateSlot {
	return &RebateSlot{
		Code:         code,
		Title:        title,
		Threshold:    0.0,
		BasketSize:   0,
		LeadTimeDays: 0,
		Description:  "",
		PromoCode:    "",
		Status:       RebateSlotStatusProposed,
	}
}

// RebateSlotStore keeps rebate slots by code.
type RebateSlotStore interface {
	Find(code string) (*RebateSlot, bool)
	Save(item *RebateSlot)
	Remove(code string) bool
	List() []*RebateSlot
}

// MemoryRebateSlotStore keeps records in memory, in the order they were first saved.
type MemoryRebateSlotStore struct {
	Items map[string]*RebateSlot
	Order []string
}

var _ RebateSlotStore = (*MemoryRebateSlotStore)(nil)

func (m *MemoryRebateSlotStore) Find(code string) (*RebateSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateSlotStore) Save(item *RebateSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateSlotStore) Remove(code string) bool {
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

func (m *MemoryRebateSlotStore) List() []*RebateSlot {
	out := []*RebateSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateSlotStore() RebateSlotStore {
	return &MemoryRebateSlotStore{Items: map[string]*RebateSlot{}, Order: []string{}}
}

// CachedRebateSlotStore serves reads from a short-lived cache in front of another store.
type CachedRebateSlotStore struct {
	Inner  RebateSlotStore
	Cache  *cache.TTLCache[*RebateSlot]
	Hits   int
	Misses int
}

var _ RebateSlotStore = (*CachedRebateSlotStore)(nil)

func (c *CachedRebateSlotStore) Find(code string) (*RebateSlot, bool) {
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

func (c *CachedRebateSlotStore) Save(item *RebateSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateSlotStore) List() []*RebateSlot {
	return c.Inner.List()
}

func NewCachedRebateSlotStore(inner RebateSlotStore, ttl int, clockValue clock.Clock) RebateSlotStore {
	return &CachedRebateSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateSlotQuery selects rebate slots. Empty fields match all.
type RebateSlotQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (r *RebateSlotQuery) Matches(item *RebateSlot) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Threshold < r.MinThreshold {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateSlotQuery) Apply(items []*RebateSlot) []*RebateSlot {
	matched := collections.Filter(items, func(candidate *RebateSlot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateSlots(store RebateSlotStore, query *RebateSlotQuery) []*RebateSlot {
	return query.Apply(store.List())
}

// RebateSlotAdjuster is one step of the rebate slot calculation.
type RebateSlotAdjuster interface {
	Describe() string
	Adjust(item *RebateSlot, value float64) float64
}

type RoundingRebateSlotAdjuster struct {
	Step float64
}

var _ RebateSlotAdjuster = (*RoundingRebateSlotAdjuster)(nil)

func (r *RoundingRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateSlotAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumRebateSlotAdjuster struct {
	Minimum float64
}

var _ RebateSlotAdjuster = (*MinimumRebateSlotAdjuster)(nil)

func (m *MinimumRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateSlotAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RebateSlotBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ RebateSlotAdjuster = (*RebateSlotBasketSizeOffsetAdjuster)(nil)

func (r *RebateSlotBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", r.Weight)
}

func (r *RebateSlotBasketSizeOffsetAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	return value + float64(item.BasketSize)*r.Weight
}

type FlaggedRebateSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateSlotAdjuster = (*FlaggedRebateSlotAdjuster)(nil)

func (f *FlaggedRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateSlotAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentRebateSlotAdjuster struct {
	Percent float64
}

var _ RebateSlotAdjuster = (*PercentRebateSlotAdjuster)(nil)

func (p *PercentRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateSlotAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleRebateSlotAdjuster struct {
	Factors map[string]float64
}

var _ RebateSlotAdjuster = (*TitleRebateSlotAdjuster)(nil)

func (trsa *TitleRebateSlotAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleRebateSlotAdjuster) Adjust(item *RebateSlot, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebateSlotEngine runs the rebate slot steps in order and keeps a trace of each.
type RebateSlotEngine struct {
	Steps   []RebateSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateSlotEngine) Compute(item *RebateSlot) float64 {
	current := item.NetExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateSlotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateSlotEngine) EvaluateAll(items []*RebateSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRebateSlotEngine(flagsValue *flags.Registry) *RebateSlotEngine {
	return &RebateSlotEngine{
		Steps: []RebateSlotAdjuster{
			&RoundingRebateSlotAdjuster{Step: 1.0},
			&MinimumRebateSlotAdjuster{Minimum: 0.6},
			&RebateSlotBasketSizeOffsetAdjuster{Weight: 0.21},
			&FlaggedRebateSlotAdjuster{Flags: flagsValue, Flag: "rebate-slot-adaptive", Percent: 9.4},
			&PercentRebateSlotAdjuster{Percent: 7.4},
			&TitleRebateSlotAdjuster{Factors: map[string]float64{"online": 0.79}},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 57542.7,
	}
}

func RebateSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRebateSlot names the band a rebate slot score falls in.
func ClassifyRebateSlot(score float64) string {
	if score < 14.7 {
		return "medium"
	}
	if score < 29.4 {
		return "minimal"
	}
	if score < 92.1 {
		return "ok"
	}
	if score < 94.1 {
		return "watch"
	}
	return "low"
}

func MergeRebateSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RebateSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
