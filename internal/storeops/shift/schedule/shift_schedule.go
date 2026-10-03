// Package schedule holds the shift schedule records of storeops's shift work, and the rules, stores, and
// calculations around them.
package schedule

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

// ShiftScheduleStatus where a shift schedule is in its life cycle.
type ShiftScheduleStatus string

const (
	ShiftScheduleStatusIdle     ShiftScheduleStatus = "idle"
	ShiftScheduleStatusWarming  ShiftScheduleStatus = "warming"
	ShiftScheduleStatusReady    ShiftScheduleStatus = "ready"
	ShiftScheduleStatusDraining ShiftScheduleStatus = "draining"
	ShiftScheduleStatusStopped  ShiftScheduleStatus = "stopped"
)

// ShiftSchedule is a shift schedule. Its code is unique within a tenant.
type ShiftSchedule struct {
	Code      string
	Label     string
	Rate      float64
	Weight    float64
	Margin    float64
	Attempts  int
	Priority  int
	PromoCode string
	Capacity  int
	Version   int
	Status    ShiftScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftSchedule) IsTerminal() bool {
	switch s.Status {
	case ShiftScheduleStatusStopped:
		return true
	}
	return false
}

func (s *ShiftSchedule) CanMoveTo(next ShiftScheduleStatus) bool {
	switch s.Status {
	case ShiftScheduleStatusIdle:
		switch next {
		case ShiftScheduleStatusDraining:
			return true
		}
		return false
	case ShiftScheduleStatusWarming:
		switch next {
		case ShiftScheduleStatusReady, ShiftScheduleStatusStopped:
			return true
		}
		return false
	case ShiftScheduleStatusReady:
		return next == ShiftScheduleStatusDraining
	case ShiftScheduleStatusDraining:
		switch next {
		case ShiftScheduleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftSchedule) MoveTo(next ShiftScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *ShiftSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShiftSchedule) AdjustedTotal() float64 {
	return math.Round((float64(s.Priority)+float64(s.Capacity))*100) / 100
}

func (s *ShiftSchedule) Copy() *ShiftSchedule {
	return &ShiftSchedule{
		Code:      s.Code,
		Label:     s.Label,
		Rate:      s.Rate,
		Weight:    s.Weight,
		Margin:    s.Margin,
		Attempts:  s.Attempts,
		Priority:  s.Priority,
		PromoCode: s.PromoCode,
		Capacity:  s.Capacity,
		Version:   s.Version,
		Status:    s.Status,
	}
}

func (s *ShiftSchedule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShiftSchedule starts a shift schedule in status idle.
func NewShiftSchedule(code string, label string) *ShiftSchedule {
	return &ShiftSchedule{
		Code:      code,
		Label:     label,
		Rate:      0.0,
		Weight:    0.0,
		Margin:    0.0,
		Attempts:  0,
		Priority:  0,
		PromoCode: "",
		Capacity:  0,
		Version:   0,
		Status:    ShiftScheduleStatusIdle,
	}
}

// ShiftScheduleRule is a rule a shift schedule must pass. Check returns its problems, or none.
type ShiftScheduleRule interface {
	Check(item *ShiftSchedule) []string
}

type ShiftScheduleCodePrefixRule struct {
	Prefix string
}

var _ ShiftScheduleRule = (*ShiftScheduleCodePrefixRule)(nil)

func (s *ShiftScheduleCodePrefixRule) Check(item *ShiftSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftScheduleWeightRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftScheduleRule = (*ShiftScheduleWeightRangeRule)(nil)

func (s *ShiftScheduleWeightRangeRule) Check(item *ShiftSchedule) []string {
	value := item.Weight
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftSchedulePromoCodeLengthRule struct {
	MaxLength int
}

var _ ShiftScheduleRule = (*ShiftSchedulePromoCodeLengthRule)(nil)

func (s *ShiftSchedulePromoCodeLengthRule) Check(item *ShiftSchedule) []string {
	size := len(item.PromoCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftScheduleValidator runs every rule of a shift schedule.
type ShiftScheduleValidator struct {
	Rules []ShiftScheduleRule
}

func (s *ShiftScheduleValidator) Validate(item *ShiftSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftScheduleValidator) RequireValid(item *ShiftSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftScheduleValidator) ValidateAll(items []*ShiftSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftScheduleValidator() *ShiftScheduleValidator {
	return &ShiftScheduleValidator{
		Rules: []ShiftScheduleRule{
			&ShiftScheduleCodePrefixRule{Prefix: "OPS"},
			&ShiftScheduleWeightRangeRule{Min: 3.5, Max: 659.7},
			&ShiftSchedulePromoCodeLengthRule{MaxLength: 64},
		},
	}
}

// ShiftScheduleStore keeps shift schedules by code.
type ShiftScheduleStore interface {
	Find(code string) (*ShiftSchedule, bool)
	Save(item *ShiftSchedule)
	Remove(code string) bool
	List() []*ShiftSchedule
}

// MemoryShiftScheduleStore keeps records in memory, in the order they were first saved.
type MemoryShiftScheduleStore struct {
	Items map[string]*ShiftSchedule
	Order []string
}

var _ ShiftScheduleStore = (*MemoryShiftScheduleStore)(nil)

func (m *MemoryShiftScheduleStore) Find(code string) (*ShiftSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftScheduleStore) Save(item *ShiftSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftScheduleStore) Remove(code string) bool {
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

func (m *MemoryShiftScheduleStore) List() []*ShiftSchedule {
	out := []*ShiftSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftScheduleStore() ShiftScheduleStore {
	return &MemoryShiftScheduleStore{Items: map[string]*ShiftSchedule{}, Order: []string{}}
}

// CachedShiftScheduleStore serves reads from a short-lived cache in front of another store.
type CachedShiftScheduleStore struct {
	Inner  ShiftScheduleStore
	Cache  *cache.TTLCache[*ShiftSchedule]
	Hits   int
	Misses int
}

var _ ShiftScheduleStore = (*CachedShiftScheduleStore)(nil)

func (c *CachedShiftScheduleStore) Find(code string) (*ShiftSchedule, bool) {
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

func (c *CachedShiftScheduleStore) Save(item *ShiftSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftScheduleStore) List() []*ShiftSchedule {
	return c.Inner.List()
}

func NewCachedShiftScheduleStore(inner ShiftScheduleStore, ttl int, clockValue clock.Clock) ShiftScheduleStore {
	return &CachedShiftScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftScheduleQuery selects shift schedules. Empty fields match all.
type ShiftScheduleQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *ShiftScheduleQuery) Matches(item *ShiftSchedule) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftScheduleQuery) Apply(items []*ShiftSchedule) []*ShiftSchedule {
	matched := collections.Filter(items, func(candidate *ShiftSchedule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftSchedules(store ShiftScheduleStore, query *ShiftScheduleQuery) []*ShiftSchedule {
	return query.Apply(store.List())
}

// ShiftScheduleModifier is one step of the shift schedule calculation.
type ShiftScheduleModifier interface {
	Describe() string
	Adjust(item *ShiftSchedule, value float64) float64
}

type PercentShiftScheduleAdjuster struct {
	Percent float64
}

var _ ShiftScheduleModifier = (*PercentShiftScheduleAdjuster)(nil)

func (p *PercentShiftScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftScheduleAdjuster) Adjust(item *ShiftSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShiftScheduleAdjuster struct {
	Minimum float64
}

var _ ShiftScheduleModifier = (*MinimumShiftScheduleAdjuster)(nil)

func (m *MinimumShiftScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftScheduleAdjuster) Adjust(item *ShiftSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedShiftScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftScheduleModifier = (*FlaggedShiftScheduleAdjuster)(nil)

func (f *FlaggedShiftScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftScheduleAdjuster) Adjust(item *ShiftSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ShiftScheduleEngine runs the shift schedule steps in order and keeps a trace of each.
type ShiftScheduleEngine struct {
	Steps   []ShiftScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftScheduleEngine) Evaluate(item *ShiftSchedule) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftScheduleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftScheduleEngine) EvaluateAll(items []*ShiftSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShiftScheduleEngine(flagsValue *flags.Registry) *ShiftScheduleEngine {
	return &ShiftScheduleEngine{
		Steps: []ShiftScheduleModifier{
			&PercentShiftScheduleAdjuster{Percent: -22.8},
			&MinimumShiftScheduleAdjuster{Minimum: 17.1},
			&FlaggedShiftScheduleAdjuster{Flags: flagsValue, Flag: "shift-schedule-global", Percent: 4.5},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 62510.0,
	}
}

func MergeShiftScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyShiftSchedule names the band a shift schedule score falls in.
func ClassifyShiftSchedule(score float64) string {
	if score < 11.1 {
		return "watch"
	}
	if score < 31.8 {
		return "ok"
	}
	if score < 48.1 {
		return "low"
	}
	return "critical"
}

func ShiftScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
