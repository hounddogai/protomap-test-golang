package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelRollupStatus where a funnel rollup is in its life cycle.
type FunnelRollupStatus string

const (
	FunnelRollupStatusDraft     FunnelRollupStatus = "draft"
	FunnelRollupStatusPending   FunnelRollupStatus = "pending"
	FunnelRollupStatusActive    FunnelRollupStatus = "active"
	FunnelRollupStatusSuspended FunnelRollupStatus = "suspended"
	FunnelRollupStatusClosed    FunnelRollupStatus = "closed"
)

// FunnelRollup is one funnel rollup, with what the planners need to act on it.
type FunnelRollup struct {
	Code       string
	Name       string
	Ceiling    float64
	Timezone   string
	Attempts   int
	Threshold  float64
	Phone      string
	Aisle      string
	Quantity   int
	MarginRate float64
	Status     FunnelRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelRollup) IsTerminal() bool {
	switch f.Status {
	case FunnelRollupStatusClosed:
		return true
	}
	return false
}

func (f *FunnelRollup) CanMoveTo(next FunnelRollupStatus) bool {
	switch f.Status {
	case FunnelRollupStatusDraft:
		switch next {
		case FunnelRollupStatusActive, FunnelRollupStatusSuspended:
			return true
		}
		return false
	case FunnelRollupStatusPending:
		return next == FunnelRollupStatusActive
	case FunnelRollupStatusActive:
		return next == FunnelRollupStatusSuspended || next == FunnelRollupStatusClosed
	case FunnelRollupStatusSuspended:
		switch next {
		case FunnelRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelRollup) MoveTo(next FunnelRollupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel rollup %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelRollup) Label() string {
	return fmt.Sprintf("%v %v", "funnel rollup", f.Code)
}

func (f *FunnelRollup) AdjustedExposure() float64 {
	return math.Round((float64(f.Quantity)-f.MarginRate)*100) / 100
}

func (f *FunnelRollup) Copy() *FunnelRollup {
	return &FunnelRollup{
		Code:       f.Code,
		Name:       f.Name,
		Ceiling:    f.Ceiling,
		Timezone:   f.Timezone,
		Attempts:   f.Attempts,
		Threshold:  f.Threshold,
		Phone:      f.Phone,
		Aisle:      f.Aisle,
		Quantity:   f.Quantity,
		MarginRate: f.MarginRate,
		Status:     f.Status,
	}
}

func (f *FunnelRollup) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFunnelRollup starts a funnel rollup in status draft.
func NewFunnelRollup(code string, name string) *FunnelRollup {
	return &FunnelRollup{
		Code:       code,
		Name:       name,
		Ceiling:    0.0,
		Timezone:   "",
		Attempts:   0,
		Threshold:  0.0,
		Phone:      "",
		Aisle:      "",
		Quantity:   0,
		MarginRate: 0.0,
		Status:     FunnelRollupStatusDraft,
	}
}

// FunnelRollupRule is a rule a funnel rollup must pass. Check returns its problems, or none.
type FunnelRollupRule interface {
	Check(item *FunnelRollup) []string
}

type FunnelRollupThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelRollupRule = (*FunnelRollupThresholdRangeRule)(nil)

func (f *FunnelRollupThresholdRangeRule) Check(item *FunnelRollup) []string {
	value := item.Threshold
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelRollupCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelRollupRule = (*FunnelRollupCeilingRangeRule)(nil)

func (f *FunnelRollupCeilingRangeRule) Check(item *FunnelRollup) []string {
	value := item.Ceiling
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelRollupRequiredPhoneRule struct {
	Message string
}

var _ FunnelRollupRule = (*FunnelRollupRequiredPhoneRule)(nil)

func (f *FunnelRollupRequiredPhoneRule) Check(item *FunnelRollup) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelRollupAllowedCodeRule struct {
	Allowed []string
}

var _ FunnelRollupRule = (*FunnelRollupAllowedCodeRule)(nil)

func (f *FunnelRollupAllowedCodeRule) Check(item *FunnelRollup) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

// FunnelRollupValidator runs every rule of a funnel rollup.
type FunnelRollupValidator struct {
	Rules []FunnelRollupRule
}

func (f *FunnelRollupValidator) Validate(item *FunnelRollup) []string {
	problems := []string{}
	for _, ruleValue := range f.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelRollupValidator) RequireValid(item *FunnelRollup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelRollupValidator) ValidateAll(items []*FunnelRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelRollupValidator() *FunnelRollupValidator {
	return &FunnelRollupValidator{
		Rules: []FunnelRollupRule{
			&FunnelRollupThresholdRangeRule{Min: 6.0, Max: 3255.8},
			&FunnelRollupCeilingRangeRule{Min: 6.9, Max: 4426.4},
			&FunnelRollupRequiredPhoneRule{Message: "funnel rollup needs this field"},
			&FunnelRollupAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// FunnelRollupStore keeps funnel rollups by code.
type FunnelRollupStore interface {
	Find(code string) (*FunnelRollup, bool)
	Save(item *FunnelRollup)
	Remove(code string) bool
	List() []*FunnelRollup
}

// MemoryFunnelRollupStore keeps records in memory, in the order they were first saved.
type MemoryFunnelRollupStore struct {
	Items map[string]*FunnelRollup
	Order []string
}

var _ FunnelRollupStore = (*MemoryFunnelRollupStore)(nil)

func (m *MemoryFunnelRollupStore) Find(code string) (*FunnelRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelRollupStore) Save(item *FunnelRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelRollupStore) Remove(code string) bool {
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

func (m *MemoryFunnelRollupStore) List() []*FunnelRollup {
	out := []*FunnelRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelRollupStore() FunnelRollupStore {
	return &MemoryFunnelRollupStore{Items: map[string]*FunnelRollup{}, Order: []string{}}
}

// CachedFunnelRollupStore serves reads from a short-lived cache in front of another store.
type CachedFunnelRollupStore struct {
	Inner  FunnelRollupStore
	Cache  *cache.TTLCache[*FunnelRollup]
	Hits   int
	Misses int
}

var _ FunnelRollupStore = (*CachedFunnelRollupStore)(nil)

func (c *CachedFunnelRollupStore) Find(code string) (*FunnelRollup, bool) {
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

func (c *CachedFunnelRollupStore) Save(item *FunnelRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelRollupStore) List() []*FunnelRollup {
	return c.Inner.List()
}

func NewCachedFunnelRollupStore(inner FunnelRollupStore, ttl int, clockValue clock.Clock) FunnelRollupStore {
	return &CachedFunnelRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelRollupQuery selects funnel rollups. Empty fields match all.
type FunnelRollupQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (f *FunnelRollupQuery) Matches(item *FunnelRollup) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Threshold < f.MinThreshold {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelRollupQuery) Apply(items []*FunnelRollup) []*FunnelRollup {
	matched := collections.Filter(items, func(candidate *FunnelRollup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelRollups(store FunnelRollupStore, query *FunnelRollupQuery) []*FunnelRollup {
	return query.Apply(store.List())
}

func FunnelRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func FunnelRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
