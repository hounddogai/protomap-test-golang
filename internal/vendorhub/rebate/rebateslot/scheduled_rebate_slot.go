// Package rebateslot holds the scheduled rebate slot records of vendorhub's rebate work, and the rules,
// stores, and calculations around them.
package rebateslot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledRebateSlotStatus where a scheduled rebate slot is in its life cycle.
type ScheduledRebateSlotStatus string

const (
	ScheduledRebateSlotStatusDraft     ScheduledRebateSlotStatus = "draft"
	ScheduledRebateSlotStatusPending   ScheduledRebateSlotStatus = "pending"
	ScheduledRebateSlotStatusActive    ScheduledRebateSlotStatus = "active"
	ScheduledRebateSlotStatusSuspended ScheduledRebateSlotStatus = "suspended"
	ScheduledRebateSlotStatusClosed    ScheduledRebateSlotStatus = "closed"
)

// ScheduledRebateSlot is the record of a scheduled rebate slot and its current status.
type ScheduledRebateSlot struct {
	Code         string
	Label        string
	Active       bool
	ContactEmail string
	VendorID     string
	Quantity     int
	Status       ScheduledRebateSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledRebateSlot) IsTerminal() bool {
	switch s.Status {
	case ScheduledRebateSlotStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledRebateSlot) CanMoveTo(next ScheduledRebateSlotStatus) bool {
	switch s.Status {
	case ScheduledRebateSlotStatusDraft:
		switch next {
		case ScheduledRebateSlotStatusSuspended, ScheduledRebateSlotStatusClosed:
			return true
		}
		return false
	case ScheduledRebateSlotStatusPending:
		return next == ScheduledRebateSlotStatusSuspended || next == ScheduledRebateSlotStatusClosed
	case ScheduledRebateSlotStatusActive:
		switch next {
		case ScheduledRebateSlotStatusClosed:
			return true
		}
		return false
	case ScheduledRebateSlotStatusSuspended:
		switch next {
		case ScheduledRebateSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledRebateSlot) MoveTo(next ScheduledRebateSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled rebate slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledRebateSlot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *ScheduledRebateSlot) MeasuredValue() float64 {
	return float64(s.Quantity)
}

func (s *ScheduledRebateSlot) Copy() *ScheduledRebateSlot {
	return &ScheduledRebateSlot{
		Code:         s.Code,
		Label:        s.Label,
		Active:       s.Active,
		ContactEmail: s.ContactEmail,
		VendorID:     s.VendorID,
		Quantity:     s.Quantity,
		Status:       s.Status,
	}
}

func (s *ScheduledRebateSlot) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledRebateSlot starts a scheduled rebate slot in status draft.
func NewScheduledRebateSlot(code string, label string) *ScheduledRebateSlot {
	return &ScheduledRebateSlot{
		Code:         code,
		Label:        label,
		Active:       false,
		ContactEmail: "",
		VendorID:     "",
		Quantity:     0,
		Status:       ScheduledRebateSlotStatusDraft,
	}
}

// ScheduledRebateSlotStore keeps scheduled rebate slots by code.
type ScheduledRebateSlotStore interface {
	Find(code string) (*ScheduledRebateSlot, bool)
	Save(item *ScheduledRebateSlot)
	Remove(code string) bool
	List() []*ScheduledRebateSlot
}

// MemoryScheduledRebateSlotStore keeps records in memory, in the order they were first saved.
type MemoryScheduledRebateSlotStore struct {
	Items map[string]*ScheduledRebateSlot
	Order []string
}

var _ ScheduledRebateSlotStore = (*MemoryScheduledRebateSlotStore)(nil)

func (m *MemoryScheduledRebateSlotStore) Find(code string) (*ScheduledRebateSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledRebateSlotStore) Save(item *ScheduledRebateSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledRebateSlotStore) Remove(code string) bool {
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

func (m *MemoryScheduledRebateSlotStore) List() []*ScheduledRebateSlot {
	out := []*ScheduledRebateSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledRebateSlotStore() ScheduledRebateSlotStore {
	return &MemoryScheduledRebateSlotStore{Items: map[string]*ScheduledRebateSlot{}, Order: []string{}}
}

// CachedScheduledRebateSlotStore serves reads from a short-lived cache in front of another store.
type CachedScheduledRebateSlotStore struct {
	Inner  ScheduledRebateSlotStore
	Cache  *cache.TTLCache[*ScheduledRebateSlot]
	Hits   int
	Misses int
}

var _ ScheduledRebateSlotStore = (*CachedScheduledRebateSlotStore)(nil)

func (c *CachedScheduledRebateSlotStore) Find(code string) (*ScheduledRebateSlot, bool) {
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

func (c *CachedScheduledRebateSlotStore) Save(item *ScheduledRebateSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledRebateSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledRebateSlotStore) List() []*ScheduledRebateSlot {
	return c.Inner.List()
}

func NewCachedScheduledRebateSlotStore(inner ScheduledRebateSlotStore, ttl int, clockValue clock.Clock) ScheduledRebateSlotStore {
	return &CachedScheduledRebateSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledRebateSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledRebateSlotQuery selects scheduled rebate slots. Empty fields match all.
type ScheduledRebateSlotQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *ScheduledRebateSlotQuery) Matches(item *ScheduledRebateSlot) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Quantity < s.MinQuantity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledRebateSlotQuery) Apply(items []*ScheduledRebateSlot) []*ScheduledRebateSlot {
	matched := collections.Filter(items, func(candidate *ScheduledRebateSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledRebateSlots(store ScheduledRebateSlotStore, query *ScheduledRebateSlotQuery) []*ScheduledRebateSlot {
	return query.Apply(store.List())
}

// ScheduledRebateSlotModifier is one step of the scheduled rebate slot calculation.
type ScheduledRebateSlotModifier interface {
	Describe() string
	Adjust(item *ScheduledRebateSlot, value float64) float64
}

type FlaggedScheduledRebateSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledRebateSlotModifier = (*FlaggedScheduledRebateSlotAdjuster)(nil)

func (f *FlaggedScheduledRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledRebateSlotAdjuster) Adjust(item *ScheduledRebateSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingScheduledRebateSlotAdjuster struct {
	Step float64
}

var _ ScheduledRebateSlotModifier = (*RoundingScheduledRebateSlotAdjuster)(nil)

func (r *RoundingScheduledRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledRebateSlotAdjuster) Adjust(item *ScheduledRebateSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ScheduledRebateSlotQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledRebateSlotModifier = (*ScheduledRebateSlotQuantityOffsetAdjuster)(nil)

func (s *ScheduledRebateSlotQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", s.Weight)
}

func (s *ScheduledRebateSlotQuantityOffsetAdjuster) Adjust(item *ScheduledRebateSlot, value float64) float64 {
	return value + float64(item.Quantity)*s.Weight
}

type CapScheduledRebateSlotAdjuster struct {
	Cap float64
}

var _ ScheduledRebateSlotModifier = (*CapScheduledRebateSlotAdjuster)(nil)

func (c *CapScheduledRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledRebateSlotAdjuster) Adjust(item *ScheduledRebateSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredScheduledRebateSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledRebateSlotModifier = (*TieredScheduledRebateSlotAdjuster)(nil)

func (tsrsa *TieredScheduledRebateSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrsa.Bounds))
}

func (tsrsa *TieredScheduledRebateSlotAdjuster) Adjust(item *ScheduledRebateSlot, value float64) float64 {
	for index := range len(tsrsa.Bounds) {
		if value <= tsrsa.Bounds[index] && index < len(tsrsa.Rates) {
			return value * tsrsa.Rates[index]
		}
	}
	return value
}

// ScheduledRebateSlotEngine runs the scheduled rebate slot steps in order and keeps a trace of each.
type ScheduledRebateSlotEngine struct {
	Steps   []ScheduledRebateSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledRebateSlotEngine) Price(item *ScheduledRebateSlot) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledRebateSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledRebateSlotEngine) EvaluateAll(items []*ScheduledRebateSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledRebateSlotEngine(flagsValue *flags.Registry) *ScheduledRebateSlotEngine {
	return &ScheduledRebateSlotEngine{
		Steps: []ScheduledRebateSlotModifier{
			&FlaggedScheduledRebateSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-rebate-slot-scheduled",
				Percent: 2.9,
			},
			&RoundingScheduledRebateSlotAdjuster{Step: 0.1},
			&ScheduledRebateSlotQuantityOffsetAdjuster{Weight: 0.78},
			&CapScheduledRebateSlotAdjuster{Cap: 21119.0},
			&TieredScheduledRebateSlotAdjuster{
				Bounds: []float64{87.0, 5186.0, 9947.0},
				Rates:  []float64{1.15, 0.82, 0.8},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 16880.4,
	}
}

// ScheduledRebateSlotView how screens and exports show a scheduled rebate slot.
type ScheduledRebateSlotView struct {
	Code         string
	Label        string
	ActiveText   string
	ContactEmail string
	VendorID     string
	Quantity     string
	StatusLabel  string
}

func ToScheduledRebateSlotView(item *ScheduledRebateSlot) *ScheduledRebateSlotView {
	return &ScheduledRebateSlotView{
		Code:         text.Truncate(item.Code, 80),
		Label:        item.Label,
		ActiveText:   fmt.Sprintf("%v", item.Active),
		ContactEmail: item.ContactEmail,
		VendorID:     item.VendorID,
		Quantity:     strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledRebateSlotViews(items []*ScheduledRebateSlot) []*ScheduledRebateSlotView {
	views := []*ScheduledRebateSlotView{}
	for _, item := range items {
		views = append(views, ToScheduledRebateSlotView(item))
	}
	return views
}

func SumScheduledRebateSlotView(view *ScheduledRebateSlotView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

func ScheduledRebateSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ScheduledRebateSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeScheduledRebateSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
